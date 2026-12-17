package activity

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

// SeedChecksum is the initial checksum used for the first activity entry
const SeedChecksum = "0000000000000000000000000000000000000000000000000000000000000000"

// ChecksumVersion is the formula used for new entries. v1 entries predate the via column.
const ChecksumVersion = 2

// ActivityType represents the type of activity logged
type ActivityType string

const (
	TaskCreated      ActivityType = "task_created"
	TaskUpdated      ActivityType = "task_updated"
	TaskDeleted      ActivityType = "task_deleted"
	TaskMoved        ActivityType = "task_moved"
	AssigneeAdded    ActivityType = "assignee_added"
	AssigneeRemoved  ActivityType = "assignee_removed"
	LabelAdded       ActivityType = "label_added"
	LabelRemoved     ActivityType = "label_removed"
	StateChanged     ActivityType = "state_changed"
	CommentCreated   ActivityType = "comment_created"
	CommentUpdated   ActivityType = "comment_updated"
	CommentDeleted   ActivityType = "comment_deleted"
	BlockerAdded     ActivityType = "blocker_added"
	BlockerRemoved   ActivityType = "blocker_removed"
	PRLinked         ActivityType = "pr_linked"
	PRUnlinked       ActivityType = "pr_unlinked"
	PRStateChanged   ActivityType = "pr_state_changed"
	AutoCloseBlocked ActivityType = "auto_close_blocked"
	LinkAdded        ActivityType = "link_added"
	LinkRemoved      ActivityType = "link_removed"
)

// Notifier fans out a logged activity to per-user notifications. It is defined
// here (rather than imported) so the activity package stays free of a dependency
// on the notifications package, avoiding an import cycle. commentID is the comment
// the activity relates to (nil for non-comment activity), used to deep-link the
// notification to the highlighted comment.
type Notifier interface {
	EnqueueForActivity(ctx context.Context, taskID uuid.UUID, activityType string, actorID uuid.UUID, commentID *uuid.UUID, mentioned []uuid.UUID)
}

// Service handles tamper-proof activity logging
type Service struct {
	store    store.Querier
	notifier Notifier
}

// NewService creates a new activity service. notifier may be nil, in which case
// no notifications are generated.
func NewService(queryer store.Querier, notifier Notifier) *Service {
	return &Service{store: queryer, notifier: notifier}
}

// LogActivityParams contains parameters for logging an activity
type LogActivityParams struct {
	TaskID       uuid.UUID
	ActivityType ActivityType
	// uuid.Nil for actor-less (git) activity; stored as NULL.
	ActorID      uuid.UUID
	FieldName    *string
	OldValue     interface{}
	NewValue     interface{}
	// Mentioned users get a "mentioned you" notification; not part of the checksum.
	Mentioned    []uuid.UUID
	// The project a moved task left; webhooks there hear about the move too.
	FromProjectID uuid.UUID
}

type silentKey struct{}

// WithoutNotifications marks ctx so activity logged with it notifies nobody.
func WithoutNotifications(ctx context.Context) context.Context {
	return context.WithValue(ctx, silentKey{}, true)
}

// Silent reports whether ctx was marked by WithoutNotifications.
func Silent(ctx context.Context) bool {
	silent, _ := ctx.Value(silentKey{}).(bool)
	return silent
}

// Feed logs activity inside a caller's transaction. The first error sticks and later calls do nothing.
type Feed struct {
	service *Service
	q       store.Querier
	notify  []func()
	err     error
}

// Feed returns a Feed writing through q. Check Err before committing, call Notify after.
func (s *Service) Feed(q store.Querier) *Feed {
	return &Feed{service: s, q: q}
}

// Err returns the first error Log hit.
func (f *Feed) Err() error { return f.err }

// Notify fans the logged activity out to notifications.
func (f *Feed) Notify() {
	for _, fn := range f.notify {
		go fn()
	}
	f.notify = nil
}

// Log writes one entry through the feed's transaction.
func (f *Feed) Log(ctx context.Context, params LogActivityParams) {
	if f.err == nil {
		f.err = f.log(ctx, params)
	}
}

// LogActivity logs one entry on its own, for changes not saved in a transaction.
func (s *Service) LogActivity(ctx context.Context, params LogActivityParams) error {
	f := s.Feed(s.store)
	f.Log(ctx, params)
	if f.err != nil {
		return f.err
	}
	f.Notify()
	return nil
}

