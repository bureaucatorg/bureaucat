//go:build integration

package integration

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type workspace struct {
	ID  uuid.UUID `json:"id"`
	Key string    `json:"workspace_key"`
}

func newWorkspace(t *testing.T) workspace {
	t.Helper()
	var ws workspace
	env.admin.must(t, http.MethodPost, "/workspaces", map[string]string{
		"workspace_key": fmt.Sprintf("W%d", next()),
		"name":          "Workspace " + t.Name(),
	}, http.StatusCreated, &ws)
	return ws
}

func listedProjectKeys(t *testing.T, c *client) map[string]string {
	t.Helper()
	var res struct {
		Projects []struct {
			Key  string `json:"project_key"`
			Role string `json:"role"`
		} `json:"projects"`
	}
	c.must(t, http.MethodGet, "/projects?per_page=100", nil, http.StatusOK, &res)
	out := map[string]string{}
	for _, p := range res.Projects {
		out[p.Key] = p.Role
	}
	return out
}

func TestWorkspaceIsAccessBoundary(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	outsider := newUser(t)

	env.admin.expect(t, http.MethodPost, p.path("/members"), map[string]string{
		"user_id": outsider.User.ID.String(), "role": "member",
	}, http.StatusBadRequest)

	p.addMember(t, alice, "member")
	alice.expect(t, http.MethodGet, p.path(""), nil, http.StatusOK)
	if _, ok := listedProjectKeys(t, alice)[p.Key]; !ok {
		t.Fatalf("project %s missing from alice's list", p.Key)
	}

	var impact []struct {
		ProjectKey string `json:"project_key"`
	}
	env.admin.must(t, http.MethodGet, "/workspaces/"+p.WorkspaceKey+"/members/"+alice.User.ID.String()+"/projects", nil, http.StatusOK, &impact)
	if len(impact) != 1 || impact[0].ProjectKey != p.Key {
		t.Fatalf("removal impact = %+v, want [%s]", impact, p.Key)
	}

	env.admin.expect(t, http.MethodDelete, "/workspaces/"+p.WorkspaceKey+"/members/"+alice.User.ID.String(), nil, http.StatusOK)
	alice.expect(t, http.MethodGet, p.path(""), nil, http.StatusForbidden)
	if _, ok := listedProjectKeys(t, alice)[p.Key]; ok {
		t.Fatalf("project %s still listed after leaving the workspace", p.Key)
	}

	joinWorkspace(t, p.WorkspaceKey, alice, "member")
	alice.expect(t, http.MethodGet, p.path(""), nil, http.StatusOK)
	if role := listedProjectKeys(t, alice)[p.Key]; role != "guest" {
		t.Fatalf("workspace member role on open project %s = %q, want guest", p.Key, role)
	}
	alice.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "nope"}, http.StatusForbidden)
	tk := env.admin.createTask(t, p, map[string]any{"title": "visible to guests"})
	alice.expect(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusOK)

	env.admin.expect(t, http.MethodPatch, p.path(""), map[string]bool{"is_private": true}, http.StatusOK)
	alice.expect(t, http.MethodGet, p.path(""), nil, http.StatusForbidden)
	if _, ok := listedProjectKeys(t, alice)[p.Key]; ok {
		t.Fatalf("private project %s listed for a non-member", p.Key)
	}
	p.addMember(t, alice, "member")
	alice.expect(t, http.MethodGet, p.path(""), nil, http.StatusOK)
}

