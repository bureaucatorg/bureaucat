package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/canvas"
	"bureaucat/internal/store"
)

const maxCanvasCommentLength = 10000

// Clients may pick ids for what they create, as the canvas does; they are unique per page.
var (
	canvasThreadID  = regexp.MustCompile(`^thread:[a-z0-9]{8,40}$`)
	canvasMessageID = regexp.MustCompile(`^msg:[a-z0-9]{8,40}$`)
)

// CanvasAnchor is where a thread sits, in the canvas's own format: a point, a shape or a region.
type CanvasAnchor struct {
	Kind    string   `json:"kind"`
	PageID  string   `json:"pageId,omitempty"`
	ShapeID string   `json:"shapeId,omitempty"`
	X       *float64 `json:"x,omitempty"`
	Y       *float64 `json:"y,omitempty"`
	W       *float64 `json:"w,omitempty"`
	H       *float64 `json:"h,omitempty"`
	DX      *float64 `json:"dx,omitempty"`
	DY      *float64 `json:"dy,omitempty"`
}

type CanvasMessageResponse struct {
	ID        string     `json:"id"`
	AuthorID  uuid.UUID  `json:"author_id"`
	Username  string     `json:"username"`
	FirstName string     `json:"first_name"`
	LastName  string     `json:"last_name"`
	Body      string     `json:"body"`
	Via       string     `json:"via"` // web | assistant | pat | mcp
	CreatedAt time.Time  `json:"created_at"`
	EditedAt  *time.Time `json:"edited_at"`
}

type CanvasThreadResponse struct {
	ID        string                  `json:"id"`
	Anchor    json.RawMessage         `json:"anchor" swaggertype:"object"`
	Resolved  bool                    `json:"resolved"`
	CreatedAt time.Time               `json:"created_at"`
	Messages  []CanvasMessageResponse `json:"messages"`
}

type CreateCanvasThreadRequest struct {
	ID        string        `json:"id"`         // optional, "thread:…"
	MessageID string        `json:"message_id"` // optional, "msg:…"
	Anchor    *CanvasAnchor `json:"anchor"`     // default: the canvas origin
	Body      string        `json:"body"`
}

type CanvasReplyRequest struct {
	ID   string `json:"id"` // optional, "msg:…"
	Body string `json:"body"`
}

type UpdateCanvasThreadRequest struct {
	Resolved *bool         `json:"resolved"`
	Anchor   *CanvasAnchor `json:"anchor"`
}

type EditCanvasMessageRequest struct {
	Body string `json:"body"`
}

// encode checks the anchor and keeps only the fields its kind uses.
func (a *CanvasAnchor) encode() ([]byte, error) {
	valid := func(id string, nums ...*float64) bool {
		for _, n := range nums {
			if n == nil {
				return false
			}
		}
		return id != "" && len(id) <= 100
	}
	var out CanvasAnchor
	switch {
	case a.Kind == "point" && valid(a.PageID, a.X, a.Y):
		out = CanvasAnchor{Kind: a.Kind, PageID: a.PageID, X: a.X, Y: a.Y}
	case a.Kind == "shape" && valid(a.ShapeID, a.DX, a.DY):
		out = CanvasAnchor{Kind: a.Kind, ShapeID: a.ShapeID, DX: a.DX, DY: a.DY}
	case a.Kind == "region" && valid(a.PageID, a.X, a.Y, a.W, a.H):
		out = CanvasAnchor{Kind: a.Kind, PageID: a.PageID, X: a.X, Y: a.Y, W: a.W, H: a.H}
	default:
		return nil, echo.NewHTTPError(http.StatusBadRequest, "invalid anchor")
	}
	return json.Marshal(out)
}

func canvasBody(body string) (string, error) {
	body = strings.TrimSpace(body)
	if body == "" {
		return "", echo.NewHTTPError(http.StatusBadRequest, "comment body is required")
	}
	if utf8.RuneCountInString(body) > maxCanvasCommentLength {
		return "", echo.NewHTTPError(http.StatusBadRequest, "comment is too long")
	}
	return body, nil
}

func canvasID(id, prefix string, pattern *regexp.Regexp) (string, error) {
	if id == "" {
		return prefix + strings.ReplaceAll(uuid.NewString(), "-", ""), nil
	}
	if !pattern.MatchString(id) {
		return "", echo.NewHTTPError(http.StatusBadRequest, "invalid id")
	}
	return id, nil
}

