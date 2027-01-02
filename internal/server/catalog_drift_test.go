package server

import (
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"bureaucat/internal/assistant"
	"bureaucat/internal/handlers"
	"bureaucat/internal/store"
)

// nonCatalogRoutes are /api/v1 routes deliberately absent from the assistant catalog.
// Admin and assistant routes reject PATs and are skipped wholesale.
var nonCatalogRoutes = map[string]bool{
	// Auth, sessions, PAT management and public plumbing.
	"GET /api/v1/auth/sso/{}":            true,
	"GET /api/v1/auth/sso/{}/callback":   true,
	"POST /api/v1/signin":                true,
	"POST /api/v1/signup":                true,
	"POST /api/v1/token_refresh":         true,
	"POST /api/v1/logout":                true,
	"GET /api/v1/me/tokens":              true,
	"POST /api/v1/me/tokens":             true,
	"PATCH /api/v1/me/tokens/{}":         true,
	"DELETE /api/v1/me/tokens/{}":        true,
	"GET /api/v1/health":                 true,
	"GET /api/v1/ht/":                    true,
	"GET /api/v1/openapi.json":           true,
	"GET /api/v1/og-image":               true,
	"GET /api/v1/releases":               true,
	"GET /api/v1/settings/branding":      true,
	"GET /api/v1/settings/branding/{}":   true,
	"GET /api/v1/settings/signup":        true,
	"GET /api/v1/settings/festive_theme": true,
	"GET /api/v1/settings/demo":          true,
	"GET /api/v1/settings/sso":           true,
	"GET /api/v1/settings/canvas":        true,
	"GET /api/v1/uploads/{}":             true,
	"POST /api/v1/uploads":               true,

	// Command-palette quick search; the assistant uses /search/advanced.
	"GET /api/v1/search": true,

	// Admin-authored UI content, not useful to the assistant.
	"GET /api/v1/settings/dashboard_message": true,

	// Not catalogued yet; candidates for new tools.
	"GET /api/v1/graph":                                              true,
	"GET /api/v1/graph/filters":                                      true,
	"GET /api/v1/users/{}/activity/graph":                            true,
	"GET /api/v1/me/notification_settings":                           true,
	"PUT /api/v1/me/notification_settings":                           true,
	"GET /api/v1/me/notifications/unread_count":                      true,
	"POST /api/v1/workspaces":                                        true,
	"PATCH /api/v1/workspaces/{}":                                    true,
	"DELETE /api/v1/workspaces/{}":                                   true,
	"POST /api/v1/workspaces/{}/members":                             true,
	"DELETE /api/v1/workspaces/{}/members/{}":                        true,
	"PATCH /api/v1/workspaces/{}/members/{}":                         true,
	"GET /api/v1/workspaces/{}/members/{}/projects":                  true,
	"GET /api/v1/workspaces/{}/members/search":                       true,
	"PATCH /api/v1/projects/{}/disabled":                             true,
	"PATCH /api/v1/projects/{}/workspace":                            true,
	"GET /api/v1/projects/{}/workspace/move-impact":                  true,
	"PATCH /api/v1/projects/{}/views/reorder":                        true,
	"GET /api/v1/projects/{}/tasks/{}/activity/verify":               true,
	"DELETE /api/v1/projects/{}/tasks/{}/attachments/{}":             true,
	"DELETE /api/v1/projects/{}/tasks/{}/comments/{}/attachments/{}": true,

	// Canvas live sync, and deletes and edits of canvas comments, are UI-only.
	"GET /api/v1/projects/{}/pages/{}/canvas/sync":                true,
	"DELETE /api/v1/projects/{}/pages/{}/comments/{}":             true,
	"PATCH /api/v1/projects/{}/pages/{}/comments/{}/messages/{}":  true,
	"DELETE /api/v1/projects/{}/pages/{}/comments/{}/messages/{}": true,

	// Emoji reactions are UI-only.
	"GET /api/v1/projects/{}/tasks/{}/reactions":                true,
	"POST /api/v1/projects/{}/tasks/{}/reactions":               true,
	"DELETE /api/v1/projects/{}/tasks/{}/reactions":             true,
	"POST /api/v1/projects/{}/tasks/{}/comments/{}/reactions":   true,
	"DELETE /api/v1/projects/{}/tasks/{}/comments/{}/reactions": true,

	// Git: public webhook, secret-bearing connections and admin auto-close settings are UI-only.
	"POST /api/v1/webhooks/git/{}":                                true,
	"GET /api/v1/workspaces/{}/git/connections":                   true,
	"POST /api/v1/workspaces/{}/git/connections":                  true,
	"PATCH /api/v1/workspaces/{}/git/connections/{}":              true,
	"DELETE /api/v1/workspaces/{}/git/connections/{}":             true,
	"POST /api/v1/workspaces/{}/git/connections/{}/rotate_secret": true,
	"GET /api/v1/projects/{}/git/settings":                        true,
	"PUT /api/v1/projects/{}/git/settings":                        true,

	// Outgoing webhooks send workspace data elsewhere; UI-only.
	"GET /api/v1/workspaces/{}/webhooks": true,
	"POST /api/v1/workspaces/{}/webhooks": true,
	"PATCH /api/v1/workspaces/{}/webhooks/{}": true,
	"DELETE /api/v1/workspaces/{}/webhooks/{}": true,
	"POST /api/v1/workspaces/{}/webhooks/{}/rotate_secret": true,
	"POST /api/v1/workspaces/{}/webhooks/{}/test": true,
	"GET /api/v1/workspaces/{}/webhooks/{}/deliveries": true,
	"POST /api/v1/workspaces/{}/webhooks/{}/deliveries/{}/redeliver": true,
}