func TestWorkspaceAdmin(t *testing.T) {
	t.Parallel()
	ws := newWorkspace(t)
	p := newProjectIn(t, ws.Key, ws.ID)
	wsAdmin := newUser(t)
	member := newUser(t)
	joinWorkspace(t, ws.Key, wsAdmin, "admin")
	joinWorkspace(t, ws.Key, member, "member")

	if role := listedProjectKeys(t, wsAdmin)[p.Key]; role != "admin" {
		t.Fatalf("workspace admin role on %s = %q, want admin", p.Key, role)
	}
	wsAdmin.expect(t, http.MethodPatch, p.path(""), map[string]string{"name": "Renamed"}, http.StatusOK)
	member.expect(t, http.MethodGet, p.path(""), nil, http.StatusOK)
	member.expect(t, http.MethodPatch, p.path(""), map[string]string{"name": "Nope"}, http.StatusForbidden)

	member.expect(t, http.MethodPost, "/projects", map[string]string{
		"project_key": fmt.Sprintf("P%d", next()), "name": "Nope", "workspace_id": ws.ID.String(),
	}, http.StatusForbidden)
	wsAdmin.expect(t, http.MethodPost, "/projects", map[string]string{
		"project_key": fmt.Sprintf("P%d", next()), "name": "Mine", "workspace_id": ws.ID.String(),
	}, http.StatusCreated)

	wsAdmin.expect(t, http.MethodPatch, "/workspaces/"+ws.Key, map[string]string{"name": "Renamed WS"}, http.StatusOK)
	member.expect(t, http.MethodPatch, "/workspaces/"+ws.Key, map[string]string{"name": "Nope"}, http.StatusForbidden)
	wsAdmin.expect(t, http.MethodPatch, "/workspaces/"+ws.Key+"/members/"+member.User.ID.String(), map[string]string{"role": "admin"}, http.StatusOK)
	member.expect(t, http.MethodPatch, p.path(""), map[string]string{"name": "Renamed again"}, http.StatusOK)

	var page []struct {
		UserID uuid.UUID `json:"user_id"`
	}
	member.must(t, http.MethodGet, "/workspaces/"+ws.Key+"/members?page=1&per_page=1", nil, http.StatusOK, &page)
	if len(page) != 1 {
		t.Fatalf("members page size = %d, want 1", len(page))
	}
	member.must(t, http.MethodGet, "/workspaces/"+ws.Key+"/members?search="+wsAdmin.User.Email, nil, http.StatusOK, &page)
	if len(page) != 1 || page[0].UserID != wsAdmin.User.ID {
		t.Fatalf("member search = %+v, want only %s", page, wsAdmin.User.Username)
	}
	var found struct {
		Users []struct {
			ID uuid.UUID `json:"id"`
		} `json:"users"`
	}
	wsAdmin.must(t, http.MethodGet, "/workspaces/"+ws.Key+"/members/search?q="+member.User.Email, nil, http.StatusOK, &found)
	for _, u := range found.Users {
		if u.ID == member.User.ID {
			t.Fatal("member search offered an existing workspace member")
		}
	}

	wsAdmin.expect(t, http.MethodDelete, "/workspaces/"+ws.Key, nil, http.StatusForbidden)
	wsAdmin.expect(t, http.MethodPost, "/workspaces", map[string]string{"workspace_key": fmt.Sprintf("W%d", next()), "name": "Nope"}, http.StatusForbidden)
}

func TestWorkspaceDeleteAndKeyReuse(t *testing.T) {
	t.Parallel()
	ws := newWorkspace(t)
	p := newProjectIn(t, ws.Key, ws.ID)

	env.admin.expect(t, http.MethodDelete, "/workspaces/"+ws.Key, nil, http.StatusConflict)
	env.admin.expect(t, http.MethodDelete, p.path(""), nil, http.StatusOK)
	env.admin.expect(t, http.MethodDelete, "/workspaces/"+ws.Key, nil, http.StatusOK)

	env.admin.expect(t, http.MethodPost, "/workspaces", map[string]string{
		"workspace_key": ws.Key, "name": "Reused",
	}, http.StatusCreated)
}

func TestMoveProjectToWorkspace(t *testing.T) {
	t.Parallel()
	alice := newUser(t)
	bob := newUser(t)
	dest := newWorkspace(t)

	p := newProject(t)
	p.addMember(t, alice, "member")
	moveTo := func(missing string, want int) {
		t.Helper()
		env.admin.expect(t, http.MethodPatch, p.path("/workspace"), map[string]string{
			"workspace_key": dest.Key, "missing_members": missing,
		}, want)
	}

	moveTo("", http.StatusBadRequest)
	moveTo("add", http.StatusOK)
	alice.expect(t, http.MethodGet, p.path(""), nil, http.StatusOK)

	q := newProject(t)
	q.addMember(t, bob, "member")
	env.admin.expect(t, http.MethodPatch, q.path("/workspace"), map[string]string{
		"workspace_key": dest.Key, "missing_members": "drop",
	}, http.StatusOK)
	bob.expect(t, http.MethodGet, q.path(""), nil, http.StatusForbidden)
	var members []struct {
		UserID uuid.UUID `json:"user_id"`
	}
	env.admin.must(t, http.MethodGet, "/workspaces/"+dest.Key+"/members", nil, http.StatusOK, &members)
	for _, m := range members {
		if m.UserID == bob.User.ID {
			t.Fatal("drop added bob to the destination workspace")
		}
	}
}
