package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/gitforge"
	"bureaucat/internal/store"
)

var gitProjectScopes = []string{"all", "only", "except"}

// GitConnectionResponse is a workspace's forge webhook endpoint.
type GitConnectionResponse struct {
	ID              uuid.UUID          `json:"id"`
	Provider        string             `json:"provider"`
	Name            string             `json:"name"`
	Secret          string             `json:"secret"`
	HasSigningToken bool               `json:"has_signing_token"`
	ProjectScope    string             `json:"project_scope"`
	ProjectIDs      []uuid.UUID        `json:"project_ids"`
	LastDeliveryAt  *time.Time         `json:"last_delivery_at,omitempty"`
	Errors          []GitErrorResponse `json:"errors"`
	CreatedAt       time.Time          `json:"created_at"`
}

// GitErrorResponse is one recent webhook or auto-close failure.
type GitErrorResponse struct {
	ID         uuid.UUID `json:"id"`
	Event      string    `json:"event,omitempty"`
	Message    string    `json:"message"`
	TaskID     string    `json:"task_id,omitempty"`
	TaskTitle  string    `json:"task_title,omitempty"`
	ProjectKey string    `json:"project_key,omitempty"`
	TaskNumber int       `json:"task_number,omitempty"`
	CreatedAt  time.Time `json:"created_at"`
}

// GitConnectionRequest creates or edits a connection. Provider is fixed after creation;
// SigningToken (GitLab only, "" removes it) is read only on edit.
type GitConnectionRequest struct {
	Provider     string   `json:"provider"`
	Name         *string  `json:"name"`
	ProjectScope *string  `json:"project_scope"`
	ProjectIDs   []string `json:"project_ids"`
	SigningToken *string  `json:"signing_token"`
}

func newGitSecret() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

func workspaceIDFromHeader(c *echo.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Request().Header.Get(auth.HeaderWorkspaceID))
	if err != nil {
		return uuid.Nil, echo.NewHTTPError(http.StatusInternalServerError, "invalid workspace ID in context")
	}
	return id, nil
}

// gitConnectionFromPath loads :connectionId, 404ing connections of other workspaces.
func (h *TaskHandler) gitConnectionFromPath(c *echo.Context) (store.GitConnection, error) {
	workspaceID, err := workspaceIDFromHeader(c)
	if err != nil {
		return store.GitConnection{}, err
	}
	id, err := uuid.Parse(c.Param("connectionId"))
	if err != nil {
		return store.GitConnection{}, echo.NewHTTPError(http.StatusNotFound, "connection not found")
	}
	conn, err := h.store.GetGitConnection(c.Request().Context(), id)
	if err != nil || conn.WorkspaceID != workspaceID {
		return store.GitConnection{}, echo.NewHTTPError(http.StatusNotFound, "connection not found")
	}
	return conn, nil
}

func (h *TaskHandler) gitConnectionResponse(c *echo.Context, conn store.GitConnection) (GitConnectionResponse, error) {
	ctx := c.Request().Context()
	projectIDs, err := h.store.ListGitConnectionProjectIDs(ctx, conn.ID)
	if err != nil {
		return GitConnectionResponse{}, echo.NewHTTPError(http.StatusInternalServerError, "failed to load connection projects")
	}
	rows, err := h.store.ListGitConnectionErrors(ctx, conn.ID)
	if err != nil {
		return GitConnectionResponse{}, echo.NewHTTPError(http.StatusInternalServerError, "failed to load connection errors")
	}
	errs := make([]GitErrorResponse, len(rows))
	for i, r := range rows {
		errs[i] = GitErrorResponse{ID: r.ID, Event: r.Event, Message: r.Message, CreatedAt: r.CreatedAt.Time}
	}
	return GitConnectionResponse{
		ID:              conn.ID,
		Provider:        conn.Provider,
		Name:            conn.Name,
		Secret:          conn.Secret,
		HasSigningToken: conn.SigningToken != "",
		ProjectScope:    conn.ProjectScope,
		ProjectIDs:      projectIDs,
		LastDeliveryAt:  timestamptzToTimePtr(conn.LastDeliveryAt),
		Errors:          errs,
		CreatedAt:       conn.CreatedAt.Time,
	}, nil
}