func canvasError(err error, message string) error {
	var he *echo.HTTPError
	if errors.As(err, &he) {
		return he
	}
	if isUniqueViolation(err) {
		return echo.NewHTTPError(http.StatusConflict, "id is already in use")
	}
	return echo.NewHTTPError(http.StatusInternalServerError, message)
}

// canvasRequest returns the canvas page and the user of a comment request.
func (h *PageHandler) canvasRequest(c *echo.Context) (pageID, userID uuid.UUID, err error) {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return pageID, userID, echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	userID, err = uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return pageID, userID, echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	pageNum, err := strconv.ParseInt(c.Param("pageNum"), 10, 32)
	if err != nil {
		return pageID, userID, echo.NewHTTPError(http.StatusBadRequest, "invalid page number")
	}
	page, err := h.store.GetPageByProjectAndNumber(c.Request().Context(), store.GetPageByProjectAndNumberParams{
		ProjectID:  projectID,
		PageNumber: int32(pageNum),
	})
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && page.Kind != pageKindCanvas) {
		return pageID, userID, echo.NewHTTPError(http.StatusNotFound, "canvas not found")
	}
	if err != nil {
		return pageID, userID, echo.NewHTTPError(http.StatusInternalServerError, "failed to get page")
	}
	return page.ID, userID, nil
}

func (h *PageHandler) canvasThreads(c *echo.Context, pageID uuid.UUID, threadID string) ([]CanvasThreadResponse, error) {
	rows, err := h.store.ListCanvasMessages(c.Request().Context(), store.ListCanvasMessagesParams{
		PageID:   pageID,
		ThreadID: pgtype.Text{String: threadID, Valid: threadID != ""},
	})
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to list comments")
	}
	threads := []CanvasThreadResponse{}
	for _, r := range rows {
		if n := len(threads); n == 0 || threads[n-1].ID != r.ThreadID {
			threads = append(threads, CanvasThreadResponse{
				ID: r.ThreadID, Anchor: r.Anchor, Resolved: r.Resolved, CreatedAt: r.ThreadCreatedAt.Time,
			})
		}
		m := CanvasMessageResponse{
			ID: r.MessageID, AuthorID: r.AuthorID, Username: r.Username, FirstName: r.FirstName, LastName: r.LastName,
			Body: r.Body, Via: r.Via, CreatedAt: r.CreatedAt.Time,
		}
		if r.EditedAt.Valid {
			m.EditedAt = &r.EditedAt.Time
		}
		t := &threads[len(threads)-1]
		t.Messages = append(t.Messages, m)
	}
	return threads, nil
}

func (h *PageHandler) respondCanvasThread(c *echo.Context, status int, pageID uuid.UUID, threadID string) error {
	threads, err := h.canvasThreads(c, pageID, threadID)
	if err != nil {
		return err
	}
	if len(threads) == 0 { // its last message was just deleted
		return c.NoContent(http.StatusNoContent)
	}
	return c.JSON(status, threads[0])
}

// changeCanvasThread runs fn with the thread locked, then responds with the thread as it now is.
func (h *PageHandler) changeCanvasThread(c *echo.Context, fn func(q *store.Queries, pageID, userID uuid.UUID, threadID string) error) error {
	pageID, userID, err := h.canvasRequest(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	threadID := c.Param("threadId")
	err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		_, err := q.LockCanvasThread(ctx, store.LockCanvasThreadParams{PageID: pageID, ID: threadID})
		if errors.Is(err, pgx.ErrNoRows) {
			return echo.NewHTTPError(http.StatusNotFound, "comment thread not found")
		}
		if err != nil {
			return err
		}
		return fn(q, pageID, userID, threadID)
	})
	if err != nil {
		return canvasError(err, "failed to save comment")
	}
	return h.respondCanvasThread(c, http.StatusOK, pageID, threadID)
}

// CanvasSync is the live collaboration WebSocket of a canvas page. It checks access itself rather
// than through ProjectMiddleware, so a browser that lost access is told to stop reconnecting.
func (h *PageHandler) CanvasSync(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	pageNum, err := strconv.ParseInt(c.Param("pageNum"), 10, 32)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid page number")
	}
	pageID, err := h.store.GetCanvasPageID(c.Request().Context(), store.GetCanvasPageIDParams{
		ProjectKey: c.Param("projectKey"),
		PageNumber: int32(pageNum),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "canvas not found")
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get page")
	}
	err = h.canvas.Serve(c.Response(), c.Request(), pageID, userID)
	if errors.Is(err, canvas.ErrBusy) {
		return echo.NewHTTPError(http.StatusServiceUnavailable, err.Error())
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to open canvas")
	}
	return nil
}

