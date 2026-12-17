// Package webhooks turns task activity into signed events and delivers them to workspace webhooks.
package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"bureaucat/internal/store"
)

const (
	pollInterval    = time.Second
	cleanupInterval = time.Hour
	sendTimeout     = 10 * time.Second
	recordTimeout   = 5 * time.Second
	disableAfter    = 72 * time.Hour
)

// retryDelays are the waits after each failed attempt; 7 attempts over about 18 hours.
var retryDelays = []time.Duration{
	5 * time.Second, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour, 5 * time.Hour, 10 * time.Hour,
}

type Service struct {
	store store.Querier
	pool  *pgxpool.Pool
}

func NewService(s store.Querier, pool *pgxpool.Pool) *Service {
	return &Service{store: s, pool: pool}
}

// Run folds and delivers until ctx is cancelled, finishing the deliveries already being sent.
func (s *Service) Run(ctx context.Context) {
	poll := time.NewTicker(pollInterval)
	defer poll.Stop()
	var lastCleanup time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-poll.C:
		}
		if err := s.foldOutbox(ctx); err != nil && ctx.Err() == nil {
			log.Printf("webhooks: failed to build events: %v", err)
		}
		for ctx.Err() == nil && s.deliverDue(ctx) {
		}
		if time.Since(lastCleanup) > cleanupInterval {
			lastCleanup = time.Now()
			if err := s.store.DeleteOldWebhookEvents(ctx); err != nil && ctx.Err() == nil {
				log.Printf("webhooks: failed to delete old events: %v", err)
			}
		}
	}
}

// foldOutbox turns finished batches into events. Events and the outbox delete commit together.
func (s *Service) foldOutbox(ctx context.Context) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	if locked, err := q.TryLockWebhookOutbox(ctx); err != nil || !locked {
		return err
	}
	rows, err := q.ListReadyWebhookOutbox(ctx)
	if err != nil || len(rows) == 0 {
		return err
	}

	type groupKey struct{ batch, task uuid.UUID }
	groups := map[groupKey][]outboxRow{}
	var order []groupKey
	for _, r := range rows {
		k := groupKey{r.BatchID, r.TaskID}
		if groups[k] == nil {
			order = append(order, k)
		}
		groups[k] = append(groups[k], r)
	}
	for _, k := range order {
		if err := foldGroup(ctx, tx, groups[k]); err != nil {
			log.Printf("webhooks: failed to build events for task %s, will retry: %v", k.task, err)
		}
	}
	return tx.Commit(ctx)
}

// foldGroup runs in a savepoint, so one bad group stays queued without holding back the rest.
func foldGroup(ctx context.Context, tx pgx.Tx, rows []outboxRow) error {
	drafts, err := fold(rows)
	if err != nil {
		return err
	}
	sp, err := tx.Begin(ctx)
	if err != nil {
		return err
	}
	defer sp.Rollback(ctx)
	q := store.New(sp)
	for _, d := range drafts {
		if err := emit(ctx, q, d); err != nil {
			return err
		}
	}
	ids := make([]uuid.UUID, len(rows))
	for i, r := range rows {
		ids[i] = r.ActivityID
	}
	if err := q.DeleteWebhookOutbox(ctx, ids); err != nil {
		return err
	}
	return sp.Commit(ctx)
}

// deliverDue sends one round of due deliveries and reports whether there were any.
func (s *Service) deliverDue(ctx context.Context) bool {
	settings, err := LoadSettings(ctx, s.store)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("webhooks: failed to load settings: %v", err)
		}
		return false
	}
	due, err := s.store.ClaimWebhookDeliveries(ctx)
	if err != nil {
		if ctx.Err() == nil {
			log.Printf("webhooks: failed to claim deliveries: %v", err)
		}
		return false
	}
	client := settings.client()
	// Sends outlive ctx: a shutdown waits for them rather than cutting them off.
	sendCtx := context.WithoutCancel(ctx)
	var wg sync.WaitGroup
	for _, d := range due {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := post(sendCtx, client, settings, target{url: d.Url, secrets: activeSecrets(d.Secret, d.PreviousSecret, d.PreviousSecretExpiresAt)}, d.EventID.String(), d.Payload)
			if err := s.record(sendCtx, d, res); err != nil {
				log.Printf("webhooks: failed to record delivery %s: %v", d.ID, err)
			}
		}()
	}
	wg.Wait()
	return len(due) > 0
}

