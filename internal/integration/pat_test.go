//go:build integration

package integration

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

type patGrant struct {
	Permissions        map[string]string               `json:"permissions"`
	ProjectAccess      string                          `json:"project_access"`
	ProjectIDs         []uuid.UUID                     `json:"project_ids"`
	ProjectPermissions map[uuid.UUID]map[string]string `json:"project_permissions,omitempty"`
}

type patToken struct {
	ID            uuid.UUID         `json:"id"`
	Token         string            `json:"token"`
	Permissions   map[string]string `json:"permissions"`
	ProjectAccess string            `json:"project_access"`
	ExpiresAt     *time.Time        `json:"expires_at"`
	Projects      []struct {
		ID          uuid.UUID         `json:"id"`
		Permissions map[string]string `json:"permissions"`
	} `json:"projects"`
}

func inDays(n int) string { return time.Now().AddDate(0, 0, n).UTC().Format(time.RFC3339) }

func allProjects(perms map[string]string) patGrant {
	return patGrant{Permissions: perms, ProjectAccess: "all", ProjectIDs: []uuid.UUID{}}
}

func selected(perms map[string]string, ids ...uuid.UUID) patGrant {
	return patGrant{Permissions: perms, ProjectAccess: "selected", ProjectIDs: ids}
}

func tokenBody(g patGrant, expiresAt any) map[string]any {
	body := map[string]any{
		"name":           "pat " + uuid.NewString()[:8],
		"expires_at":     expiresAt,
		"permissions":    g.Permissions,
		"project_access": g.ProjectAccess,
		"project_ids":    g.ProjectIDs,
	}
	if g.ProjectPermissions != nil {
		body["project_permissions"] = g.ProjectPermissions
	}
	return body
}

// pat creates a token for c and returns a client that authenticates with it.
func (c *client) pat(t *testing.T, g patGrant) (*client, patToken) {
	t.Helper()
	var tok patToken
	c.must(t, http.MethodPost, "/me/tokens", tokenBody(g, inDays(7)), http.StatusCreated, &tok)
	return &client{User: c.User, token: tok.Token}, tok
}

func TestPATCategoryPermissions(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	tk := alice.createTask(t, p, map[string]any{})

	reader, tok := alice.pat(t, allProjects(map[string]string{"tasks": "read"}))
	reader.expect(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusOK)
	reader.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "nope"}, http.StatusForbidden)
	reader.expect(t, http.MethodGet, p.path("/pages"), nil, http.StatusForbidden)
	reader.expect(t, http.MethodGet, "/me", nil, http.StatusOK)
	reader.expect(t, http.MethodGet, "/users/"+alice.User.ID.String(), nil, http.StatusForbidden)
	reader.expect(t, http.MethodGet, "/me/tokens", nil, http.StatusForbidden)

	writer, _ := alice.pat(t, allProjects(map[string]string{"tasks": "write", "profile": "read"}))
	writer.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "yes"}, http.StatusCreated)
	writer.expect(t, http.MethodGet, "/users/"+alice.User.ID.String(), nil, http.StatusOK)
	writer.expect(t, http.MethodGet, p.path("/states"), nil, http.StatusForbidden)

	// Editing the grant applies to the next request.
	var updated patToken
	alice.must(t, http.MethodPatch, "/me/tokens/"+tok.ID.String(), allProjects(map[string]string{"pages": "read"}), http.StatusOK, &updated)
	if updated.Permissions["tasks"] != "none" || updated.Permissions["pages"] != "read" {
		t.Fatalf("updated permissions = %v", updated.Permissions)
	}
	reader.expect(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusForbidden)
	reader.expect(t, http.MethodGet, p.path("/pages"), nil, http.StatusOK)

	// A token never exceeds the user's role.
	guest := newUser(t)
	p.addMember(t, guest, "guest")
	guestPAT, _ := guest.pat(t, allProjects(map[string]string{"tasks": "write"}))
	guestPAT.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "no"}, http.StatusForbidden)
}

