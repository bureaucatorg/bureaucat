package handlers

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

const (
	patSettingsKey     = "pat"
	maxPATLifetimeDays = 3650
	patExpirySlack     = 5 * time.Minute
)

// PATHandler handles Personal Access Token endpoints.
type PATHandler struct {
	store store.Querier
	pool  *pgxpool.Pool
}

// NewPATHandler creates a new PATHandler.
func NewPATHandler(store store.Querier, pool *pgxpool.Pool) *PATHandler {
	return &PATHandler{store: store, pool: pool}
}

// PATSettings is the admin policy for Personal Access Tokens; a nil max means no limit.
type PATSettings struct {
	MaxLifetimeDays *int `json:"max_lifetime_days"`
}

// tokenGrantRequest: with selected projects, per-project categories come from project_permissions,
// and a project listed only in project_ids takes them from permissions.
type tokenGrantRequest struct {
	Permissions        map[string]string               `json:"permissions"`
	ProjectAccess      string                          `json:"project_access"`
	ProjectIDs         []uuid.UUID                     `json:"project_ids"`
	ProjectPermissions map[uuid.UUID]map[string]string `json:"project_permissions"`
}

type createTokenRequest struct {
	Name      string          `json:"name"`
	ExpiresAt json.RawMessage `json:"expires_at"`
	tokenGrantRequest
}

type tokenProject struct {
	ID          uuid.UUID         `json:"id"`
	ProjectKey  string            `json:"project_key"`
	Name        string            `json:"name"`
	Permissions map[string]string `json:"permissions"`
}

type tokenResponse struct {
	ID            uuid.UUID         `json:"id"`
	Name          string            `json:"name"`
	Token         string            `json:"token,omitempty"`
	Permissions   map[string]string `json:"permissions"`
	ProjectAccess string            `json:"project_access"`
	Projects      []tokenProject    `json:"projects"`
	ExpiresAt     *time.Time        `json:"expires_at"`
	LastUsedAt    *time.Time        `json:"last_used_at"`
	CreatedAt     time.Time         `json:"created_at"`
}

type validGrant struct {
	permissions   []byte
	projectAccess string
	projectIDs    []uuid.UUID
	projects      map[uuid.UUID][]byte
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	return &t.Time
}

func (h *PATHandler) loadSettings(ctx context.Context) PATSettings {
	var s PATSettings
	if row, err := h.store.GetSetting(ctx, patSettingsKey); err == nil {
		_ = json.Unmarshal(row.Value, &s)
	}
	if s.MaxLifetimeDays != nil && (*s.MaxLifetimeDays < 1 || *s.MaxLifetimeDays > maxPATLifetimeDays) {
		s.MaxLifetimeDays = nil
	}
	return s
}

// validateGrant checks a grant; projects in kept are already on the token and stay even if the user lost access.
func (h *PATHandler) validateGrant(c *echo.Context, userID uuid.UUID, req tokenGrantRequest, kept []uuid.UUID) (validGrant, error) {
	perms, err := auth.ParsePATPermissions(req.Permissions)
	if err != nil {
		return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}

	grant := validGrant{projectAccess: req.ProjectAccess}
	switch req.ProjectAccess {
	case auth.PATProjectAccessAll:
		if len(req.ProjectIDs) > 0 || len(req.ProjectPermissions) > 0 {
			return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, "project_ids and project_permissions must be empty when project_access is all")
		}
		if !perms.Any(auth.PATCategories) {
			return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, "grant at least one permission")
		}
	case auth.PATProjectAccessSelected:
		ids := slices.Clone(req.ProjectIDs)
		for id := range req.ProjectPermissions {
			ids = append(ids, id)
		}
		slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
		ids = slices.Compact(ids)
		if len(ids) == 0 {
			return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, "select at least one project")
		}
		grant.projectIDs = ids
		grant.projects = make(map[uuid.UUID][]byte, len(ids))
		for _, id := range ids {
			projectPerms := perms.Only(auth.PATProjectCategories)
			if raw, ok := req.ProjectPermissions[id]; ok {
				if projectPerms, err = auth.ParsePATPermissions(raw); err != nil {
					return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, err.Error())
				}
				if slices.ContainsFunc(slices.Collect(maps.Keys(projectPerms)), func(cat auth.PATCategory) bool { return !auth.IsPATProjectCategory(cat) }) {
					return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, "project_permissions may only set tasks, pages, cycles, modules, views and project_settings")
				}
			}
			if !projectPerms.Any(auth.PATProjectCategories) {
				return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, "grant each selected project at least one permission")
			}
			if grant.projects[id], err = auth.MarshalPATProjectPermissions(projectPerms); err != nil {
				return validGrant{}, echo.NewHTTPError(http.StatusInternalServerError, "failed to encode permissions")
			}
		}
		perms = perms.Only(auth.PATTokenCategories)
		if err := h.checkGrantable(c, userID, ids, kept); err != nil {
			return validGrant{}, err
		}
	default:
		return validGrant{}, echo.NewHTTPError(http.StatusBadRequest, "project_access must be 'all' or 'selected'")
	}

	if grant.permissions, err = auth.MarshalPATPermissions(perms); err != nil {
		return validGrant{}, echo.NewHTTPError(http.StatusInternalServerError, "failed to encode permissions")
	}
	return grant, nil
}

