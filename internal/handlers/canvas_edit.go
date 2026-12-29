package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	inkspace "github.com/codingcoffee/inkspace/go"
	"github.com/codingcoffee/inkspace/go/engine"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/canvas"
)

type EditCanvasRequest struct {
	Ops json.RawMessage `json:"ops" swaggertype:"array,object"`
}

type ImportCanvasMermaidRequest struct {
	Source string `json:"source"`
}

type CanvasEditErrorResponse struct {
	Message string           `json:"message"`
	Errors  []engine.OpError `json:"errors"`
}

// Comments as Inkspace describes them, so a reader sees the discussion next to the shapes.
type inkspaceMessage struct {
	ID         string `json:"id"`
	AuthorID   string `json:"authorId"`
	AuthorName string `json:"authorName"`
	Body       string `json:"body"`
	CreatedAt  int64  `json:"createdAt"`
	EditedAt   *int64 `json:"editedAt"`
}

type inkspaceThread struct {
	ID        string            `json:"id"`
	Anchor    json.RawMessage   `json:"anchor"`
	Resolved  bool              `json:"resolved"`
	CreatedAt int64             `json:"createdAt"`
	Messages  []inkspaceMessage `json:"messages"`
}

func inkspaceThreads(threads []CanvasThreadResponse) []inkspaceThread {
	out := make([]inkspaceThread, 0, len(threads))
	for _, t := range threads {
		it := inkspaceThread{ID: t.ID, Anchor: t.Anchor, Resolved: t.Resolved, CreatedAt: t.CreatedAt.UnixMilli()}
		for _, m := range t.Messages {
			name := strings.TrimSpace(m.FirstName + " " + m.LastName)
			if name == "" {
				name = m.Username
			}
			im := inkspaceMessage{
				ID: m.ID, AuthorID: m.AuthorID.String(), AuthorName: canvas.AuthorName(name, m.Via),
				Body: m.Body, CreatedAt: m.CreatedAt.UnixMilli(),
			}
			if m.EditedAt != nil {
				edited := m.EditedAt.UnixMilli()
				im.EditedAt = &edited
			}
			it.Messages = append(it.Messages, im)
		}
		out = append(out, it)
	}
	return out
}

func canvasEngineError(err error, message string) error {
	var script *engine.ScriptError
	switch {
	case errors.As(err, &script):
		return echo.NewHTTPError(http.StatusBadRequest, script.Message)
	case errors.Is(err, engine.ErrTooLarge):
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "too much data for one request")
	case errors.Is(err, engine.ErrTimeout):
		return echo.NewHTTPError(http.StatusServiceUnavailable, "the canvas took too long to process")
	case errors.Is(err, canvas.ErrBusy):
		return echo.NewHTTPError(http.StatusServiceUnavailable, err.Error())
	case errors.Is(err, inkspace.ErrNotFound):
		return echo.NewHTTPError(http.StatusNotFound, "canvas not found")
	case errors.Is(err, inkspace.ErrForbidden):
		return echo.NewHTTPError(http.StatusForbidden, "you can't edit this canvas")
	}
	return echo.NewHTTPError(http.StatusInternalServerError, message)
}

func respondCanvasEdit(c *echo.Context, res engine.Result, err error) error {
	if err != nil {
		return canvasEngineError(err, "failed to edit canvas")
	}
	if !res.OK {
		return c.JSON(http.StatusUnprocessableEntity, CanvasEditErrorResponse{Message: "nothing was changed", Errors: res.Errors})
	}
	return c.JSON(http.StatusOK, res)
}

// ReadCanvas describes what is on a canvas.
//
//	@Summary		Read canvas
//	@Description	Returns the shapes, connections, text and comments on a canvas page.
//	@Tags			Pages
//	@Produce		plain
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			pageNum		path		int		true	"Page number"
//	@Param			format		query		string	false	"text (default), json, markdown or mermaid"
//	@Param			ids			query		string	false	"Only these shapes, with their full text (comma-separated)"
//	@Success		200			{string}	string
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/canvas [get]
func (h *PageHandler) ReadCanvas(c *echo.Context) error {
	pageID, _, err := h.canvasRequest(c)
	if err != nil {
		return err
	}
	threads, err := h.canvasThreads(c, pageID, "")
	if err != nil {
		return err
	}
	opts := engine.ReadOptions{Format: c.QueryParam("format")}
	// Always set: without it, Inkspace would show comments forged inside the board data.
	if opts.Threads, err = json.Marshal(inkspaceThreads(threads)); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to read canvas")
	}
	for id := range strings.SplitSeq(c.QueryParam("ids"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			opts.IDs = append(opts.IDs, id)
		}
	}
	text, err := h.canvas.Read(c.Request().Context(), pageID, opts)
	if err != nil {
		return canvasEngineError(err, "failed to read canvas")
	}
	return c.String(http.StatusOK, text)
}

// EditCanvas applies a batch of operations to a canvas, live for everyone on it.
//
//	@Summary		Edit canvas
//	@Description	Applies Inkspace operations as one batch: if any is invalid, nothing changes.
//	@Tags			Pages
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Project key"
//	@Param			pageNum		path		int					true	"Page number"
//	@Param			body		body		EditCanvasRequest	true	"Operations"
//	@Success		200			{object}	engine.Result
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		422			{object}	CanvasEditErrorResponse
//	@Failure		503			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/canvas/ops [post]
func (h *PageHandler) EditCanvas(c *echo.Context) error {
	pageID, userID, err := h.canvasRequest(c)
	if err != nil {
		return err
	}
	var req EditCanvasRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	var ops []map[string]json.RawMessage
	if err := json.Unmarshal(req.Ops, &ops); err != nil || len(ops) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "ops must be a non-empty array of operations")
	}
	for i, op := range ops {
		// Bureaucat shows one board per canvas, so shapes on another one would be out of reach.
		if string(op["op"]) == `"createPage"` {
			return c.JSON(http.StatusUnprocessableEntity, CanvasEditErrorResponse{
				Message: "nothing was changed",
				Errors:  []engine.OpError{{Op: i, Path: "/op", Message: "a canvas has a single page; createPage is not available"}},
			})
		}
	}
	ctx := c.Request().Context()
	res, err := h.canvas.Apply(ctx, pageID, userID, auth.ViaFromContext(ctx), req.Ops)
	return respondCanvasEdit(c, res, err)
}

// ImportCanvasMermaid adds a Mermaid flowchart to a canvas as editable shapes.
//
//	@Summary		Import Mermaid into canvas
//	@Description	Adds a Mermaid flowchart to a canvas page as shapes, arrows and frames.
//	@Tags			Pages
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string						true	"Project key"
//	@Param			pageNum		path		int							true	"Page number"
//	@Param			body		body		ImportCanvasMermaidRequest	true	"Diagram"
//	@Success		200			{object}	engine.Result
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		503			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/pages/{pageNum}/canvas/mermaid [post]
func (h *PageHandler) ImportCanvasMermaid(c *echo.Context) error {
	pageID, userID, err := h.canvasRequest(c)
	if err != nil {
		return err
	}
	var req ImportCanvasMermaidRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if strings.TrimSpace(req.Source) == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "source is required")
	}
	ctx := c.Request().Context()
	res, err := h.canvas.ImportMermaid(ctx, pageID, userID, auth.ViaFromContext(ctx), req.Source)
	return respondCanvasEdit(c, res, err)
}
