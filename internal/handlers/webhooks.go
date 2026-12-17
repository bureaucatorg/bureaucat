package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
	"bureaucat/internal/webhooks"
)

// WebhookHandler manages a workspace's outgoing webhooks and the instance's destination policy.
type WebhookHandler struct {
	store   store.Querier
	pool    *pgxpool.Pool
	service *webhooks.Service
}

func NewWebhookHandler(s store.Querier, pool *pgxpool.Pool, service *webhooks.Service) *WebhookHandler {
	return &WebhookHandler{store: s, pool: pool, service: service}
}

// WebhookResponse is an outgoing webhook. Secret is only set when it was just generated.
type WebhookResponse struct {
	ID             uuid.UUID   `json:"id"`
	Name           string      `json:"name"`
	URL            string      `json:"url"`
	Events         []string    `json:"events"`
	ProjectScope   string      `json:"project_scope"`
	ProjectIDs     []uuid.UUID `json:"project_ids"`
	Enabled        bool        `json:"enabled"`
	DisabledReason *string     `json:"disabled_reason,omitempty"`
	FailingSince   *time.Time  `json:"failing_since,omitempty"`
	Secret         string      `json:"secret,omitempty"`
	CreatedAt      time.Time   `json:"created_at"`
}

// WebhookRequest creates or edits a webhook; omitted fields keep their value on edit.
type WebhookRequest struct {
	Name         *string  `json:"name"`
	URL          *string  `json:"url"`
	Events       []string `json:"events"`
	ProjectScope *string  `json:"project_scope"`
	ProjectIDs   []string `json:"project_ids"`
	Enabled      *bool    `json:"enabled"`
}

// WebhookDeliveryResponse is one event sent to a webhook, with its latest attempt.
type WebhookDeliveryResponse struct {
	ID             uuid.UUID  `json:"id"`
	EventID        uuid.UUID  `json:"event_id"`
	EventType      string     `json:"event_type"`
	TaskKey        string     `json:"task_key"`
	Status         string     `json:"status"`
	Attempts       int        `json:"attempts"`
	NextAttemptAt  *time.Time `json:"next_attempt_at,omitempty"`
	LastStatusCode *int       `json:"last_status_code,omitempty"`
	LastError      *string    `json:"last_error,omitempty"`
	LastDurationMs *int       `json:"last_duration_ms,omitempty"`
	CreatedAt      time.Time  `json:"created_at"`
}

// WebhookDeliveriesResponse is a page of deliveries, newest first.
type WebhookDeliveriesResponse struct {
	Deliveries []WebhookDeliveryResponse `json:"deliveries"`
	Total      int64                     `json:"total"`
	Page       int                       `json:"page"`
	PerPage    int                       `json:"per_page"`
}

func (h *WebhookHandler) fromPath(c *echo.Context) (store.Webhook, error) {
	workspaceID, err := workspaceIDFromHeader(c)
	if err != nil {
		return store.Webhook{}, err
	}
	id, err := uuid.Parse(c.Param("webhookId"))
	if err != nil {
		return store.Webhook{}, echo.NewHTTPError(http.StatusNotFound, "webhook not found")
	}
	w, err := h.store.GetWebhook(c.Request().Context(), id)
	if err != nil || w.WorkspaceID != workspaceID {
		return store.Webhook{}, echo.NewHTTPError(http.StatusNotFound, "webhook not found")
	}
	return w, nil
}

func (h *WebhookHandler) response(ctx context.Context, w store.Webhook) (WebhookResponse, error) {
	projectIDs, err := h.store.ListWebhookProjectIDs(ctx, w.ID)
	if err != nil {
		return WebhookResponse{}, echo.NewHTTPError(http.StatusInternalServerError, "failed to load webhook projects")
	}
	return WebhookResponse{
		ID:             w.ID,
		Name:           w.Name,
		URL:            w.Url,
		Events:         w.Events,
		ProjectScope:   w.ProjectScope,
		ProjectIDs:     projectIDs,
		Enabled:        w.Enabled,
		DisabledReason: textToStringPtr(w.DisabledReason),
		FailingSince:   timestamptzToTimePtr(w.FailingSince),
		CreatedAt:      w.CreatedAt.Time,
	}, nil
}

func webhookName(raw string) (string, error) {
	name := strings.TrimSpace(raw)
	if name == "" || len(name) > 100 {
		return "", echo.NewHTTPError(http.StatusBadRequest, "name must be 1-100 characters")
	}
	return name, nil
}

