//go:build integration

package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestTaskAndCommentLifecycle(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, guest, outsider := newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, guest, "guest")

	tk := alice.createTask(t, p, map[string]any{"title": "Request staging DB access"})
	if want := fmt.Sprintf("%s-%d", p.Key, tk.TaskNumber); tk.TaskID != want {
		t.Errorf("task_id = %q, want %q", tk.TaskID, want)
	}
	if tk.CreatedBy != alice.User.ID {
		t.Errorf("created_by = %s, want alice", tk.CreatedBy)
	}

	if got := guest.getTask(t, p, tk.TaskNumber); got.Title != tk.Title {
		t.Errorf("guest read title %q, want %q", got.Title, tk.Title)
	}
	guest.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "guest task"}, http.StatusForbidden)
	outsider.expect(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusForbidden)

	commentID := alice.comment(t, p, tk.TaskNumber, "<p>Needed for the migration dry run.</p>")
	var comments []struct {
		ID uuid.UUID `json:"id"`
	}
	guest.must(t, http.MethodGet, p.path("/tasks/%d/comments", tk.TaskNumber), nil, http.StatusOK, &comments)
	if len(comments) != 1 || comments[0].ID != commentID {
		t.Errorf("comments = %+v, want only %s", comments, commentID)
	}
	guest.expect(t, http.MethodPost, p.path("/tasks/%d/comments", tk.TaskNumber), map[string]string{"content": "hi"}, http.StatusForbidden)
}

func TestAttachmentRoundTripsThroughS3(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	tk := alice.createTask(t, p, map[string]any{})

	data := []byte("integration payload " + randomHex(8))
	uploadID := alice.upload(t, "note.txt", data)
	alice.must(t, http.MethodPost, p.path("/tasks/%d/attachments", tk.TaskNumber), map[string]string{"upload_id": uploadID.String()}, http.StatusCreated, nil)

	var attachments []struct {
		UploadID uuid.UUID `json:"upload_id"`
	}
	alice.must(t, http.MethodGet, p.path("/tasks/%d/attachments", tk.TaskNumber), nil, http.StatusOK, &attachments)
	if len(attachments) != 1 || attachments[0].UploadID != uploadID {
		t.Fatalf("attachments = %+v, want upload %s", attachments, uploadID)
	}

	status, body := alice.send(http.MethodGet, "/uploads/"+uploadID.String(), "", nil)
	if status != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("download: status %d, body %q, want %q", status, body, data)
	}
}

func TestLabelsStayWithinTheirProject(t *testing.T) {
	t.Parallel()
	p, other := newProject(t), newProject(t)
	alice, guest := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, guest, "guest")
	other.addMember(t, alice, "member")

	type label struct {
		ID uuid.UUID `json:"id"`
	}
	var own, foreign label
	alice.must(t, http.MethodPost, p.path("/labels"), map[string]string{"name": "bug"}, http.StatusCreated, &own)
	alice.must(t, http.MethodPost, other.path("/labels"), map[string]string{"name": "secret"}, http.StatusCreated, &foreign)
	guest.expect(t, http.MethodPost, p.path("/labels"), map[string]string{"name": "guest"}, http.StatusForbidden)

	tk := alice.createTask(t, p, map[string]any{"labels": []uuid.UUID{foreign.ID}})
	path := p.path("/tasks/%d/labels", tk.TaskNumber)
	alice.expect(t, http.MethodPost, path, map[string]any{"label_id": foreign.ID}, http.StatusNotFound)
	alice.expect(t, http.MethodPost, path, map[string]any{"label_id": own.ID}, http.StatusCreated)

	var got struct {
		Labels []label `json:"labels"`
	}
	alice.must(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusOK, &got)
	if len(got.Labels) != 1 || got.Labels[0].ID != own.ID {
		t.Errorf("labels = %+v, want only %s", got.Labels, own.ID)
	}
}