func TestPATSelectedProjects(t *testing.T) {
	t.Parallel()
	p1, p2 := newProject(t), newProject(t)
	alice, bob := newUser(t), newUser(t)
	for _, p := range []project{p1, p2} {
		p.addMember(t, alice, "member")
		p.addMember(t, bob, "member")
	}
	word := "zebrafinch" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	t1 := alice.createTask(t, p1, map[string]any{"title": word + " one", "assignees": []string{alice.User.ID.String()}})
	t2 := alice.createTask(t, p2, map[string]any{"title": word + " two", "assignees": []string{alice.User.ID.String()}})

	perms := map[string]string{"tasks": "write", "projects": "read", "notifications": "read", "uploads": "read"}
	limited, _ := alice.pat(t, selected(perms, p1.ID))

	limited.expect(t, http.MethodGet, p1.path("/tasks/%d", t1.TaskNumber), nil, http.StatusOK)
	limited.expect(t, http.MethodGet, p2.path("/tasks/%d", t2.TaskNumber), nil, http.StatusNotFound)
	limited.expect(t, http.MethodGet, p2.path(""), nil, http.StatusNotFound)
	limited.expect(t, http.MethodPost, p1.path("/tasks/%d/move", t1.TaskNumber), map[string]string{"target_project_key": p2.Key}, http.StatusNotFound)

	var projects struct {
		Projects []project `json:"projects"`
	}
	limited.must(t, http.MethodGet, "/projects?per_page=100", nil, http.StatusOK, &projects)
	if len(projects.Projects) != 1 || projects.Projects[0].ID != p1.ID {
		t.Errorf("project list = %+v, want only %s", projects.Projects, p1.Key)
	}

	if got := numbers(limited.search(t, word, "tasks").Tasks); len(got) != 1 || got[0] != t1.TaskNumber {
		t.Errorf("search = %v, want only task %d of %s", got, t1.TaskNumber, p1.Key)
	}
	if got := alice.search(t, word, "tasks").Tasks; len(got) != 2 {
		t.Errorf("session search found %d tasks, want 2", len(got))
	}
	limited.expect(t, http.MethodGet, "/search/advanced?type=pages&q="+word, nil, http.StatusForbidden)

	var mine struct {
		Tasks []struct {
			ProjectKey string `json:"project_key"`
		} `json:"tasks"`
	}
	limited.must(t, http.MethodGet, "/me/tasks", nil, http.StatusOK, &mine)
	for _, tk := range mine.Tasks {
		if tk.ProjectKey != p1.Key {
			t.Errorf("/me/tasks returned a task from %s", tk.ProjectKey)
		}
	}

	bob.comment(t, p1, t1.TaskNumber, "ping one")
	bob.comment(t, p2, t2.TaskNumber, "ping two")
	eventually(t, notifyTimeout, "both comment notifications", func() bool {
		return len(alice.notificationsFor(t, t1.ID)) > 0 && len(alice.notificationsFor(t, t2.ID)) > 0
	})
	for _, n := range limited.notifications(t) {
		if n.TaskID == t2.ID {
			t.Errorf("limited token sees a notification from %s", p2.Key)
		}
	}

	own := alice.upload(t, "own.txt", []byte("mine"))
	foreign := bob.upload(t, "bob.txt", []byte("bob's"))
	limited.expect(t, http.MethodGet, "/uploads/"+own.String(), nil, http.StatusOK)
	limited.expect(t, http.MethodGet, "/uploads/"+foreign.String(), nil, http.StatusNotFound)
	alice.expect(t, http.MethodGet, "/uploads/"+foreign.String(), nil, http.StatusOK)
}