// checkGrantable refuses projects the user can't reach, except ones already on the token.
func (h *PATHandler) checkGrantable(c *echo.Context, userID uuid.UUID, ids, kept []uuid.UUID) error {
	added := slices.DeleteFunc(slices.Clone(ids), func(id uuid.UUID) bool { return slices.Contains(kept, id) })
	if len(added) == 0 {
		return nil
	}
	n, err := h.store.CountGrantableProjects(c.Request().Context(), store.CountGrantableProjectsParams{
		ProjectIds: added,
		IsAdmin:    c.Request().Header.Get(auth.HeaderUserType) == "admin",
		UserID:     userID,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to check projects")
	}
	if int(n) != len(added) {
		return echo.NewHTTPError(http.StatusBadRequest, "project_ids must be projects you belong to")
	}
	return nil
}

func (h *PATHandler) parseExpiry(ctx context.Context, raw json.RawMessage) (pgtype.Timestamptz, error) {
	if len(raw) == 0 {
		return pgtype.Timestamptz{}, echo.NewHTTPError(http.StatusBadRequest, "expires_at is required: an RFC3339 time, or null for no expiration")
	}
	maxDays := h.loadSettings(ctx).MaxLifetimeDays
	var value *string
	if err := json.Unmarshal(raw, &value); err != nil {
		return pgtype.Timestamptz{}, echo.NewHTTPError(http.StatusBadRequest, "invalid expires_at format, use RFC3339")
	}
	if value == nil {
		if maxDays != nil {
			return pgtype.Timestamptz{}, echo.NewHTTPError(http.StatusBadRequest, "tokens must expire: your administrator set a maximum lifetime")
		}
		return pgtype.Timestamptz{}, nil
	}
	t, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return pgtype.Timestamptz{}, echo.NewHTTPError(http.StatusBadRequest, "invalid expires_at format, use RFC3339")
	}
	now := time.Now()
	if t.Before(now) {
		return pgtype.Timestamptz{}, echo.NewHTTPError(http.StatusBadRequest, "expires_at must be in the future")
	}
	if maxDays != nil && t.After(now.AddDate(0, 0, *maxDays).Add(patExpirySlack)) {
		return pgtype.Timestamptz{}, echo.NewHTTPError(http.StatusBadRequest, "expires_at is beyond the maximum token lifetime")
	}
	return pgtype.Timestamptz{Time: t, Valid: true}, nil
}

// setProjects replaces the token's projects and their permissions inside a transaction.
func setProjects(ctx context.Context, q store.Querier, tokenID uuid.UUID, g validGrant) error {
	if err := q.DeletePersonalAccessTokenProjects(ctx, tokenID); err != nil {
		return err
	}
	for _, id := range g.projectIDs {
		if err := q.AddPersonalAccessTokenProject(ctx, store.AddPersonalAccessTokenProjectParams{TokenID: tokenID, ProjectID: id, Permissions: g.projects[id]}); err != nil {
			return err
		}
	}
	return nil
}

func (h *PATHandler) projectsByToken(ctx context.Context, userID uuid.UUID) (map[uuid.UUID][]tokenProject, error) {
	rows, err := h.store.ListPersonalAccessTokenProjectsByUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]tokenProject{}
	for _, r := range rows {
		out[r.TokenID] = append(out[r.TokenID], tokenProject{
			ID:          r.ProjectID,
			ProjectKey:  r.ProjectKey,
			Name:        r.Name,
			Permissions: auth.UnmarshalPATPermissions(r.Permissions).ProjectStrings(),
		})
	}
	return out, nil
}

func newTokenResponse(id uuid.UUID, name string, permissions []byte, projectAccess string, projects []tokenProject, expiresAt, lastUsedAt, createdAt pgtype.Timestamptz) tokenResponse {
	if projects == nil {
		projects = []tokenProject{}
	}
	return tokenResponse{
		ID:            id,
		Name:          name,
		Permissions:   auth.UnmarshalPATPermissions(permissions).Strings(),
		ProjectAccess: projectAccess,
		Projects:      projects,
		ExpiresAt:     timePtr(expiresAt),
		LastUsedAt:    timePtr(lastUsedAt),
		CreatedAt:     createdAt.Time,
	}
}