func TestTaskPickersSearchByTaskID(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")

	current := alice.createTask(t, p, map[string]any{"title": "Current task"})
	target := alice.createTask(t, p, map[string]any{"title": "Rotate certificates"})
	for range 20 {
		alice.createTask(t, p, map[string]any{"title": "Filler"})
	}

	for _, picker := range []string{"subtasks", "blockers"} {
		for _, search := range []string{target.TaskID, strings.ToLower(target.TaskID), fmt.Sprint(target.TaskNumber), "certificates"} {
			var got []struct {
				ID uuid.UUID `json:"id"`
			}
			path := p.path("/tasks/%d/%s/candidates?limit=1&search=%s", current.TaskNumber, picker, url.QueryEscape(search))
			alice.must(t, http.MethodGet, path, nil, http.StatusOK, &got)
			if len(got) != 1 || got[0].ID != target.ID {
				t.Errorf("%s search %q = %+v, want %s first", picker, search, got, target.TaskID)
			}
		}
		var got []struct{}
		alice.must(t, http.MethodGet, p.path("/tasks/%d/%s/candidates?search=%s-9999", current.TaskNumber, picker, p.Key), nil, http.StatusOK, &got)
		if len(got) != 0 {
			t.Errorf("%s search for an unknown task ID returned %d tasks", picker, len(got))
		}
	}
}

type blockerLinks struct {
	BlockedBy       []task `json:"blocked_by"`
	Blocking        []task `json:"blocking"`
	BlockedByHidden int    `json:"blocked_by_hidden"`
	BlockingHidden  int    `json:"blocking_hidden"`
}

func (c *client) blockers(t *testing.T, p project, num int) blockerLinks {
	t.Helper()
	var got blockerLinks
	c.must(t, http.MethodGet, p.path("/tasks/%d/blockers", num), nil, http.StatusOK, &got)
	return got
}

func blockedBy(ids ...uuid.UUID) map[string]any {
	return map[string]any{"task_ids": ids, "relation": "blocked_by"}
}

func TestBlockersAcrossProjects(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	open := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	secret := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	env.admin.must(t, http.MethodPatch, secret.path(""), map[string]bool{"is_private": true}, http.StatusOK, nil)
	foreign := newProject(t)

	alice, bob := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, bob, "member")
	secret.addMember(t, alice, "member")
	foreign.addMember(t, alice, "member")

	tk := alice.createTask(t, p, map[string]any{"title": "Ship"})
	openTask := env.admin.createTask(t, open, map[string]any{"title": "Open dependency"})
	secretTask := alice.createTask(t, secret, map[string]any{"title": "Secret dependency"})
	foreignTask := alice.createTask(t, foreign, map[string]any{"title": "Foreign dependency"})
	links := p.path("/tasks/%d/blockers", tk.TaskNumber)

	var candidates []task
	bob.must(t, http.MethodGet, links+"/candidates?search=dependency", nil, http.StatusOK, &candidates)
	if len(candidates) != 1 || candidates[0].ID != openTask.ID {
		t.Errorf("bob's candidates = %+v, want only %s", candidates, openTask.TaskID)
	}

	bob.expect(t, http.MethodPost, links, blockedBy(secretTask.ID), http.StatusNotFound)
	alice.expect(t, http.MethodPost, links, blockedBy(foreignTask.ID), http.StatusBadRequest)
	alice.expect(t, http.MethodPost, links, blockedBy(openTask.ID, secretTask.ID), http.StatusOK)
	alice.expect(t, http.MethodPost, secret.path("/tasks/%d/blockers", secretTask.TaskNumber), blockedBy(tk.ID), http.StatusBadRequest)

	if got := alice.blockers(t, p, tk.TaskNumber); len(got.BlockedBy) != 2 || got.BlockedByHidden != 0 {
		t.Errorf("alice sees %+v, want both blockers", got)
	}
	got := bob.blockers(t, p, tk.TaskNumber)
	if len(got.BlockedBy) != 1 || got.BlockedBy[0].TaskID != openTask.TaskID || got.BlockedByHidden != 1 {
		t.Errorf("bob sees %+v, want %s and one hidden", got, openTask.TaskID)
	}

	limited, _ := alice.pat(t, selected(map[string]string{"tasks": "write"}, p.ID))
	if got := limited.blockers(t, p, tk.TaskNumber); len(got.BlockedBy) != 0 || got.BlockedByHidden != 2 {
		t.Errorf("project-limited token sees %+v, want two hidden", got)
	}

	for _, path := range []string{p.path("/tasks/%d/activity", tk.TaskNumber), "/users/" + alice.User.ID.String() + "/activity"} {
		status, body := bob.call(http.MethodGet, path, nil)
		if status != http.StatusOK || !strings.Contains(string(body), "Open dependency") {
			t.Errorf("GET %s: status %d without the open blocker: %s", path, status, body)
		}
		if strings.Contains(string(body), "Secret dependency") || strings.Contains(string(body), secretTask.TaskID) {
			t.Errorf("GET %s leaks the secret blocker: %s", path, body)
		}
	}

	bob.expect(t, http.MethodDelete, links+"/"+secretTask.ID.String(), nil, http.StatusNotFound)
	bob.expect(t, http.MethodDelete, links+"/"+openTask.ID.String(), nil, http.StatusOK)
}

