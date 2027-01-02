//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type answeredTask struct {
	TaskNumber  int    `json:"task_number"`
	Description string `json:"description"`
	Template    *struct {
		ID     *uuid.UUID     `json:"id"`
		Name   string         `json:"name"`
		Values map[string]any `json:"values"`
		HTML   string         `json:"html"`
	} `json:"template"`
}

func TestTemplateAnswers(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	other := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	bob := newUser(t)
	p.addMember(t, bob, "member")
	r := newReceiver(t)
	newWebhook(t, p, r, nil)

	location := func(options ...string) map[string]any {
		return map[string]any{"key": "location", "label": "Location", "type": "select", "required": true, "options": options}
	}
	disk := map[string]any{"key": "disk", "label": "Disk", "type": "number"}
	approver := map[string]any{"key": "approver", "label": "Approver", "type": "user", "options": []uuid.UUID{bob.User.ID}}
	var tmpl struct {
		ID uuid.UUID `json:"id"`
	}
	env.admin.must(t, http.MethodPost, p.path("/templates"), map[string]any{
		"name": "EC2", "title": "EC2 request", "fields": []any{location("BLR", "BOM"), disk, approver},
	}, http.StatusCreated, &tmpl)

	var tk answeredTask
	env.admin.must(t, http.MethodPost, p.path("/tasks"), map[string]any{
		"template_id": tmpl.ID, "description": "<p>extra zqnote</p>", "fields": map[string]any{"location": "BOM", "disk": 100},
	}, http.StatusCreated, &tk)
	if tk.Description != "<p>extra zqnote</p>" || tk.Template == nil || tk.Template.Values["location"] != "BOM" || tk.Template.Values["disk"] != 100.0 {
		t.Fatalf("created task = %+v, want the answers apart from the description", tk)
	}
	r.wait(t, "task.created", 1)
	created := r.ofType("task.created")[0].Data.Task
	if f := created["fields"].(map[string]any); f["location"] != "BOM" || f["disk"] != 100.0 || created["template"].(map[string]any)["name"] != "EC2" {
		t.Fatalf("task.created: got %v", created)
	}

	// The template changes: BOM is gone, DEL is new.
	env.admin.expect(t, http.MethodPatch, p.path("/templates/%s", tmpl.ID), map[string]any{"fields": []any{location("BLR", "DEL"), disk, approver}}, http.StatusOK)
	task := p.path("/tasks/%d", tk.TaskNumber)
	edit := func(fields map[string]any) map[string]any { return map[string]any{"fields": fields} }
	bob.expect(t, http.MethodPatch, task, edit(map[string]any{"location": "XXX"}), http.StatusBadRequest)
	bob.expect(t, http.MethodPatch, task, edit(map[string]any{"nope": "x"}), http.StatusBadRequest)
	bob.expect(t, http.MethodPatch, task, edit(map[string]any{"location": nil}), http.StatusBadRequest)

	var edited answeredTask
	env.admin.must(t, http.MethodPatch, task, edit(map[string]any{"disk": nil, "approver": bob.User.ID}), http.StatusOK, &edited)
	if v := edited.Template.Values; v["location"] != "BOM" || v["disk"] != nil || v["approver"] != bob.User.ID.String() {
		t.Fatalf("values after the edit = %v", v)
	}
	if !env.admin.getTask(t, p, tk.TaskNumber).hasFollower(bob.User.ID) {
		t.Error("a user picked in an edit should follow the task")
	}
	r.wait(t, "task.updated", 1)
	c := r.ofType("task.updated")[0].Data.Changes["fields"]
	from, to := c["from"].(map[string]any), c["to"].(map[string]any)
	if len(to) != 2 || from["disk"] != 100.0 || to["disk"] != nil || to["approver"].(map[string]any)["username"] == nil {
		t.Fatalf("task.updated: got changes %v", c)
	}

	env.admin.expect(t, http.MethodPatch, task, edit(map[string]any{"location": "DEL"}), http.StatusOK)

	// Without its template the task keeps the fields it was last saved with.
	env.admin.expect(t, http.MethodDelete, p.path("/templates/%s", tmpl.ID), nil, http.StatusOK)
	var orphan answeredTask
	env.admin.must(t, http.MethodPatch, task, edit(map[string]any{"location": "BLR"}), http.StatusOK, &orphan)
	if orphan.Template.ID != nil || orphan.Template.Values["location"] != "BLR" || !strings.Contains(orphan.Template.HTML, "<p>BLR</p>") {
		t.Fatalf("task without its template = %+v", orphan.Template)
	}

	var moved answeredTask
	env.admin.must(t, http.MethodPost, p.path("/tasks/%d/move", tk.TaskNumber), map[string]string{"target_project_key": other.Key}, http.StatusOK, &moved)
	if moved.Template == nil || moved.Template.Values["location"] != "BLR" {
		t.Fatalf("moved task = %+v, want its answers", moved.Template)
	}

	plain := env.admin.createTask(t, p, map[string]any{})
	env.admin.expect(t, http.MethodPatch, p.path("/tasks/%d", plain.TaskNumber), edit(map[string]any{"location": "BLR"}), http.StatusBadRequest)
}
