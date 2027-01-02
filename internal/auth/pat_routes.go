package auth

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/labstack/echo/v5"
)

// PATNeed is one category and level that satisfies a route.
type PATNeed struct {
	Category PATCategory
	Level    PATLevel
}

func canRead(cat PATCategory) []PATNeed  { return []PATNeed{{cat, PATRead}} }
func canWrite(cat PATCategory) []PATNeed { return []PATNeed{{cat, PATWrite}} }

// anyProjectRead admits a token that can read anything in the project, so it can look the project up.
var anyProjectRead = []PATNeed{
	{PATProjects, PATRead}, {PATTasks, PATRead}, {PATPages, PATRead}, {PATCycles, PATRead},
	{PATModules, PATRead}, {PATViews, PATRead}, {PATProjectSettings, PATRead},
}

// patRoutes maps "METHOD /path" (params as {}) to the needs, any one of which admits a PAT; no needs admits every PAT.
// Routes missing here are refused to PATs; TestPATRouteMapCoversRoutes keeps it complete.
var patRoutes = map[string][]PATNeed{
	"GET /api/v1/me":                            {},
	"GET /api/v1/users/{}":                      canRead(PATProfile),
	"GET /api/v1/releases":                      canRead(PATProfile),
	"GET /api/v1/settings/dashboard_message":    canRead(PATProfile),
	"GET /api/v1/me/tasks":                      canRead(PATTasks),
	"GET /api/v1/users/{}/activity":             canRead(PATTasks),
	"GET /api/v1/users/{}/activity/graph":       canRead(PATTasks),
	"GET /api/v1/graph":                         canRead(PATTasks),
	"GET /api/v1/graph/filters":                 canRead(PATTasks),
	"GET /api/v1/search":                        {{PATTasks, PATRead}, {PATPages, PATRead}, {PATCycles, PATRead}, {PATProjects, PATRead}},
	"GET /api/v1/search/advanced":               {{PATTasks, PATRead}, {PATPages, PATRead}},
	"GET /api/v1/cycles/active":                 canRead(PATCycles),
	"GET /api/v1/modules/active":                canRead(PATModules),
	"POST /api/v1/uploads":                      canWrite(PATUploads),
	"GET /api/v1/uploads/{}":                    canRead(PATUploads),
	"GET /api/v1/me/notifications":              canRead(PATNotifications),
	"GET /api/v1/me/notifications/unread_count": canRead(PATNotifications),
	"POST /api/v1/me/notifications/{}/read":     canWrite(PATNotifications),
	"POST /api/v1/me/notifications/read_all":    canWrite(PATNotifications),
	"GET /api/v1/me/notification_settings":      canRead(PATNotifications),
	"PUT /api/v1/me/notification_settings":      canWrite(PATNotifications),

	"GET /api/v1/workspaces":                        canRead(PATWorkspaces),
	"POST /api/v1/workspaces":                       canWrite(PATWorkspaces),
	"GET /api/v1/workspaces/{}":                     canRead(PATWorkspaces),
	"PATCH /api/v1/workspaces/{}":                   canWrite(PATWorkspaces),
	"DELETE /api/v1/workspaces/{}":                  canWrite(PATWorkspaces),
	"GET /api/v1/workspaces/{}/members":             canRead(PATWorkspaces),
	"GET /api/v1/workspaces/{}/members/search":      canRead(PATWorkspaces),
	"POST /api/v1/workspaces/{}/members":            canWrite(PATWorkspaces),
	"DELETE /api/v1/workspaces/{}/members/{}":       canWrite(PATWorkspaces),
	"PATCH /api/v1/workspaces/{}/members/{}":        canWrite(PATWorkspaces),
	"GET /api/v1/workspaces/{}/members/{}/projects": canRead(PATWorkspaces),
	"GET /api/v1/workspaces/{}/shared_fields":       canRead(PATWorkspaces),
	"POST /api/v1/workspaces/{}/shared_fields":      canWrite(PATWorkspaces),
	"PUT /api/v1/workspaces/{}/shared_fields/{}":    canWrite(PATWorkspaces),
	"DELETE /api/v1/workspaces/{}/shared_fields/{}": canWrite(PATWorkspaces),

	"GET /api/v1/projects":          canRead(PATProjects),
	"POST /api/v1/projects":         canWrite(PATProjects),
	"GET /api/v1/projects/{}":       anyProjectRead,
	"GET /api/v1/projects/{}/stats": canRead(PATProjects),

	"PATCH /api/v1/projects/{}":                  canWrite(PATProjectSettings),
	"PATCH /api/v1/projects/{}/disabled":         canWrite(PATProjectSettings),
	"DELETE /api/v1/projects/{}":                 canWrite(PATProjectSettings),
	"GET /api/v1/projects/{}/members":            canRead(PATProjectSettings),
	"GET /api/v1/projects/{}/members/search":     canRead(PATProjectSettings),
	"POST /api/v1/projects/{}/members":           canWrite(PATProjectSettings),
	"PATCH /api/v1/projects/{}/members/{}":       canWrite(PATProjectSettings),
	"DELETE /api/v1/projects/{}/members/{}":      canWrite(PATProjectSettings),
	"GET /api/v1/projects/{}/states":             canRead(PATProjectSettings),
	"POST /api/v1/projects/{}/states":            canWrite(PATProjectSettings),
	"PATCH /api/v1/projects/{}/states/{}":        canWrite(PATProjectSettings),
	"POST /api/v1/projects/{}/states/{}/default": canWrite(PATProjectSettings),
	"DELETE /api/v1/projects/{}/states/{}":       canWrite(PATProjectSettings),
	"GET /api/v1/projects/{}/labels":             canRead(PATProjectSettings),
	"POST /api/v1/projects/{}/labels":            canWrite(PATProjectSettings),
	"PATCH /api/v1/projects/{}/labels/{}":        canWrite(PATProjectSettings),
	"DELETE /api/v1/projects/{}/labels/{}":       canWrite(PATProjectSettings),
	"GET /api/v1/projects/{}/templates":          canRead(PATProjectSettings),
	"POST /api/v1/projects/{}/templates":         canWrite(PATProjectSettings),
	"PATCH /api/v1/projects/{}/templates/{}":     canWrite(PATProjectSettings),
	"DELETE /api/v1/projects/{}/templates/{}":    canWrite(PATProjectSettings),
	"GET /api/v1/projects/{}/workflow":           canRead(PATProjectSettings),
	"PUT /api/v1/projects/{}/workflow":           canWrite(PATProjectSettings),
	"PUT /api/v1/projects/{}/workflow/enabled":   canWrite(PATProjectSettings),
	"GET /api/v1/projects/{}/git/settings":       canRead(PATProjectSettings),
	"PUT /api/v1/projects/{}/git/settings":       canWrite(PATProjectSettings),

	"GET /api/v1/projects/{}/pages":       canRead(PATPages),
	"POST /api/v1/projects/{}/pages":      canWrite(PATPages),
	"GET /api/v1/projects/{}/pages/{}":    canRead(PATPages),
	"PATCH /api/v1/projects/{}/pages/{}":  canWrite(PATPages),
	"DELETE /api/v1/projects/{}/pages/{}": canWrite(PATPages),

	"GET /api/v1/projects/{}/pages/{}/canvas":          canRead(PATPages),
	"POST /api/v1/projects/{}/pages/{}/canvas/ops":     canWrite(PATPages),
	"POST /api/v1/projects/{}/pages/{}/canvas/mermaid": canWrite(PATPages),

	"GET /api/v1/projects/{}/pages/{}/comments":                   canRead(PATPages),
	"POST /api/v1/projects/{}/pages/{}/comments":                  canWrite(PATPages),
	"PATCH /api/v1/projects/{}/pages/{}/comments/{}":              canWrite(PATPages),
	"DELETE /api/v1/projects/{}/pages/{}/comments/{}":             canWrite(PATPages),
	"POST /api/v1/projects/{}/pages/{}/comments/{}/messages":      canWrite(PATPages),
	"PATCH /api/v1/projects/{}/pages/{}/comments/{}/messages/{}":  canWrite(PATPages),
	"DELETE /api/v1/projects/{}/pages/{}/comments/{}/messages/{}": canWrite(PATPages),

	"GET /api/v1/projects/{}/views":           canRead(PATViews),
	"POST /api/v1/projects/{}/views":          canWrite(PATViews),
	"PATCH /api/v1/projects/{}/views/reorder": canWrite(PATViews),
	"GET /api/v1/projects/{}/views/{}":        canRead(PATViews),
	"PATCH /api/v1/projects/{}/views/{}":      canWrite(PATViews),
	"DELETE /api/v1/projects/{}/views/{}":     canWrite(PATViews),

	"GET /api/v1/projects/{}/cycles":                  canRead(PATCycles),
	"GET /api/v1/projects/{}/cycles/all":              canRead(PATCycles),
	"POST /api/v1/projects/{}/cycles":                 canWrite(PATCycles),
	"GET /api/v1/projects/{}/cycles/unassigned-tasks": canRead(PATCycles),
	"GET /api/v1/projects/{}/cycles/{}":               canRead(PATCycles),
	"PATCH /api/v1/projects/{}/cycles/{}":             canWrite(PATCycles),
	"DELETE /api/v1/projects/{}/cycles/{}":            canWrite(PATCycles),
	"GET /api/v1/projects/{}/cycles/{}/tasks":         canRead(PATCycles),
	"POST /api/v1/projects/{}/cycles/{}/tasks":        canWrite(PATCycles),
	"DELETE /api/v1/projects/{}/cycles/{}/tasks/{}":   canWrite(PATCycles),
	"GET /api/v1/projects/{}/cycles/{}/metrics":       canRead(PATCycles),

	"GET /api/v1/projects/{}/modules":                  canRead(PATModules),
	"POST /api/v1/projects/{}/modules":                 canWrite(PATModules),
	"GET /api/v1/projects/{}/modules/tasks-picker":     canRead(PATModules),
	"GET /api/v1/projects/{}/modules/{}":               canRead(PATModules),
	"PATCH /api/v1/projects/{}/modules/{}":             canWrite(PATModules),
	"DELETE /api/v1/projects/{}/modules/{}":            canWrite(PATModules),
	"POST /api/v1/projects/{}/modules/{}/duplicate":    canWrite(PATModules),
	"GET /api/v1/projects/{}/modules/{}/tasks":         canRead(PATModules),
	"POST /api/v1/projects/{}/modules/{}/tasks":        canWrite(PATModules),
	"DELETE /api/v1/projects/{}/modules/{}/tasks/{}":   canWrite(PATModules),
	"GET /api/v1/projects/{}/modules/{}/members":       canRead(PATModules),
	"POST /api/v1/projects/{}/modules/{}/members":      canWrite(PATModules),
	"DELETE /api/v1/projects/{}/modules/{}/members/{}": canWrite(PATModules),
	"GET /api/v1/projects/{}/modules/{}/metrics":       canRead(PATModules),

	"GET /api/v1/projects/{}/tasks":                                  canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks":                                 canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/move":                            canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/delete":                          canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}":                               canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/move":                         canWrite(PATTasks),
	"PATCH /api/v1/projects/{}/tasks/{}":                             canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}":                            canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/subtasks":                      canRead(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/subtasks/candidates":           canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/subtasks":                     canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/subtasks/{}":                canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/blockers":                      canRead(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/blockers/candidates":           canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/blockers":                     canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/blockers/{}":                canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/assignees":                    canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/assignees/{}":               canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/follow":                       canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/follow":                     canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/labels":                       canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/labels/{}":                  canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/attachments":                   canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/attachments":                  canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/attachments/{}":             canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/comments/{}/attachments":       canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/comments/{}/attachments":      canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/comments/{}/attachments/{}": canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/comments":                      canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/comments":                     canWrite(PATTasks),
	"PATCH /api/v1/projects/{}/tasks/{}/comments/{}":                 canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/comments/{}":                canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/reactions":                     canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/reactions":                    canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/reactions":                  canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/comments/{}/reactions":        canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/comments/{}/reactions":      canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/activity":                      canRead(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/activity/verify":               canRead(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/pull_requests":                 canRead(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/pull_requests/{}":           canWrite(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/pull_requests/{}/restore":     canWrite(PATTasks),
	"GET /api/v1/projects/{}/tasks/{}/links":                         canRead(PATTasks),
	"POST /api/v1/projects/{}/tasks/{}/links":                        canWrite(PATTasks),
	"DELETE /api/v1/projects/{}/tasks/{}/links/{}":                   canWrite(PATTasks),
}

var patRouteParam = regexp.MustCompile(`:[A-Za-z_]+|\{[a-z_]+\}`)

// PATRouteKey normalizes a method and route path ("/projects/:projectKey" or "/projects/{project_key}").
func PATRouteKey(method, path string) string {
	if method == http.MethodHead {
		method = http.MethodGet
	}
	return method + " " + patRouteParam.ReplaceAllString(path, "{}")
}

// PATRouteNeeds returns what a route requires of a PAT; ok is false when PATs may not use it.
func PATRouteNeeds(method, path string) ([]PATNeed, bool) {
	needs, ok := patRoutes[PATRouteKey(method, path)]
	return needs, ok
}

// PATRouteKeys lists every mapped route, for drift tests.
func PATRouteKeys() []string {
	keys := make([]string, 0, len(patRoutes))
	for k := range patRoutes {
		keys = append(keys, k)
	}
	return keys
}

// AllowsRoute reports whether the grant satisfies a route's needs.
func (g *PATGrant) AllowsRoute(method, path string) bool {
	needs, ok := PATRouteNeeds(method, path)
	if !ok {
		return false
	}
	if len(needs) == 0 {
		return true
	}
	for _, n := range needs {
		if g.Allows(n.Category, n.Level) {
			return true
		}
	}
	return false
}

// AllowsRouteInProject is AllowsRoute judged on the grant's permissions within the project.
func (g *PATGrant) AllowsRouteInProject(method, path string, projectID uuid.UUID) bool {
	needs, ok := PATRouteNeeds(method, path)
	if !ok || !g.AllowsProject(projectID) {
		return false
	}
	if len(needs) == 0 {
		return true
	}
	for _, n := range needs {
		if g.AllowsInProject(n.Category, n.Level, projectID) {
			return true
		}
	}
	return false
}

// EnforcePATPermissions refuses a PAT-authenticated request whose token lacks the route's permission.
// It must run after routing so c.Path() is the registered route.
func EnforcePATPermissions() echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			grant, ok := PATGrantFromContext(c.Request().Context())
			if !ok {
				return next(c)
			}
			method, path := c.Request().Method, c.Path()
			needs, mapped := PATRouteNeeds(method, path)
			if !mapped {
				return echo.NewHTTPError(http.StatusForbidden, "personal access tokens cannot access this endpoint")
			}
			if grant.AllowsRoute(method, path) {
				return next(c)
			}
			wanted := make([]string, len(needs))
			for i, n := range needs {
				wanted[i] = string(n.Category) + ":" + n.Level.String()
			}
			return echo.NewHTTPError(http.StatusForbidden, fmt.Sprintf("token lacks permission %s", strings.Join(wanted, " or ")))
		}
	}
}