func TestGraphFocusedOnTask(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	secret := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	env.admin.must(t, http.MethodPatch, secret.path(""), map[string]bool{"is_private": true}, http.StatusOK, nil)
	alice, bob := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, bob, "member")
	secret.addMember(t, alice, "member")

	parent := alice.createTask(t, p, map[string]any{"title": "Parent"})
	child := alice.createTask(t, p, map[string]any{"title": "Child", "parent_task_number": parent.TaskNumber})
	blocker := alice.createTask(t, p, map[string]any{"title": "Blocker"})
	blocked := alice.createTask(t, p, map[string]any{"title": "Blocked"})
	secretTask := alice.createTask(t, secret, map[string]any{"title": "Secret"})
	alice.createTask(t, p, map[string]any{"title": "Unrelated"})
	alice.expect(t, http.MethodPost, p.path("/tasks/%d/blockers", parent.TaskNumber), blockedBy(blocker.ID, secretTask.ID), http.StatusOK)
	alice.expect(t, http.MethodPost, p.path("/tasks/%d/blockers", blocked.TaskNumber), blockedBy(parent.ID), http.StatusOK)

	check := func(name string, c *client, focus string, want ...uuid.UUID) {
		t.Helper()
		var got struct {
			Tasks []struct {
				ID uuid.UUID `json:"id"`
			} `json:"tasks"`
		}
		c.must(t, http.MethodGet, "/graph?focus="+focus, nil, http.StatusOK, &got)
		ids := map[uuid.UUID]bool{}
		for _, tk := range got.Tasks {
			ids[tk.ID] = true
		}
		for _, id := range want {
			if !ids[id] {
				t.Errorf("%s: %s missing from %+v", name, id, got.Tasks)
			}
		}
		if len(ids) != len(want) {
			t.Errorf("%s: got %d tasks, want %d", name, len(ids), len(want))
		}
	}
	check("alice", alice, strings.ToLower(parent.TaskID), parent.ID, child.ID, blocker.ID, blocked.ID, secretTask.ID)
	check("bob", bob, parent.TaskID, parent.ID, child.ID, blocker.ID, blocked.ID)
	check("child", bob, child.TaskID, child.ID, parent.ID)

	bob.expect(t, http.MethodGet, "/graph?focus="+secretTask.TaskID, nil, http.StatusNotFound)
	bob.expect(t, http.MethodGet, "/graph?focus=nope", nil, http.StatusBadRequest)
}

func TestBlockersSurviveMovesWithinWorkspace(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	sibling := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	foreign := newProject(t)

	parent := env.admin.createTask(t, p, map[string]any{"title": "Parent"})
	child := env.admin.createTask(t, p, map[string]any{"title": "Child", "parent_task_number": parent.TaskNumber})
	blocker := env.admin.createTask(t, p, map[string]any{"title": "Blocker"})
	env.admin.expect(t, http.MethodPost, p.path("/tasks/%d/blockers", parent.TaskNumber), blockedBy(child.ID, blocker.ID), http.StatusOK)

	move := func(from, to project, num int) int {
		t.Helper()
		var moved task
		env.admin.must(t, http.MethodPost, from.path("/tasks/%d/move", num), map[string]string{"target_project_key": to.Key}, http.StatusOK, &moved)
		return moved.TaskNumber
	}

	num := move(p, sibling, parent.TaskNumber)
	if got := env.admin.blockers(t, sibling, num); len(got.BlockedBy) != 2 {
		t.Errorf("after a move within the workspace: %+v, want both blockers", got)
	}
	num = move(sibling, foreign, num)
	if got := env.admin.blockers(t, foreign, num); len(got.BlockedBy) != 1 || got.BlockedBy[0].ID != child.ID {
		t.Errorf("after a move to another workspace: %+v, want only the subtask", got)
	}

	other := env.admin.createTask(t, sibling, map[string]any{"title": "Other"})
	env.admin.expect(t, http.MethodPost, p.path("/tasks/%d/blockers", blocker.TaskNumber), blockedBy(other.ID), http.StatusOK)
	env.admin.expect(t, http.MethodPatch, sibling.path("/workspace"), map[string]string{
		"workspace_key": foreign.WorkspaceKey, "missing_members": "add",
	}, http.StatusOK)
	if got := env.admin.blockers(t, p, blocker.TaskNumber); len(got.BlockedBy) != 0 {
		t.Errorf("after moving the project away: %+v, want no blockers", got)
	}
}