func (f *Feed) log(ctx context.Context, params LogActivityParams) error {
	// Get the last checksum for this task
	var previousChecksum string
	lastChecksum, err := f.q.GetLastActivityChecksum(ctx, params.TaskID)
	if err != nil {
		// No previous activity, use seed
		previousChecksum = SeedChecksum
	} else {
		previousChecksum = lastChecksum
	}

	// Marshal old and new values to JSON
	var oldValueJSON, newValueJSON []byte
	if params.OldValue != nil {
		oldValueJSON, err = json.Marshal(params.OldValue)
		if err != nil {
			return fmt.Errorf("failed to marshal old value: %w", err)
		}
	}
	if params.NewValue != nil {
		newValueJSON, err = json.Marshal(params.NewValue)
		if err != nil {
			return fmt.Errorf("failed to marshal new value: %w", err)
		}
	}

	// Generate timestamp - truncate to microseconds to match PostgreSQL precision
	now := time.Now().UTC().Truncate(time.Microsecond)

	via := auth.ViaFromContext(ctx)

	// Calculate checksum
	checksum := calculateChecksum(
		ChecksumVersion,
		via,
		previousChecksum,
		params.TaskID,
		string(params.ActivityType),
		params.ActorID,
		params.FieldName,
		oldValueJSON,
		newValueJSON,
		now,
	)

	// Create activity log entry
	_, err = f.q.CreateActivityLog(ctx, store.CreateActivityLogParams{
		TaskID:       params.TaskID,
		ActivityType: string(params.ActivityType),
		ActorID:      params.ActorID,
		FieldName:    nullableText(params.FieldName),
		OldValue:     oldValueJSON,
		NewValue:     newValueJSON,
		Checksum:        checksum,
		CreatedAt:       pgtype.Timestamptz{Time: now, Valid: true},
		Via:             via,
		ChecksumVersion: ChecksumVersion,
		BatchID:         batchID(ctx),
		FromProjectID:   pgtype.UUID{Bytes: params.FromProjectID, Valid: params.FromProjectID != uuid.Nil},
		QueueWebhook:    webhookTypes[params.ActivityType],
	})
	if err != nil {
		return fmt.Errorf("failed to create activity log: %w", err)
	}

	// Fan out to per-user notifications (best-effort, off the request path).
	// Blocker links are recorded in the feed only; they don't notify.
	notifier := f.service.notifier
	if notifier != nil && !Silent(ctx) && params.ActivityType != BlockerAdded && params.ActivityType != BlockerRemoved {
		commentID := commentIDFromParams(params)
		f.notify = append(f.notify, func() {
			notifier.EnqueueForActivity(auth.WithVia(context.Background(), via), params.TaskID, string(params.ActivityType), params.ActorID, commentID, params.Mentioned)
		})
	}

	return nil
}

// commentIDFromParams extracts the comment a comment-activity refers to, so the
// notification can deep-link to it. Returns nil for non-comment activity and for
// deletions (the comment no longer exists to scroll to).
func commentIDFromParams(p LogActivityParams) *uuid.UUID {
	if p.ActivityType != CommentCreated && p.ActivityType != CommentUpdated {
		return nil
	}
	for _, v := range []interface{}{p.NewValue, p.OldValue} {
		m, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		idStr, ok := m["comment_id"].(string)
		if !ok {
			continue
		}
		if id, err := uuid.Parse(idStr); err == nil {
			return &id
		}
	}
	return nil
}

// VerifyChain verifies the integrity of the activity log chain for a task
// Returns true if the chain is valid, false if tampering is detected
func (s *Service) VerifyChain(ctx context.Context, taskID uuid.UUID) (bool, error) {
	activities, err := s.store.VerifyActivityChain(ctx, taskID)
	if err != nil {
		return false, fmt.Errorf("failed to get activity chain: %w", err)
	}

	if len(activities) == 0 {
		return true, nil
	}

	previousChecksum := SeedChecksum
	for _, activity := range activities {
		// Normalize JSON to ensure consistent key ordering
		oldValue := normalizeJSON(activity.OldValue)
		newValue := normalizeJSON(activity.NewValue)

		expectedChecksum := calculateChecksum(
			int(activity.ChecksumVersion),
			activity.Via,
			previousChecksum,
			activity.TaskID,
			activity.ActivityType,
			activity.ActorID,
			textToStringPtr(activity.FieldName),
			oldValue,
			newValue,
			// pgx returns timestamps in the server's local zone; checksums were written in UTC.
			activity.CreatedAt.Time.UTC(),
		)

		if activity.Checksum != expectedChecksum {
			return false, nil
		}

		previousChecksum = activity.Checksum
	}

	return true, nil
}

// Checksum returns the current-version checksum for rows written outside LogActivity (seeding).
func Checksum(via, previousChecksum string, taskID uuid.UUID, activityType string, actorID uuid.UUID, fieldName *string, oldValue, newValue []byte, timestamp time.Time) string {
	return calculateChecksum(ChecksumVersion, via, previousChecksum, taskID, activityType, actorID, fieldName, normalizeJSON(oldValue), normalizeJSON(newValue), timestamp.UTC())
}

// calculateChecksum generates a SHA-256 checksum for an activity entry.
// Version 1 is the original formula; version 2 prefixes "v2" and appends via.
func calculateChecksum(
	version int,
	via string,
	previousChecksum string,
	taskID uuid.UUID,
	activityType string,
	actorID uuid.UUID,
	fieldName *string,
	oldValue []byte,
	newValue []byte,
	timestamp time.Time,
) string {
	// Build the data string to hash
	fieldNameStr := ""
	if fieldName != nil {
		fieldNameStr = *fieldName
	}

	data := fmt.Sprintf("%s|%s|%s|%s|%s|%s|%s|%s",
		previousChecksum,
		taskID.String(),
		activityType,
		actorID.String(),
		fieldNameStr,
		string(oldValue),
		string(newValue),
		timestamp.Format(time.RFC3339Nano),
	)
	if version >= 2 {
		data = "v2|" + data + "|" + via
	}

	hash := sha256.Sum256([]byte(data))
	return hex.EncodeToString(hash[:])
}

// normalizeJSON unmarshals and re-marshals JSON to ensure consistent key ordering
// Go's json.Marshal sorts map keys alphabetically
func normalizeJSON(data []byte) []byte {
	if data == nil || len(data) == 0 {
		return data
	}

	var v interface{}
	if err := json.Unmarshal(data, &v); err != nil {
		return data // Return original if unmarshal fails
	}

	normalized, err := json.Marshal(v)
	if err != nil {
		return data // Return original if marshal fails
	}

	return normalized
}

// nullableText converts a *string to pgtype.Text
func nullableText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{Valid: false}
	}
	return pgtype.Text{String: *s, Valid: true}
}

// textToStringPtr converts a pgtype.Text to *string
func textToStringPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	return &t.String
}

// Helper function to create a string pointer
func StringPtr(s string) *string {
	return &s
}
