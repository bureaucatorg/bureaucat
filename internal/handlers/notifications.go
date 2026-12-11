package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/mailer"
	"bureaucat/internal/store"
)

// NotificationHandler serves per-user in-app notifications.
type NotificationHandler struct {
	store store.Querier
}

// NewNotificationHandler creates a new notification handler.
func NewNotificationHandler(s store.Querier) *NotificationHandler {
	return &NotificationHandler{store: s}
}

// NotificationResponse is a single notification with task/project/actor context.
type NotificationResponse struct {
	ID           uuid.UUID `json:"id"`
	TaskID       uuid.UUID `json:"task_id"`
	ActivityType string    `json:"activity_type"`
	ActorID      uuid.UUID `json:"actor_id"`
	CommentID    *string   `json:"comment_id,omitempty"`
	Username     string    `json:"username"`
	FirstName    string    `json:"first_name"`
	LastName     string    `json:"last_name"`
	AvatarURL    *string   `json:"avatar_url,omitempty"`
	EventCount   int32     `json:"event_count"`
	IsRead       bool      `json:"is_read"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	TaskNumber   int32     `json:"task_number"`
	ProjectKey   string    `json:"project_key"`
	TaskTitle    string    `json:"task_title"`
	Via          string    `json:"via"`
	Mentioned    bool      `json:"mentioned"`
}

// ListNotifications returns the current user's notifications, paginated.
func (h *NotificationHandler) ListNotifications(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.QueryParam("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	ctx := c.Request().Context()

	rows, err := h.store.ListNotifications(ctx, store.ListNotificationsParams{
		RecipientID:       userID,
		Limit:             int32(perPage),
		Offset:            int32(offset),
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list notifications")
	}

	total, err := h.store.CountNotifications(ctx, store.CountNotificationsParams{
		RecipientID:       userID,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to count notifications")
	}

	unread, err := h.store.CountUnreadNotifications(ctx, store.CountUnreadNotificationsParams{
		RecipientID:       userID,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to count unread notifications")
	}

	totalPages := int(total) / perPage
	if int(total)%perPage > 0 {
		totalPages++
	}

	items := make([]NotificationResponse, len(rows))
	for i, n := range rows {
		var avatarURL *string
		if n.AvatarUrl.Valid {
			avatarURL = &n.AvatarUrl.String
		}
		var commentID *string
		if n.CommentID.Valid {
			s := uuid.UUID(n.CommentID.Bytes).String()
			commentID = &s
		}
		items[i] = NotificationResponse{
			ID:           n.ID,
			TaskID:       n.TaskID,
			ActivityType: n.ActivityType,
			ActorID:      n.ActorID,
			CommentID:    commentID,
			Username:     n.Username,
			FirstName:    n.FirstName,
			LastName:     n.LastName,
			AvatarURL:    avatarURL,
			EventCount:   n.EventCount,
			IsRead:       n.ReadAt.Valid,
			CreatedAt:    n.CreatedAt.Time,
			UpdatedAt:    n.UpdatedAt.Time,
			TaskNumber:   n.TaskNumber,
			ProjectKey:   n.ProjectKey,
			TaskTitle:    n.TaskTitle,
			Via:          n.Via,
			Mentioned:    n.Mentioned,
		}
	}

	return c.JSON(http.StatusOK, map[string]interface{}{
		"activities":   items,
		"unread_count": unread,
		"total":        total,
		"page":         page,
		"per_page":     perPage,
		"total_pages":  totalPages,
	})
}

// GetUnreadCount returns the number of unread notifications for the bell badge.
func (h *NotificationHandler) GetUnreadCount(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	ctx := c.Request().Context()
	count, err := h.store.CountUnreadNotifications(ctx, store.CountUnreadNotificationsParams{
		RecipientID:       userID,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to count unread notifications")
	}

	return c.JSON(http.StatusOK, map[string]interface{}{"count": count})
}

// MarkRead marks a single notification as read.
func (h *NotificationHandler) MarkRead(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	notificationID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid notification id")
	}

	ctx := c.Request().Context()
	if err := h.store.MarkNotificationRead(ctx, store.MarkNotificationReadParams{
		ID:                notificationID,
		RecipientID:       userID,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to mark notification read")
	}

	return c.NoContent(http.StatusNoContent)
}

// MarkAllRead marks all of the current user's notifications as read.
func (h *NotificationHandler) MarkAllRead(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	ctx := c.Request().Context()
	if err := h.store.MarkAllNotificationsRead(ctx, store.MarkAllNotificationsReadParams{
		RecipientID:       userID,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to mark notifications read")
	}

	return c.NoContent(http.StatusNoContent)
}

// NotificationSettingsResponse is the current user's notification preferences.
type NotificationSettingsResponse struct {
	EmailEnabled   bool `json:"email_enabled"`
	EmailAvailable bool `json:"email_available"`
}

// UpdateNotificationSettingsRequest updates the current user's notification preferences.
type UpdateNotificationSettingsRequest struct {
	EmailEnabled bool `json:"email_enabled"`
}

// GetNotificationSettings returns the current user's notification preferences.
func (h *NotificationHandler) GetNotificationSettings(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	ctx := c.Request().Context()

	enabled, err := h.store.GetUserEmailNotifications(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load notification settings")
	}
	cfg, err := mailer.Load(ctx, h.store)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load notification settings")
	}

	return c.JSON(http.StatusOK, NotificationSettingsResponse{
		EmailEnabled:   enabled,
		EmailAvailable: cfg.Enabled,
	})
}

// UpdateNotificationSettings updates the current user's notification preferences.
func (h *NotificationHandler) UpdateNotificationSettings(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	var req UpdateNotificationSettingsRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	if err := h.store.UpdateUserEmailNotifications(c.Request().Context(), store.UpdateUserEmailNotificationsParams{
		ID:                 userID,
		EmailNotifications: req.EmailEnabled,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update notification settings")
	}

	return c.NoContent(http.StatusNoContent)
}