// CreateToken creates a new Personal Access Token.
func (h *PATHandler) CreateToken(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get("X-User-ID"))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	var req createTokenRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	req.Name = strings.TrimSpace(req.Name)
	if req.Name == "" || len(req.Name) > 100 {
		return echo.NewHTTPError(http.StatusBadRequest, "name is required and must be 100 characters or less")
	}
	ctx := c.Request().Context()
	expiresAt, err := h.parseExpiry(ctx, req.ExpiresAt)
	if err != nil {
		return err
	}
	grant, err := h.validateGrant(c, userID, req.tokenGrantRequest, nil)
	if err != nil {
		return err
	}

	randomBytes := make([]byte, 32)
	if _, err := rand.Read(randomBytes); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to generate token")
	}
	plaintext := "bcat_" + hex.EncodeToString(randomBytes)

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create token")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	pat, err := q.CreatePersonalAccessToken(ctx, store.CreatePersonalAccessTokenParams{
		UserID:        userID,
		Name:          req.Name,
		TokenHash:     auth.HashToken(plaintext),
		ExpiresAt:     expiresAt,
		Permissions:   grant.permissions,
		ProjectAccess: grant.projectAccess,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create token")
	}
	if err := setProjects(ctx, q, pat.ID, grant); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create token")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create token")
	}

	projects, err := h.projectsByToken(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load token projects")
	}
	resp := newTokenResponse(pat.ID, pat.Name, pat.Permissions, pat.ProjectAccess, projects[pat.ID], pat.ExpiresAt, pat.LastUsedAt, pat.CreatedAt)
	resp.Token = plaintext
	return c.JSON(http.StatusCreated, resp)
}

// ListTokens lists the current user's Personal Access Tokens and the lifetime policy.
func (h *PATHandler) ListTokens(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get("X-User-ID"))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}
	ctx := c.Request().Context()

	tokens, err := h.store.ListPersonalAccessTokensByUser(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list tokens")
	}
	projects, err := h.projectsByToken(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list tokens")
	}

	resp := make([]tokenResponse, len(tokens))
	for i, t := range tokens {
		resp[i] = newTokenResponse(t.ID, t.Name, t.Permissions, t.ProjectAccess, projects[t.ID], t.ExpiresAt, t.LastUsedAt, t.CreatedAt)
	}
	return c.JSON(http.StatusOK, map[string]any{
		"tokens":            resp,
		"max_lifetime_days": h.loadSettings(ctx).MaxLifetimeDays,
	})
}

// UpdateToken replaces a token's permissions and project access; name and expiry stay fixed.
func (h *PATHandler) UpdateToken(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get("X-User-ID"))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}
	tokenID, err := uuid.Parse(c.Param("tokenId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid token ID")
	}

	var req tokenGrantRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	ctx := c.Request().Context()
	current, err := h.projectsByToken(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load token projects")
	}
	var kept []uuid.UUID
	for _, p := range current[tokenID] {
		kept = append(kept, p.ID)
	}
	grant, err := h.validateGrant(c, userID, req, kept)
	if err != nil {
		return err
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update token")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	row, err := q.UpdatePersonalAccessTokenGrant(ctx, store.UpdatePersonalAccessTokenGrantParams{
		ID:            tokenID,
		UserID:        userID,
		Permissions:   grant.permissions,
		ProjectAccess: grant.projectAccess,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "token not found")
	}
	if err := setProjects(ctx, q, row.ID, grant); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update token")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update token")
	}

	projects, err := h.projectsByToken(ctx, userID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load token projects")
	}
	return c.JSON(http.StatusOK, newTokenResponse(row.ID, row.Name, row.Permissions, row.ProjectAccess, projects[row.ID], row.ExpiresAt, row.LastUsedAt, row.CreatedAt))
}

// DeleteToken deletes a Personal Access Token.
func (h *PATHandler) DeleteToken(c *echo.Context) error {
	userID, err := uuid.Parse(c.Request().Header.Get("X-User-ID"))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user")
	}

	tokenID, err := uuid.Parse(c.Param("tokenId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid token ID")
	}

	err = h.store.DeletePersonalAccessToken(c.Request().Context(), store.DeletePersonalAccessTokenParams{
		ID:     tokenID,
		UserID: userID,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete token")
	}

	return c.JSON(http.StatusOK, map[string]string{
		"message": "Token deleted",
	})
}

// GetPATSettings returns the token lifetime policy (admin only).
func (h *PATHandler) GetPATSettings(c *echo.Context) error {
	return c.JSON(http.StatusOK, h.loadSettings(c.Request().Context()))
}

// UpdatePATSettings sets the maximum token lifetime and shortens existing tokens that exceed it (admin only).
func (h *PATHandler) UpdatePATSettings(c *echo.Context) error {
	var req PATSettings
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if req.MaxLifetimeDays != nil && (*req.MaxLifetimeDays < 1 || *req.MaxLifetimeDays > maxPATLifetimeDays) {
		return echo.NewHTTPError(http.StatusBadRequest, "max_lifetime_days must be between 1 and 3650, or null for no limit")
	}
	value, err := json.Marshal(req)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to marshal settings")
	}

	ctx := c.Request().Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	if _, err := q.UpsertSetting(ctx, store.UpsertSettingParams{Key: patSettingsKey, Value: value}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}
	var capped int64
	if req.MaxLifetimeDays != nil {
		if capped, err = q.CapPersonalAccessTokenExpiry(ctx, int32(*req.MaxLifetimeDays)); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to shorten existing tokens")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update settings")
	}
	return c.JSON(http.StatusOK, map[string]any{
		"max_lifetime_days": req.MaxLifetimeDays,
		"tokens_shortened":  capped,
	})
}