func (s *Service) record(ctx context.Context, d store.ClaimWebhookDeliveriesRow, res Result) error {
	ctx, cancel := context.WithTimeout(ctx, recordTimeout)
	defer cancel()

	params := store.FinishWebhookDeliveryParams{
		ID:             d.ID,
		Status:         "succeeded",
		NextAttemptAt:  pgtype.Timestamptz{Time: time.Now(), Valid: true},
		LastStatusCode: pgtype.Int4{Int32: int32(res.StatusCode), Valid: res.StatusCode != 0},
		LastError:      pgtype.Text{String: res.Error, Valid: res.Error != ""},
		LastDurationMs: pgtype.Int4{Int32: int32(res.DurationMs), Valid: true},
	}
	if res.Error == "" {
		if err := s.store.FinishWebhookDelivery(ctx, params); err != nil {
			return err
		}
		return s.store.MarkWebhookHealthy(ctx, d.WebhookID)
	}

	params.Status = "failed"
	if delay, ok := retryDelay(int(d.Attempts)); ok {
		params.Status = "pending"
		params.NextAttemptAt.Time = time.Now().Add(delay)
	}
	if err := s.store.FinishWebhookDelivery(ctx, params); err != nil {
		return err
	}
	since, err := s.store.MarkWebhookFailing(ctx, d.WebhookID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil || time.Since(since.Time) < disableAfter {
		return err
	}
	reason := "Disabled after 3 days of failed deliveries. Last error: " + res.Error
	if err := s.store.DisableWebhook(ctx, store.DisableWebhookParams{ID: d.WebhookID, Reason: reason}); err != nil {
		return err
	}
	return s.store.FailPendingWebhookDeliveries(ctx, store.FailPendingWebhookDeliveriesParams{WebhookID: d.WebhookID, Reason: "The webhook was disabled"})
}

// retryDelay returns the wait before the next try, with up to 10% jitter; false once attempts are used up.
func retryDelay(attempts int) (time.Duration, bool) {
	if attempts < 1 || attempts > len(retryDelays) {
		return 0, false
	}
	base := retryDelays[attempts-1]
	return base + rand.N(base/10), true
}

type target struct {
	url     string
	secrets []string
}

func activeSecrets(secret string, previous pgtype.Text, expires pgtype.Timestamptz) []string {
	secrets := []string{secret}
	if previous.Valid && expires.Valid && time.Now().Before(expires.Time) {
		secrets = append(secrets, previous.String)
	}
	return secrets
}

// Result is the outcome of one attempt; an empty Error means a 2xx answer.
type Result struct {
	StatusCode int    `json:"status_code,omitempty"`
	DurationMs int64  `json:"duration_ms"`
	Error      string `json:"error,omitempty"`
}

// Ping sends a test event right away; it is not stored or retried.
func (s *Service) Ping(ctx context.Context, w store.Webhook) (Result, error) {
	settings, err := LoadSettings(ctx, s.store)
	if err != nil {
		return Result{}, err
	}
	body, err := json.Marshal(envelope{Type: pingEvent, Timestamp: time.Now().UTC(), Data: map[string]any{
		"webhook": map[string]any{"id": w.ID, "name": w.Name},
	}})
	if err != nil {
		return Result{}, err
	}
	t := target{url: w.Url, secrets: activeSecrets(w.Secret, w.PreviousSecret, w.PreviousSecretExpiresAt)}
	return post(ctx, settings.client(), settings, t, uuid.NewString(), string(body)), nil
}

func post(ctx context.Context, client *http.Client, settings Settings, t target, id, body string) (res Result) {
	start := time.Now()
	defer func() { res.DurationMs = time.Since(start).Milliseconds() }()

	u, err := url.Parse(t.url)
	if err != nil {
		return Result{Error: "the URL is invalid"}
	}
	if err := settings.checkScheme(u); err != nil {
		return Result{Error: err.Error()}
	}
	timestamp := start.Unix()
	signature, err := sign(t.secrets, id, timestamp, body)
	if err != nil {
		return Result{Error: err.Error()}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, t.url, strings.NewReader(body))
	if err != nil {
		return Result{Error: "the URL is invalid"}
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Bureaucat-Webhooks")
	req.Header.Set("webhook-id", id)
	req.Header.Set("webhook-timestamp", strconv.FormatInt(timestamp, 10))
	req.Header.Set("webhook-signature", signature)

	resp, err := client.Do(req)
	if err != nil {
		return Result{Error: sendError(err)}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	res.StatusCode = resp.StatusCode
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		res.Error = fmt.Sprintf("the endpoint answered HTTP %d", resp.StatusCode)
	}
	return res
}

func sendError(err error) string {
	if errors.Is(err, errInternalAddress) {
		return errInternalAddress.Error()
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		if urlErr.Timeout() {
			return fmt.Sprintf("no answer within %s", sendTimeout)
		}
		return urlErr.Err.Error()
	}
	return err.Error()
}