func webhookEvents(raw []string) ([]string, error) {
	var out []string
	for _, e := range raw {
		if !slices.Contains(webhooks.EventTypes, e) {
			return nil, echo.NewHTTPError(http.StatusBadRequest, "unknown event: "+e)
		}
		if !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	if len(out) == 0 {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "pick at least one event")
	}
	return out, nil
}

func (h *WebhookHandler) checkURL(ctx context.Context, raw string) error {
	settings, err := webhooks.LoadSettings(ctx, h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load webhook settings")
	}
	if err := settings.CheckURL(ctx, raw); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return nil
}

func replaceWebhookProjects(ctx context.Context, q *store.Queries, webhookID uuid.UUID, ids []uuid.UUID) error {
	if err := q.ClearWebhookProjects(ctx, webhookID); err != nil {
		return err
	}
	for _, id := range ids {
		if err := q.AddWebhookProject(ctx, store.AddWebhookProjectParams{WebhookID: webhookID, ProjectID: id}); err != nil {
			return err
		}
	}
	return nil
}

// ListWebhooks lists the workspace's outgoing webhooks.
//
//	@Summary	List webhooks
//	@Tags		Webhooks
//	@Produce	json
//	@Param		workspaceKey	path		string	true	"Workspace key"
//	@Success	200				{array}		WebhookResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks [get]
func (h *WebhookHandler) ListWebhooks(c *echo.Context) error {
	workspaceID, err := workspaceIDFromHeader(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	rows, err := h.store.ListWebhooks(ctx, workspaceID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list webhooks")
	}
	out := make([]WebhookResponse, 0, len(rows))
	for _, w := range rows {
		resp, err := h.response(ctx, w)
		if err != nil {
			return err
		}
		out = append(out, resp)
	}
	return c.JSON(http.StatusOK, out)
}

// CreateWebhook adds a webhook and returns its signing secret once.
//
//	@Summary	Create webhook
//	@Tags		Webhooks
//	@Accept		json
//	@Produce	json
//	@Param		workspaceKey	path		string			true	"Workspace key"
//	@Param		body			body		WebhookRequest	true	"Webhook"
//	@Success	201				{object}	WebhookResponse
//	@Failure	400				{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks [post]
func (h *WebhookHandler) CreateWebhook(c *echo.Context) error {
	workspaceID, err := workspaceIDFromHeader(c)
	if err != nil {
		return err
	}
	var req WebhookRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if req.Name == nil || req.URL == nil {
		return echo.NewHTTPError(http.StatusBadRequest, "name and url are required")
	}
	name, err := webhookName(*req.Name)
	if err != nil {
		return err
	}
	events, err := webhookEvents(req.Events)
	if err != nil {
		return err
	}
	scope := "all"
	if req.ProjectScope != nil {
		scope = *req.ProjectScope
	}
	projectIDs, err := validateProjectScope(c, h.store, workspaceID, scope, req.ProjectIDs)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	url := strings.TrimSpace(*req.URL)
	if err := h.checkURL(ctx, url); err != nil {
		return err
	}
	secret, err := webhooks.NewSecret()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to generate secret")
	}
	userID, _ := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create webhook")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	w, err := q.CreateWebhook(ctx, store.CreateWebhookParams{
		WorkspaceID:  workspaceID,
		Name:         name,
		Url:          url,
		Events:       events,
		ProjectScope: scope,
		Secret:       secret,
		CreatedBy:    pgtype.UUID{Bytes: userID, Valid: userID != uuid.Nil},
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create webhook")
	}
	if err := replaceWebhookProjects(ctx, q, w.ID, projectIDs); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save webhook projects")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create webhook")
	}
	resp, err := h.response(ctx, w)
	if err != nil {
		return err
	}
	resp.Secret = secret
	return c.JSON(http.StatusCreated, resp)
}

