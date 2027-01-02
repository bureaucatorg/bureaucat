package server

import (
	"net/http"
	"strings"
	"testing"

	"bureaucat/internal/auth"
)

// patDeniedRoutes are authenticated or public /api/v1 routes deliberately left out of the PAT permission map.
// Admin and assistant routes reject PATs and are skipped wholesale.
var patDeniedRoutes = map[string]bool{
	"GET /api/v1/auth/sso/{}":            true,
	"GET /api/v1/auth/sso/{}/callback":   true,
	"POST /api/v1/signin":                true,
	"POST /api/v1/signup":                true,
	"POST /api/v1/token_refresh":         true,
	"POST /api/v1/logout":                true,
	"GET /api/v1/health":                 true,
	"GET /api/v1/ht/":                    true,
	"GET /api/v1/openapi.json":           true,
	"GET /api/v1/og-image":               true,
	"GET /api/v1/settings/branding":      true,
	"GET /api/v1/settings/branding/{}":   true,
	"GET /api/v1/settings/signup":        true,
	"GET /api/v1/settings/festive_theme": true,
	"GET /api/v1/settings/demo":          true,
	"GET /api/v1/settings/sso":           true,

	// Token management never accepts a PAT.
	"GET /api/v1/me/tokens":       true,
	"POST /api/v1/me/tokens":      true,
	"PATCH /api/v1/me/tokens/{}":  true,
	"DELETE /api/v1/me/tokens/{}": true,

	// Canvas live sync and display settings are for browsers.
	"GET /api/v1/settings/canvas":                  true,
	"GET /api/v1/projects/{}/pages/{}/canvas/sync": true,

	// Admin-only project moves between workspaces, outside the project group.
	"PATCH /api/v1/projects/{}/workspace":           true,
	"GET /api/v1/projects/{}/workspace/move-impact": true,

	// Forge webhook (public, secret-authenticated) and git connections (expose secrets).
	"POST /api/v1/webhooks/git/{}":                                true,
	"GET /api/v1/workspaces/{}/git/connections":                   true,
	"POST /api/v1/workspaces/{}/git/connections":                  true,
	"PATCH /api/v1/workspaces/{}/git/connections/{}":              true,
	"DELETE /api/v1/workspaces/{}/git/connections/{}":             true,
	"POST /api/v1/workspaces/{}/git/connections/{}/rotate_secret": true,

	// Outgoing webhooks send workspace data elsewhere.
	"GET /api/v1/workspaces/{}/webhooks": true,
	"POST /api/v1/workspaces/{}/webhooks": true,
	"PATCH /api/v1/workspaces/{}/webhooks/{}": true,
	"DELETE /api/v1/workspaces/{}/webhooks/{}": true,
	"POST /api/v1/workspaces/{}/webhooks/{}/rotate_secret": true,
	"POST /api/v1/workspaces/{}/webhooks/{}/test": true,
	"GET /api/v1/workspaces/{}/webhooks/{}/deliveries": true,
	"POST /api/v1/workspaces/{}/webhooks/{}/deliveries/{}/redeliver": true,
}

func TestPATRouteMapCoversRoutes(t *testing.T) {
	s := newRouteTestServer()

	methods := map[string]bool{http.MethodGet: true, http.MethodPost: true, http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true}
	routes := map[string]bool{}
	for _, r := range s.echo.Router().Routes() {
		if !methods[r.Method] || !strings.HasPrefix(r.Path, "/api/v1/") {
			continue
		}
		routes[auth.PATRouteKey(r.Method, r.Path)] = true
	}

	mapped := map[string]bool{}
	for _, key := range auth.PATRouteKeys() {
		mapped[key] = true
		if !routes[key] {
			t.Errorf("stale PAT permission for %s: route no longer exists", key)
		}
		if patDeniedRoutes[key] {
			t.Errorf("%s is both mapped and in patDeniedRoutes", key)
		}
	}
	for key := range routes {
		path := strings.SplitN(key, " ", 2)[1]
		if strings.HasPrefix(path, "/api/v1/admin/") || strings.HasPrefix(path, "/api/v1/assistant/") {
			if mapped[key] {
				t.Errorf("%s rejects PATs and must not be mapped", key)
			}
			continue
		}
		if !mapped[key] && !patDeniedRoutes[key] {
			t.Errorf("%s has no PAT permission: map it in internal/auth/pat_routes.go or list it in patDeniedRoutes", key)
		}
	}
	for key := range patDeniedRoutes {
		if !routes[key] {
			t.Errorf("stale patDeniedRoutes entry %s: route no longer exists", key)
		}
	}
}
