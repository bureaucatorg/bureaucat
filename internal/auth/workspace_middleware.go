package auth

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/store"
)

const (
	// HeaderWorkspaceID is the header name for the workspace ID.
	HeaderWorkspaceID = "X-Workspace-ID"
	// HeaderWorkspaceKey is the header name for the workspace key.
	HeaderWorkspaceKey = "X-Workspace-Key"
	// HeaderWorkspaceRole is the caller's workspace role ("admin" for global admins).
	HeaderWorkspaceRole = "X-Workspace-Role"
)

// WorkspaceMiddleware returns an Echo middleware that validates workspace access.
// It expects a :workspaceKey path parameter and the auth headers to be set.
// Global admins can access any workspace; other users must be a workspace member.
// Sets X-Workspace-ID, X-Workspace-Key and X-Workspace-Role for downstream handlers.
func WorkspaceMiddleware(queryer store.Querier) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			workspaceKey := c.Param("workspaceKey")
			if workspaceKey == "" {
				return echo.NewHTTPError(http.StatusBadRequest, "workspace key is required")
			}

			userIDStr := c.Request().Header.Get(HeaderUserID)
			userID, err := uuid.Parse(userIDStr)
			if err != nil {
				return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
			}

			ctx := c.Request().Context()

			workspace, err := queryer.GetWorkspaceByKey(ctx, workspaceKey)
			if err != nil {
				return echo.NewHTTPError(http.StatusNotFound, "workspace not found")
			}

			role := "admin"
			if c.Request().Header.Get(HeaderUserType) != "admin" {
				role, err = queryer.GetWorkspaceMemberRole(ctx, store.GetWorkspaceMemberRoleParams{
					WorkspaceID: workspace.ID,
					UserID:      userID,
				})
				if errors.Is(err, pgx.ErrNoRows) {
					return echo.NewHTTPError(http.StatusForbidden, "access denied: not a workspace member")
				}
				if err != nil {
					return echo.NewHTTPError(http.StatusInternalServerError, "failed to check membership")
				}
			}

			c.Request().Header.Set(HeaderWorkspaceID, workspace.ID.String())
			c.Request().Header.Set(HeaderWorkspaceKey, workspace.WorkspaceKey)
			c.Request().Header.Set(HeaderWorkspaceRole, role)

			return next(c)
		}
	}
}

// WorkspaceAdminMiddleware requires the workspace admin role (global admins
// qualify). Use it after WorkspaceMiddleware.
func WorkspaceAdminMiddleware() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if c.Request().Header.Get(HeaderWorkspaceRole) != "admin" {
				return echo.NewHTTPError(http.StatusForbidden, "workspace admin access required")
			}
			return next(c)
		}
	}
}