// UpdateWebhook edits a webhook. Disabling it fails its pending deliveries.
//
//	@Summary	Update webhook
//	@Tags		Webhooks
//	@Accept		json
//	@Produce	json
//	@Param		workspaceKey	path		string			true	"Workspace key"
//	@Param		webhookId		path		string			true	"Webhook ID"
//	@Param		body			body		WebhookRequest	true	"Changes"
//	@Success	200				{object}	WebhookResponse
//	@Failure	400				{object}	ErrorResponse
//	@Failure	404				{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks/{webhookId} [patch]
func (h *WebhookHandler) UpdateWebhook(c *echo.Context) error {
	w, err := h.fromPath(c)
	if err != nil {
		return err
	}
	var req WebhookRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	ctx := c.Request().Context()

	params := store.UpdateWebhookParams{ID: w.ID, Name: w.Name, Url: w.Url, Events: w.Events, ProjectScope: w.ProjectScope, Enabled: w.Enabled}
	if req.Name != nil {
		if params.Name, err = webhookName(*req.Name); err != nil {
			return err
		}
	}
	if req.Events != nil {
		if params.Events, err = webhookEvents(req.Events); err != nil {
			return err
		}
	}
	if req.Enabled != nil {
		params.Enabled = *req.Enabled
	}
	if req.URL != nil {
		params.Url = strings.TrimSpace(*req.URL)
	}
	if params.Url != w.Url || (params.Enabled && !w.Enabled) {
		if err := h.checkURL(ctx, params.Url); err != nil {
			return err
		}
	}
	replaceProjects := req.ProjectScope != nil || req.ProjectIDs != nil
	var projectIDs []uuid.UUID
	if replaceProjects {
		if req.ProjectScope != nil {
			params.ProjectScope = *req.ProjectScope
		}
		if projectIDs, err = validateProjectScope(c, h.store, w.WorkspaceID, params.ProjectScope, req.ProjectIDs); err != nil {
			return err
		}
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update webhook")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	updated, err := q.UpdateWebhook(ctx, params)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update webhook")
	}
	// On re-enable too, in case a delivery slipped in while it was being turned off.
	if updated.Enabled != w.Enabled {
		if err := q.FailPendingWebhookDeliveries(ctx, store.FailPendingWebhookDeliveriesParams{WebhookID: w.ID, Reason: "The webhook was disabled"}); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to update webhook")
		}
	}
	if replaceProjects {
		if err := replaceWebhookProjects(ctx, q, w.ID, projectIDs); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to save webhook projects")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update webhook")
	}
	resp, err := h.response(ctx, updated)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, resp)
}

// DeleteWebhook removes a webhook and its deliveries.
//
//	@Summary	Delete webhook
//	@Tags		Webhooks
//	@Param		workspaceKey	path	string	true	"Workspace key"
//	@Param		webhookId		path	string	true	"Webhook ID"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks/{webhookId} [delete]
func (h *WebhookHandler) DeleteWebhook(c *echo.Context) error {
	w, err := h.fromPath(c)
	if err != nil {
		return err
	}
	if err := h.store.DeleteWebhook(c.Request().Context(), w.ID); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete webhook")
	}
	return c.NoContent(http.StatusNoContent)
}

// RotateWebhookSecret issues a new secret; the old one keeps signing for 24 hours.
//
//	@Summary	Rotate webhook secret
//	@Tags		Webhooks
//	@Produce	json
//	@Param		workspaceKey	path		string	true	"Workspace key"
//	@Param		webhookId		path		string	true	"Webhook ID"
//	@Success	200				{object}	WebhookResponse
//	@Failure	404				{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks/{webhookId}/rotate_secret [post]
func (h *WebhookHandler) RotateWebhookSecret(c *echo.Context) error {
	w, err := h.fromPath(c)
	if err != nil {
		return err
	}
	secret, err := webhooks.NewSecret()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to generate secret")
	}
	ctx := c.Request().Context()
	updated, err := h.store.RotateWebhookSecret(ctx, store.RotateWebhookSecretParams{ID: w.ID, Secret: secret})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to rotate secret")
	}
	resp, err := h.response(ctx, updated)
	if err != nil {
		return err
	}
	resp.Secret = secret
	return c.JSON(http.StatusOK, resp)
}

// TestWebhook sends a ping event right away and reports the endpoint's answer.
//
//	@Summary	Test webhook
//	@Tags		Webhooks
//	@Produce	json
//	@Param		workspaceKey	path		string	true	"Workspace key"
//	@Param		webhookId		path		string	true	"Webhook ID"
//	@Success	200				{object}	webhooks.Result
//	@Failure	404				{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks/{webhookId}/test [post]
func (h *WebhookHandler) TestWebhook(c *echo.Context) error {
	w, err := h.fromPath(c)
	if err != nil {
		return err
	}
	res, err := h.service.Ping(c.Request().Context(), w)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to send test event")
	}
	return c.JSON(http.StatusOK, res)
}