type subtaskView struct {
	task
	SubtaskCount     int        `json:"subtask_count"`
	ParentTaskID     *uuid.UUID `json:"parent_task_id"`
	ParentProjectKey string     `json:"parent_project_key"`
	ParentTaskTitle  string     `json:"parent_task_title"`
	ParentHidden     bool       `json:"parent_hidden"`
}

func (c *client) subtaskView(t *testing.T, p project, num int) subtaskView {
	t.Helper()
	var got subtaskView
	c.must(t, http.MethodGet, p.path("/tasks/%d", num), nil, http.StatusOK, &got)
	return got
}

func (c *client) subtasks(t *testing.T, p project, num int) []task {
	t.Helper()
	var got []task
	c.must(t, http.MethodGet, p.path("/tasks/%d/subtasks", num), nil, http.StatusOK, &got)
	return got
}

func (c *client) listed(t *testing.T, p project) map[uuid.UUID]subtaskView {
	t.Helper()
	var got struct {
		Tasks []subtaskView `json:"tasks"`
	}
	c.must(t, http.MethodGet, p.path("/tasks?per_page=100"), nil, http.StatusOK, &got)
	out := map[uuid.UUID]subtaskView{}
	for _, tk := range got.Tasks {
		out[tk.ID] = tk
	}
	return out
}

func taskIDs(ids ...uuid.UUID) map[string]any {
	return map[string]any{"task_ids": ids}
}

func TestSubtasksAcrossProjects(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	open := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	secret := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	env.admin.must(t, http.MethodPatch, secret.path(""), map[string]bool{"is_private": true}, http.StatusOK, nil)
	foreign := newProject(t)

	alice, bob := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, bob, "member")
	secret.addMember(t, alice, "member")
	foreign.addMember(t, alice, "member")

	parent := alice.createTask(t, p, map[string]any{"title": "Parent"})
	openTask := env.admin.createTask(t, open, map[string]any{"title": "Open piece"})
	secretTask := alice.createTask(t, secret, map[string]any{"title": "Secret piece"})
	foreignTask := alice.createTask(t, foreign, map[string]any{"title": "Foreign piece"})
	links := p.path("/tasks/%d/subtasks", parent.TaskNumber)

	var candidates []task
	bob.must(t, http.MethodGet, links+"/candidates?search=piece", nil, http.StatusOK, &candidates)
	if len(candidates) != 1 || candidates[0].ID != openTask.ID {
		t.Errorf("bob's candidates = %+v, want only %s", candidates, openTask.TaskID)
	}

	bob.expect(t, http.MethodPost, links, taskIDs(secretTask.ID), http.StatusNotFound)
	alice.expect(t, http.MethodPost, links, taskIDs(openTask.ID, foreignTask.ID), http.StatusBadRequest)
	if got := alice.subtasks(t, p, parent.TaskNumber); len(got) != 0 {
		t.Errorf("a refused batch attached %+v", got)
	}
	alice.expect(t, http.MethodPost, links, taskIDs(openTask.ID, secretTask.ID), http.StatusOK)

	if got := alice.subtasks(t, p, parent.TaskNumber); len(got) != 2 {
		t.Errorf("alice sees %+v, want both subtasks", got)
	}
	if got := bob.subtasks(t, p, parent.TaskNumber); len(got) != 1 || got[0].ID != openTask.ID {
		t.Errorf("bob sees %+v, want only %s", got, openTask.TaskID)
	}
	limited, _ := alice.pat(t, selected(map[string]string{"tasks": "write"}, p.ID))
	if got := limited.subtasks(t, p, parent.TaskNumber); len(got) != 0 {
		t.Errorf("project-limited token sees %+v, want none", got)
	}
	if got := bob.subtaskView(t, p, parent.TaskNumber); got.SubtaskCount != 2 {
		t.Errorf("subtask_count = %d, want 2", got.SubtaskCount)
	}

	got, ok := bob.listed(t, open)[openTask.ID]
	if !ok || got.ParentProjectKey != p.Key || got.ParentHidden {
		t.Errorf("subtask on its own board = %+v (listed %v), want it with parent project %s", got, ok, p.Key)
	}

	secretParent := alice.createTask(t, secret, map[string]any{"title": "Secret parent"})
	alice.expect(t, http.MethodPost, secret.path("/tasks/%d/subtasks", secretParent.TaskNumber), taskIDs(openTask.ID), http.StatusOK)
	hidden := bob.subtaskView(t, open, openTask.TaskNumber)
	if !hidden.ParentHidden || hidden.ParentTaskID != nil || hidden.ParentProjectKey != "" || hidden.ParentTaskTitle != "" {
		t.Errorf("bob sees %+v, want only parent_hidden", hidden)
	}
	for _, path := range []string{"/search/advanced?type=tasks&q=piece", links + "/candidates?search=piece"} {
		status, body := bob.call(http.MethodGet, path, nil)
		if status != http.StatusOK || !strings.Contains(string(body), "Open piece") {
			t.Errorf("GET %s: status %d without the subtask: %s", path, status, body)
		}
		if strings.Contains(string(body), "Secret") || strings.Contains(string(body), secretParent.TaskID) {
			t.Errorf("GET %s leaks the hidden parent: %s", path, body)
		}
	}

	bob.expect(t, http.MethodDelete, links+"/"+secretTask.ID.String(), nil, http.StatusNotFound)
	alice.expect(t, http.MethodDelete, links+"/"+secretTask.ID.String(), nil, http.StatusOK)
}