// ListCanvasComments returns every comment thread on a canvas.
//
//	@Summary		List canvas comments
//	@Description	Returns the comment threads on a canvas page, oldest first.
//	@Tags			Pages
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			pageNum		path		int		true	"Page number"
//	@Success		200			{array}		CanvasThreadResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments [get]
func (h *PageHandler) ListCanvasComments(c *echo.Context) error {
	pageID, _, err := h.canvasRequest(c)
	if err != nil {
		return err
	}
	threads, err := h.canvasThreads(c, pageID, "")
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, threads)
}

// CreateCanvasThread starts a comment thread as the signed-in user.
//
//	@Summary		Create canvas comment
//	@Description	Start a comment thread on a canvas page. The author is always the caller.
//	@Tags			Pages
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string						true	"Project key"
//	@Param			pageNum		path		int							true	"Page number"
//	@Param			body		body		CreateCanvasThreadRequest	true	"Comment"
//	@Success		201			{object}	CanvasThreadResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		409			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments [post]
func (h *PageHandler) CreateCanvasThread(c *echo.Context) error {
	pageID, userID, err := h.canvasRequest(c)
	if err != nil {
		return err
	}
	var req CreateCanvasThreadRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	body, err := canvasBody(req.Body)
	if err != nil {
		return err
	}
	threadID, err := canvasID(req.ID, "thread:", canvasThreadID)
	if err != nil {
		return err
	}
	messageID, err := canvasID(req.MessageID, "msg:", canvasMessageID)
	if err != nil {
		return err
	}
	if req.Anchor == nil {
		var zero float64
		req.Anchor = &CanvasAnchor{Kind: "point", PageID: "page:main", X: &zero, Y: &zero}
	}
	anchor, err := req.Anchor.encode()
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	err = pgx.BeginFunc(ctx, h.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		if err := q.CreateCanvasThread(ctx, store.CreateCanvasThreadParams{PageID: pageID, ID: threadID, Anchor: anchor}); err != nil {
			return err
		}
		return q.CreateCanvasMessage(ctx, store.CreateCanvasMessageParams{
			PageID: pageID, ThreadID: threadID, ID: messageID, AuthorID: userID, Body: body, Via: auth.ViaFromContext(ctx),
		})
	})
	if err != nil {
		return canvasError(err, "failed to create comment")
	}
	return h.respondCanvasThread(c, http.StatusCreated, pageID, threadID)
}

// UpdateCanvasThread resolves, reopens or moves a thread.
//
//	@Summary		Update canvas comment thread
//	@Description	Resolve, reopen or move a comment thread on a canvas page.
//	@Tags			Pages
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string						true	"Project key"
//	@Param			pageNum		path		int							true	"Page number"
//	@Param			threadId	path		string						true	"Thread ID"
//	@Param			body		body		UpdateCanvasThreadRequest	true	"Fields to update"
//	@Success		200			{object}	CanvasThreadResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments/{threadId} [patch]
func (h *PageHandler) UpdateCanvasThread(c *echo.Context) error {
	var req UpdateCanvasThreadRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	params := store.UpdateCanvasThreadParams{}
	if req.Resolved != nil {
		params.Resolved = pgtype.Bool{Bool: *req.Resolved, Valid: true}
	}
	if req.Anchor != nil {
		anchor, err := req.Anchor.encode()
		if err != nil {
			return err
		}
		params.Anchor = anchor
	}
	return h.changeCanvasThread(c, func(q *store.Queries, pageID, _ uuid.UUID, threadID string) error {
		params.PageID, params.ID = pageID, threadID
		return q.UpdateCanvasThread(c.Request().Context(), params)
	})
}