// ListWebhookDeliveries pages through the last 7 days of deliveries.
//
//	@Summary	List webhook deliveries
//	@Tags		Webhooks
//	@Produce	json
//	@Param		workspaceKey	path		string	true	"Workspace key"
//	@Param		webhookId		path		string	true	"Webhook ID"
//	@Param		page			query		int		false	"Page"
//	@Param		per_page		query		int		false	"Page size (max 100)"
//	@Success	200				{object}	WebhookDeliveriesResponse
//	@Failure	404				{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks/{webhookId}/deliveries [get]
func (h *WebhookHandler) ListWebhookDeliveries(c *echo.Context) error {
	w, err := h.fromPath(c)
	if err != nil {
		return err
	}
	page, _ := strconv.Atoi(c.QueryParam("page"))
	page = min(max(page, 1), 100000)
	perPage, _ := strconv.Atoi(c.QueryParam("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	ctx := c.Request().Context()
	rows, err := h.store.ListWebhookDeliveries(ctx, store.ListWebhookDeliveriesParams{
		WebhookID: w.ID,
		RowLimit:  int32(perPage),
		RowOffset: int32((page - 1) * perPage),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list deliveries")
	}
	total, err := h.store.CountWebhookDeliveries(ctx, w.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to count deliveries")
	}
	resp := WebhookDeliveriesResponse{Deliveries: make([]WebhookDeliveryResponse, 0, len(rows)), Total: total, Page: page, PerPage: perPage}
	for _, r := range rows {
		d := WebhookDeliveryResponse{
			ID:             r.ID,
			EventID:        r.EventID,
			EventType:      r.EventType,
			TaskKey:        r.TaskKey,
			Status:         r.Status,
			Attempts:       int(r.Attempts),
			LastStatusCode: pgInt4ToIntPtr(r.LastStatusCode),
			LastError:      textToStringPtr(r.LastError),
			LastDurationMs: pgInt4ToIntPtr(r.LastDurationMs),
			CreatedAt:      r.CreatedAt.Time,
		}
		if r.Status == "pending" {
			d.NextAttemptAt = timestamptzToTimePtr(r.NextAttemptAt)
		}
		resp.Deliveries = append(resp.Deliveries, d)
	}
	return c.JSON(http.StatusOK, resp)
}

// RedeliverWebhookDelivery queues a finished delivery again with the same event ID.
//
//	@Summary	Redeliver webhook delivery
//	@Tags		Webhooks
//	@Param		workspaceKey	path	string	true	"Workspace key"
//	@Param		webhookId		path	string	true	"Webhook ID"
//	@Param		deliveryId		path	string	true	"Delivery ID"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Failure	409	{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/webhooks/{webhookId}/deliveries/{deliveryId}/redeliver [post]
func (h *WebhookHandler) RedeliverWebhookDelivery(c *echo.Context) error {
	w, err := h.fromPath(c)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(c.Param("deliveryId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "delivery not found")
	}
	if !w.Enabled {
		return echo.NewHTTPError(http.StatusConflict, "enable the webhook before redelivering")
	}
	n, err := h.store.RedeliverWebhookDelivery(c.Request().Context(), store.RedeliverWebhookDeliveryParams{ID: id, WebhookID: w.ID})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to redeliver")
	}
	if n == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "delivery not found or still pending")
	}
	return c.NoContent(http.StatusNoContent)
}

// GetWebhookSettings returns the instance's webhook destination policy (admin only).
//
//	@Summary	Get webhook settings
//	@Tags		Admin
//	@Produce	json
//	@Success	200	{object}	webhooks.Settings
//	@Security	BearerAuth
//	@Router		/admin/settings/webhooks [get]
func (h *WebhookHandler) GetWebhookSettings(c *echo.Context) error {
	s, err := webhooks.LoadSettings(c.Request().Context(), h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load webhook settings")
	}
	return c.JSON(http.StatusOK, s)
}

// UpdateWebhookSettings sets which internal networks and schemes webhooks may reach (admin only).
//
//	@Summary	Update webhook settings
//	@Tags		Admin
//	@Accept		json
//	@Produce	json
//	@Param		body	body		webhooks.Settings	true	"Settings"
//	@Success	200		{object}	webhooks.Settings
//	@Failure	400		{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/admin/settings/webhooks [put]
func (h *WebhookHandler) UpdateWebhookSettings(c *echo.Context) error {
	var req webhooks.Settings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	settings, err := req.Normalize()
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	value, err := json.Marshal(settings)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save webhook settings")
	}
	if _, err := h.store.UpsertSetting(c.Request().Context(), store.UpsertSettingParams{Key: webhooks.SettingsKey, Value: value}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save webhook settings")
	}
	return c.JSON(http.StatusOK, settings)
}