func TestPATPerProjectPermissions(t *testing.T) {
	t.Parallel()
	devops, kite := newProject(t), newProject(t)
	alice := newUser(t)
	devops.addMember(t, alice, "member")
	kite.addMember(t, alice, "member")
	word := "kestrel" + strings.ReplaceAll(uuid.NewString()[:8], "-", "")
	inDevops := alice.createTask(t, devops, map[string]any{"title": word + " devops"})
	inKite := alice.createTask(t, kite, map[string]any{"title": word + " kite"})

	g := patGrant{
		Permissions:   map[string]string{"projects": "read"},
		ProjectAccess: "selected",
		ProjectPermissions: map[uuid.UUID]map[string]string{
			devops.ID: {"tasks": "write", "pages": "write"},
			kite.ID:   {"cycles": "read"},
		},
	}
	limited, tok := alice.pat(t, g)
	got := map[uuid.UUID]map[string]string{}
	for _, p := range tok.Projects {
		got[p.ID] = p.Permissions
	}
	if got[devops.ID]["tasks"] != "write" || got[devops.ID]["cycles"] != "none" || got[kite.ID]["cycles"] != "read" || got[kite.ID]["tasks"] != "none" {
		t.Errorf("token project permissions = %v", got)
	}
	if tok.Permissions["tasks"] != "none" || tok.Permissions["projects"] != "read" {
		t.Errorf("token-wide permissions = %v", tok.Permissions)
	}

	limited.expect(t, http.MethodPost, devops.path("/tasks"), map[string]any{"title": "yes"}, http.StatusCreated)
	limited.expect(t, http.MethodGet, devops.path("/cycles"), nil, http.StatusForbidden)
	limited.expect(t, http.MethodGet, kite.path("/cycles"), nil, http.StatusOK)
	limited.expect(t, http.MethodGet, kite.path(""), nil, http.StatusOK)
	limited.expect(t, http.MethodGet, kite.path("/tasks/%d", inKite.TaskNumber), nil, http.StatusForbidden)
	limited.expect(t, http.MethodPost, kite.path("/tasks"), map[string]any{"title": "nope"}, http.StatusForbidden)
	limited.expect(t, http.MethodPost, devops.path("/tasks/%d/move", inDevops.TaskNumber), map[string]string{"target_project_key": kite.Key}, http.StatusForbidden)

	if hits := numbers(limited.search(t, word, "tasks").Tasks); len(hits) != 1 || hits[0] != inDevops.TaskNumber {
		t.Errorf("search = %v, want only the devops task", hits)
	}

	var updated patToken
	alice.must(t, http.MethodPatch, "/me/tokens/"+tok.ID.String(), map[string]any{
		"permissions":    g.Permissions,
		"project_access": "selected",
		"project_permissions": map[uuid.UUID]map[string]string{
			devops.ID: {"tasks": "write"},
			kite.ID:   {"tasks": "write"},
		},
	}, http.StatusOK, &updated)
	limited.expect(t, http.MethodGet, kite.path("/cycles"), nil, http.StatusForbidden)
	limited.expect(t, http.MethodPost, devops.path("/tasks/%d/move", inDevops.TaskNumber), map[string]string{"target_project_key": kite.Key}, http.StatusOK)
}