// validateProjectScope checks the scope and resolves project IDs to projects in the workspace.
func validateProjectScope(c *echo.Context, q store.Querier, workspaceID uuid.UUID, scope string, rawIDs []string) ([]uuid.UUID, error) {
	if !slices.Contains(gitProjectScopes, scope) {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "project_scope must be all, only or except")
	}
	if scope == "all" {
		return nil, nil
	}
	ids := make([]uuid.UUID, 0, len(rawIDs))
	seen := map[uuid.UUID]bool{}
	for _, raw := range rawIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			return nil, echo.NewHTTPError(http.StatusBadRequest, "invalid project id")
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "pick at least one project")
	}
	found, err := q.FilterWorkspaceProjectIDs(c.Request().Context(), store.FilterWorkspaceProjectIDsParams{WorkspaceID: workspaceID, Ids: ids})
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to check projects")
	}
	if len(found) != len(ids) {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "every project must belong to this workspace")
	}
	return found, nil
}

func (h *TaskHandler) replaceGitConnectionProjects(c *echo.Context, q *store.Queries, connID uuid.UUID, ids []uuid.UUID) error {
	ctx := c.Request().Context()
	if err := q.ClearGitConnectionProjects(ctx, connID); err != nil {
		return err
	}
	for _, id := range ids {
		if err := q.AddGitConnectionProject(ctx, store.AddGitConnectionProjectParams{ConnectionID: connID, ProjectID: id}); err != nil {
			return err
		}
	}
	return nil
}

// ListGitConnections lists the workspace's forge connections, secrets included.
//
//	@Summary	List git connections
//	@Tags		Git
//	@Produce	json
//	@Param		workspaceKey	path		string	true	"Workspace key"
//	@Success	200				{array}		GitConnectionResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/git/connections [get]
func (h *TaskHandler) ListGitConnections(c *echo.Context) error {
	workspaceID, err := workspaceIDFromHeader(c)
	if err != nil {
		return err
	}
	conns, err := h.store.ListGitConnections(c.Request().Context(), workspaceID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list connections")
	}
	out := make([]GitConnectionResponse, 0, len(conns))
	for _, conn := range conns {
		resp, err := h.gitConnectionResponse(c, conn)
		if err != nil {
			return err
		}
		out = append(out, resp)
	}
	return c.JSON(http.StatusOK, out)
}

// CreateGitConnection adds a forge connection with a generated secret.
//
//	@Summary	Create git connection
//	@Tags		Git
//	@Accept		json
//	@Produce	json
//	@Param		workspaceKey	path		string					true	"Workspace key"
//	@Param		body			body		GitConnectionRequest	true	"Connection"
//	@Success	201				{object}	GitConnectionResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/git/connections [post]
func (h *TaskHandler) CreateGitConnection(c *echo.Context) error {
	workspaceID, err := workspaceIDFromHeader(c)
	if err != nil {
		return err
	}
	var req GitConnectionRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if !slices.Contains(gitforge.Providers, req.Provider) {
		return echo.NewHTTPError(http.StatusBadRequest, "provider must be github, gitlab, gitea or forgejo")
	}
	name := ""
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
	}
	if name == "" || len(name) > 100 {
		return echo.NewHTTPError(http.StatusBadRequest, "name must be 1-100 characters")
	}
	scope := "all"
	if req.ProjectScope != nil {
		scope = *req.ProjectScope
	}
	projectIDs, err := validateProjectScope(c, h.store, workspaceID, scope, req.ProjectIDs)
	if err != nil {
		return err
	}
	secret, err := newGitSecret()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to generate secret")
	}
	userID, _ := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))

	ctx := c.Request().Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create connection")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	conn, err := q.CreateGitConnection(ctx, store.CreateGitConnectionParams{
		WorkspaceID:  workspaceID,
		Provider:     req.Provider,
		Name:         name,
		Secret:       secret,
		ProjectScope: scope,
		CreatedBy:    pgtype.UUID{Bytes: userID, Valid: userID != uuid.Nil},
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create connection")
	}
	if err := h.replaceGitConnectionProjects(c, q, conn.ID, projectIDs); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save connection projects")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create connection")
	}
	resp, err := h.gitConnectionResponse(c, conn)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, resp)
}