func TestSubtasksInOtherProjectsStayPut(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	sibling := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	third := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	foreign := newProject(t)
	admin := env.admin

	setup := func() (parent, own, other task) {
		t.Helper()
		parent = admin.createTask(t, p, map[string]any{"title": "Parent"})
		own = admin.createTask(t, p, map[string]any{"title": "Own", "parent_task_number": parent.TaskNumber})
		other = admin.createTask(t, sibling, map[string]any{"title": "Other"})
		admin.expect(t, http.MethodPost, p.path("/tasks/%d/subtasks", parent.TaskNumber), taskIDs(other.ID), http.StatusOK)
		return
	}
	move := func(from, to project, num int) int {
		t.Helper()
		var moved task
		admin.must(t, http.MethodPost, from.path("/tasks/%d/move", num), map[string]string{"target_project_key": to.Key}, http.StatusOK, &moved)
		return moved.TaskNumber
	}

	parent, own, other := setup()
	if _, ok := admin.listed(t, p)[own.ID]; ok {
		t.Error("a subtask in its parent's project is listed")
	}
	admin.expect(t, http.MethodPost, p.path("/tasks/%d/move", own.TaskNumber), map[string]string{"target_project_key": third.Key}, http.StatusBadRequest)
	num := move(p, third, parent.TaskNumber)
	if got := admin.subtasks(t, third, num); len(got) != 2 {
		t.Errorf("after moving the parent: %+v, want both subtasks", got)
	}
	if got := admin.subtaskView(t, sibling, other.TaskNumber); got.ID != other.ID || got.ParentProjectKey != third.Key {
		t.Errorf("subtask in another project = %+v, want it in place with parent project %s", got, third.Key)
	}
	otherNum := move(sibling, p, other.TaskNumber)
	if got := admin.subtaskView(t, p, otherNum); got.ParentProjectKey != third.Key {
		t.Errorf("subtask moved on its own = %+v, want its parent kept", got)
	}
	move(third, foreign, num)
	if got := admin.subtaskView(t, p, otherNum); got.ParentTaskID != nil || got.ParentHidden {
		t.Errorf("after the parent left the workspace: %+v, want no parent", got)
	}

	parent, own, other = setup()
	admin.expect(t, http.MethodDelete, p.path("/tasks/%d", parent.TaskNumber), nil, http.StatusOK)
	admin.expect(t, http.MethodGet, p.path("/tasks/%d", own.TaskNumber), nil, http.StatusNotFound)
	if got := admin.subtaskView(t, sibling, other.TaskNumber); got.ParentTaskID != nil || got.ParentHidden {
		t.Errorf("after deleting the parent: %+v, want a top-level task", got)
	}

	_, _, other = setup()
	admin.expect(t, http.MethodPatch, sibling.path("/workspace"), map[string]string{
		"workspace_key": foreign.WorkspaceKey, "missing_members": "add",
	}, http.StatusOK)
	if got := admin.subtaskView(t, sibling, other.TaskNumber); got.ParentTaskID != nil || got.ParentHidden {
		t.Errorf("after moving the project away: %+v, want a top-level task", got)
	}
}