// DeleteCanvasThread deletes a thread: your own, or anyone's as a project admin.
//
//	@Summary		Delete canvas comment thread
//	@Description	Delete a comment thread. Threads with other people's messages need project admin.
//	@Tags			Pages
//	@Param			projectKey	path	string	true	"Project key"
//	@Param			pageNum		path	int		true	"Page number"
//	@Param			threadId	path	string	true	"Thread ID"
//	@Success		204
//	@Failure		403	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments/{threadId} [delete]
func (h *PageHandler) DeleteCanvasThread(c *echo.Context) error {
	isAdmin := c.Request().Header.Get(auth.HeaderProjectRole) == "admin"
	return h.changeCanvasThread(c, func(q *store.Queries, pageID, userID uuid.UUID, threadID string) error {
		n, err := q.DeleteCanvasThread(c.Request().Context(), store.DeleteCanvasThreadParams{
			PageID: pageID, ID: threadID, IsAdmin: isAdmin, UserID: userID,
		})
		if err == nil && n == 0 {
			return echo.NewHTTPError(http.StatusForbidden, "only a project admin can delete other people's comments")
		}
		return err
	})
}

// ReplyCanvasThread adds a message to a thread as the signed-in user.
//
//	@Summary		Reply to canvas comment
//	@Description	Reply to a comment thread. The author is always the caller.
//	@Tags			Pages
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Project key"
//	@Param			pageNum		path		int					true	"Page number"
//	@Param			threadId	path		string				true	"Thread ID"
//	@Param			body		body		CanvasReplyRequest	true	"Reply"
//	@Success		200			{object}	CanvasThreadResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments/{threadId}/messages [post]
func (h *PageHandler) ReplyCanvasThread(c *echo.Context) error {
	var req CanvasReplyRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	body, err := canvasBody(req.Body)
	if err != nil {
		return err
	}
	messageID, err := canvasID(req.ID, "msg:", canvasMessageID)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	return h.changeCanvasThread(c, func(q *store.Queries, pageID, userID uuid.UUID, threadID string) error {
		return q.CreateCanvasMessage(ctx, store.CreateCanvasMessageParams{
			PageID: pageID, ThreadID: threadID, ID: messageID, AuthorID: userID, Body: body, Via: auth.ViaFromContext(ctx),
		})
	})
}

// EditCanvasMessage changes the text of one of your own messages.
//
//	@Summary		Edit canvas comment
//	@Description	Edit your own message in a comment thread.
//	@Tags			Pages
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string						true	"Project key"
//	@Param			pageNum		path		int							true	"Page number"
//	@Param			threadId	path		string						true	"Thread ID"
//	@Param			messageId	path		string						true	"Message ID"
//	@Param			body		body		EditCanvasMessageRequest	true	"New text"
//	@Success		200			{object}	CanvasThreadResponse
//	@Failure		403			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments/{threadId}/messages/{messageId} [patch]
func (h *PageHandler) EditCanvasMessage(c *echo.Context) error {
	var req EditCanvasMessageRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	body, err := canvasBody(req.Body)
	if err != nil {
		return err
	}
	return h.changeCanvasThread(c, func(q *store.Queries, pageID, userID uuid.UUID, threadID string) error {
		n, err := q.EditCanvasMessage(c.Request().Context(), store.EditCanvasMessageParams{
			Body: body, PageID: pageID, ThreadID: threadID, ID: c.Param("messageId"), AuthorID: userID,
		})
		if err == nil && n == 0 {
			return echo.NewHTTPError(http.StatusForbidden, "can only edit your own comments")
		}
		return err
	})
}

// DeleteCanvasMessage deletes a message, and its thread when it was the last one.
//
//	@Summary		Delete canvas comment
//	@Description	Delete your own message, or anyone's as a project admin.
//	@Tags			Pages
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			pageNum		path		int		true	"Page number"
//	@Param			threadId	path		string	true	"Thread ID"
//	@Param			messageId	path		string	true	"Message ID"
//	@Success		200			{object}	CanvasThreadResponse
//	@Success		204
//	@Failure		403	{object}	ErrorResponse
//	@Failure		404	{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/comments/{threadId}/messages/{messageId} [delete]
func (h *PageHandler) DeleteCanvasMessage(c *echo.Context) error {
	ctx := c.Request().Context()
	isAdmin := c.Request().Header.Get(auth.HeaderProjectRole) == "admin"
	return h.changeCanvasThread(c, func(q *store.Queries, pageID, userID uuid.UUID, threadID string) error {
		n, err := q.DeleteCanvasMessage(ctx, store.DeleteCanvasMessageParams{
			PageID: pageID, ThreadID: threadID, ID: c.Param("messageId"), UserID: userID, IsAdmin: isAdmin,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return echo.NewHTTPError(http.StatusForbidden, "can only delete your own comments")
		}
		return q.DeleteEmptyCanvasThread(ctx, store.DeleteEmptyCanvasThreadParams{PageID: pageID, ID: threadID})
	})
}