// UpdateGitConnection renames a connection, changes its projects or sets its GitLab signing token.
//
//	@Summary	Update git connection
//	@Tags		Git
//	@Accept		json
//	@Produce	json
//	@Param		workspaceKey	path		string					true	"Workspace key"
//	@Param		connectionId	path		string					true	"Connection ID"
//	@Param		body			body		GitConnectionRequest	true	"Changes"
//	@Success	200				{object}	GitConnectionResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/git/connections/{connectionId} [patch]
func (h *TaskHandler) UpdateGitConnection(c *echo.Context) error {
	conn, err := h.gitConnectionFromPath(c)
	if err != nil {
		return err
	}
	var req GitConnectionRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	name := conn.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 100 {
			return echo.NewHTTPError(http.StatusBadRequest, "name must be 1-100 characters")
		}
	}
	signingToken := conn.SigningToken
	if req.SigningToken != nil {
		signingToken = strings.TrimSpace(*req.SigningToken)
		if signingToken != "" {
			if conn.Provider != gitforge.GitLab {
				return echo.NewHTTPError(http.StatusBadRequest, "only GitLab connections use a signing token")
			}
			if _, err := gitforge.DecodeSigningToken(signingToken); err != nil {
				return echo.NewHTTPError(http.StatusBadRequest, err.Error())
			}
		}
	}
	scope := conn.ProjectScope
	replaceProjects := req.ProjectScope != nil || req.ProjectIDs != nil
	var projectIDs []uuid.UUID
	if replaceProjects {
		if req.ProjectScope != nil {
			scope = *req.ProjectScope
		}
		if projectIDs, err = validateProjectScope(c, h.store, conn.WorkspaceID, scope, req.ProjectIDs); err != nil {
			return err
		}
	}

	ctx := c.Request().Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update connection")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	updated, err := q.UpdateGitConnection(ctx, store.UpdateGitConnectionParams{ID: conn.ID, Name: name, ProjectScope: scope, SigningToken: signingToken})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update connection")
	}
	if replaceProjects {
		if err := h.replaceGitConnectionProjects(c, q, conn.ID, projectIDs); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to save connection projects")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update connection")
	}
	resp, err := h.gitConnectionResponse(c, updated)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, resp)
}

// RotateGitConnectionSecret replaces the secret; the forge must be updated to match.
//
//	@Summary	Rotate git connection secret
//	@Tags		Git
//	@Produce	json
//	@Param		workspaceKey	path		string	true	"Workspace key"
//	@Param		connectionId	path		string	true	"Connection ID"
//	@Success	200				{object}	GitConnectionResponse
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/git/connections/{connectionId}/rotate_secret [post]
func (h *TaskHandler) RotateGitConnectionSecret(c *echo.Context) error {
	conn, err := h.gitConnectionFromPath(c)
	if err != nil {
		return err
	}
	secret, err := newGitSecret()
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to generate secret")
	}
	updated, err := h.store.RotateGitConnectionSecret(c.Request().Context(), store.RotateGitConnectionSecretParams{ID: conn.ID, Secret: secret})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to rotate secret")
	}
	resp, err := h.gitConnectionResponse(c, updated)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, resp)
}

// DeleteGitConnection removes a connection; the pull requests it delivered stay linked to their tasks.
//
//	@Summary	Delete git connection
//	@Tags		Git
//	@Param		workspaceKey	path	string	true	"Workspace key"
//	@Param		connectionId	path	string	true	"Connection ID"
//	@Success	204
//	@Security	BearerAuth
//	@Router		/workspaces/{workspaceKey}/git/connections/{connectionId} [delete]
func (h *TaskHandler) DeleteGitConnection(c *echo.Context) error {
	conn, err := h.gitConnectionFromPath(c)
	if err != nil {
		return err
	}
	if err := h.store.DeleteGitConnection(c.Request().Context(), conn.ID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete connection")
	}
	return c.NoContent(http.StatusNoContent)
}
