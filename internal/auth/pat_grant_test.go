package auth

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestParsePATPermissions(t *testing.T) {
	perms, err := ParsePATPermissions(map[string]string{"tasks": "write", "pages": "read", "views": "none"})
	if err != nil {
		t.Fatal(err)
	}
	if perms[PATTasks] != PATWrite || perms[PATPages] != PATRead || perms[PATViews] != PATNone || perms[PATCycles] != PATNone {
		t.Errorf("parsed = %v", perms)
	}
	for _, bad := range []map[string]string{{"admin": "read"}, {"tasks": "admin"}, {"tasks": ""}} {
		if _, err := ParsePATPermissions(bad); err == nil {
			t.Errorf("%v should be rejected", bad)
		}
	}
	round := UnmarshalPATPermissions([]byte(`{"tasks":"write","pages":"read","bogus":"write","cycles":"sudo"}`))
	if len(round) != 2 || round[PATTasks] != PATWrite || round[PATPages] != PATRead {
		t.Errorf("unmarshal kept unknown values: %v", round)
	}
}

func TestPATGrantRoutes(t *testing.T) {
	g := &PATGrant{Permissions: PATPermissions{PATTasks: PATRead, PATPages: PATWrite}, AllProjects: true}
	cases := []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/api/v1/projects/:projectKey/tasks/:taskNum", true},
		{http.MethodHead, "/api/v1/projects/:projectKey/tasks", true},
		{http.MethodPatch, "/api/v1/projects/:projectKey/tasks/:taskNum", false},
		{http.MethodPost, "/api/v1/projects/{project_key}/pages", true},
		{http.MethodGet, "/api/v1/projects/:projectKey/cycles", false},
		{http.MethodGet, "/api/v1/search", true},
		{http.MethodGet, "/api/v1/me", true},
		{http.MethodGet, "/api/v1/users/:id", false},
		{http.MethodGet, "/api/v1/me/tokens", false},
		{http.MethodGet, "/api/v1/admin/users", false},
	}
	for _, c := range cases {
		if got := g.AllowsRoute(c.method, c.path); got != c.want {
			t.Errorf("%s %s = %v, want %v", c.method, c.path, got, c.want)
		}
	}
}

func TestPATGrantProjects(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	all := &PATGrant{AllProjects: true}
	if all.AllowedProjectIDs() != nil || !all.AllowsProject(a) {
		t.Error("an all-projects grant must not limit projects")
	}
	some := &PATGrant{ProjectIDs: []uuid.UUID{a}}
	if !some.AllowsProject(a) || some.AllowsProject(b) {
		t.Error("a selected grant must allow only its projects")
	}
	none := &PATGrant{}
	if ids := none.AllowedProjectIDs(); ids == nil || len(ids) != 0 {
		t.Errorf("an empty selected grant must filter to nothing, got %v", ids)
	}
}