func TestPATGrantValidation(t *testing.T) {
	t.Parallel()
	p, other := newProject(t), newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	tasks := map[string]string{"tasks": "read"}

	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(selected(tasks, other.ID), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(selected(tasks), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(allProjects(map[string]string{"tasks": "none"}), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(allProjects(map[string]string{"admin": "write"}), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(allProjects(map[string]string{"tasks": "admin"}), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(patGrant{Permissions: tasks, ProjectAccess: "all", ProjectIDs: []uuid.UUID{p.ID}}, inDays(7)), http.StatusBadRequest)

	perProject := func(perms map[string]string, id uuid.UUID) patGrant {
		return patGrant{Permissions: map[string]string{}, ProjectAccess: "selected", ProjectPermissions: map[uuid.UUID]map[string]string{id: perms}}
	}
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(perProject(map[string]string{"tasks": "none"}, p.ID), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(perProject(map[string]string{"profile": "read"}, p.ID), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(perProject(map[string]string{"tasks": "read", "pages": "none", "views": "none"}, p.ID), inDays(7)), http.StatusCreated)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(perProject(tasks, other.ID), inDays(7)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(patGrant{Permissions: tasks, ProjectAccess: "all", ProjectPermissions: map[uuid.UUID]map[string]string{p.ID: tasks}}, inDays(7)), http.StatusBadRequest)

	missingExpiry := tokenBody(allProjects(tasks), nil)
	delete(missingExpiry, "expires_at")
	alice.expect(t, http.MethodPost, "/me/tokens", missingExpiry, http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(allProjects(tasks), inDays(-1)), http.StatusBadRequest)

	var tok patToken
	alice.must(t, http.MethodPost, "/me/tokens", tokenBody(selected(tasks, p.ID), inDays(7)), http.StatusCreated, &tok)
	if tok.ProjectAccess != "selected" || len(tok.Projects) != 1 || tok.Projects[0].ID != p.ID {
		t.Errorf("created token = %+v", tok)
	}
}

func TestPATMCPHonoursGrant(t *testing.T) {
	t.Parallel()
	p1, p2 := newProject(t), newProject(t)
	alice := newUser(t)
	p1.addMember(t, alice, "member")
	p2.addMember(t, alice, "member")
	_, tok := alice.pat(t, selected(map[string]string{"tasks": "read"}, p1.ID))

	call := func(projectKey string) string {
		t.Helper()
		body := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_tasks","arguments":{"project_key":"` + projectKey + `"}}}`
		req, _ := http.NewRequest(http.MethodPost, env.baseURL+"/mcp", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+tok.Token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out, _ := io.ReadAll(res.Body)
		return string(out)
	}
	if out := call(p1.Key); strings.Contains(out, "HTTP 404") || strings.Contains(out, "HTTP 403") {
		t.Errorf("list_tasks on an allowed project failed: %s", out)
	}
	if out := call(p2.Key); !strings.Contains(out, "HTTP 404") {
		t.Errorf("list_tasks on a project outside the grant should 404, got: %s", out)
	}
}

// TestPATMaxLifetime changes a global setting, so it does not run in parallel.
func TestPATMaxLifetime(t *testing.T) {
	alice := newUser(t)
	tasks := allProjects(map[string]string{"tasks": "read"})
	var forever patToken
	alice.must(t, http.MethodPost, "/me/tokens", tokenBody(tasks, nil), http.StatusCreated, &forever)
	if forever.ExpiresAt != nil {
		t.Fatalf("no-expiry token got expires_at %v", forever.ExpiresAt)
	}

	t.Cleanup(func() {
		env.admin.must(t, http.MethodPut, "/admin/settings/pat", map[string]any{"max_lifetime_days": nil}, http.StatusOK, nil)
	})
	env.admin.must(t, http.MethodPut, "/admin/settings/pat", map[string]any{"max_lifetime_days": 30}, http.StatusOK, nil)

	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(tasks, nil), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(tasks, inDays(60)), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, "/me/tokens", tokenBody(tasks, inDays(10)), http.StatusCreated)

	var list struct {
		Tokens          []patToken `json:"tokens"`
		MaxLifetimeDays *int       `json:"max_lifetime_days"`
	}
	alice.must(t, http.MethodGet, "/me/tokens", nil, http.StatusOK, &list)
	if list.MaxLifetimeDays == nil || *list.MaxLifetimeDays != 30 {
		t.Errorf("max_lifetime_days = %v, want 30", list.MaxLifetimeDays)
	}
	for _, tk := range list.Tokens {
		if tk.ID != forever.ID {
			continue
		}
		if tk.ExpiresAt == nil || tk.ExpiresAt.After(time.Now().AddDate(0, 0, 31)) {
			t.Errorf("existing no-expiry token was not shortened: %v", tk.ExpiresAt)
		}
	}
	env.admin.expect(t, http.MethodPut, "/admin/settings/pat", map[string]any{"max_lifetime_days": 0}, http.StatusBadRequest)
}