var routeParam = regexp.MustCompile(`:[A-Za-z_]+|\{[a-z_]+\}`)

func routeKey(method, path string) string {
	return method + " " + routeParam.ReplaceAllString(path, "{}")
}

// newRouteTestServer registers every route against nil-backed handlers, for route-table tests.
func newRouteTestServer() *Server {
	s := &Server{
		echo:                 echo.New(),
		store:                store.New(nil),
		authHandler:          &handlers.AuthHandler{},
		adminHandler:         &handlers.AdminHandler{},
		uploadHandler:        &handlers.UploadHandler{},
		workspaceHandler:     &handlers.WorkspaceHandler{},
		projectHandler:       &handlers.ProjectHandler{},
		pageHandler:          &handlers.PageHandler{},
		taskHandler:          &handlers.TaskHandler{},
		viewHandler:          &handlers.ViewHandler{},
		commentHandler:       &handlers.CommentHandler{},
		attachmentHandler:    &handlers.AttachmentHandler{},
		cycleHandler:         &handlers.CycleHandler{},
		moduleHandler:        &handlers.ModuleHandler{},
		settingsHandler:      &handlers.SettingsHandler{},
		ogHandler:            &handlers.OGHandler{},
		importHandler:        &handlers.ImportHandler{},
		oauthHandler:         &handlers.OAuthHandler{},
		patHandler:           &handlers.PATHandler{},
		searchHandler:        &handlers.SearchHandler{},
		releasesHandler:      &handlers.ReleasesHandler{},
		assistantHandler:     &handlers.AssistantHandler{},
		notificationsHandler: &handlers.NotificationHandler{},
		webhookHandler:       &handlers.WebhookHandler{},
	}
	s.registerRoutes()
	return s
}

func TestAPIRoutesMatchAssistantCatalog(t *testing.T) {
	s := newRouteTestServer()

	catalog := map[string]bool{}
	for _, tool := range assistant.Catalog() {
		catalog[routeKey(tool.Method, "/api/v1"+tool.Path)] = true
	}

	methods := map[string]bool{http.MethodGet: true, http.MethodPost: true, http.MethodPut: true, http.MethodPatch: true, http.MethodDelete: true}
	routes := map[string]bool{}
	for _, r := range s.echo.Router().Routes() {
		if !methods[r.Method] || !strings.HasPrefix(r.Path, "/api/v1/") {
			continue
		}
		routes[routeKey(r.Method, r.Path)] = true
	}

	for key := range routes {
		path := strings.SplitN(key, " ", 2)[1]
		if strings.HasPrefix(path, "/api/v1/admin/") || strings.HasPrefix(path, "/api/v1/assistant/") {
			continue
		}
		if !catalog[key] && !nonCatalogRoutes[key] {
			t.Errorf("%s has no assistant catalog tool: add one in internal/assistant/tools.go or list it in nonCatalogRoutes", key)
		}
	}
	for key := range catalog {
		if !routes[key] {
			t.Errorf("catalog tool route %s is not registered", key)
		}
	}
	for key := range nonCatalogRoutes {
		if !routes[key] {
			t.Errorf("stale nonCatalogRoutes entry %s: route no longer exists", key)
		}
		if catalog[key] {
			t.Errorf("%s is now in the catalog: remove it from nonCatalogRoutes", key)
		}
	}
}
