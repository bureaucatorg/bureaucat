//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestTemplateUserField(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, bob, carol, outsider := newUser(t), newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "admin")
	p.addMember(t, bob, "member")
	p.addMember(t, carol, "member")

	template := func(users ...*client) map[string]any {
		ids := []string{}
		for _, u := range users {
			ids = append(ids, u.User.ID.String())
		}
		return map[string]any{"name": "Access", "title": "Access request", "fields": []map[string]any{
			{"key": "approver", "label": "Approver", "type": "user", "required": true, "options": ids},
		}}
	}
	alice.expect(t, http.MethodPost, p.path("/templates"), template(bob, outsider), http.StatusBadRequest)

	var tmpl struct {
		ID uuid.UUID `json:"id"`
	}
	alice.must(t, http.MethodPost, p.path("/templates"), template(bob), http.StatusCreated, &tmpl)

	request := func(approver *client) map[string]any {
		return map[string]any{"template_id": tmpl.ID.String(), "fields": map[string]any{"approver": approver.User.ID.String()}}
	}
	alice.expect(t, http.MethodPost, p.path("/tasks"), request(carol), http.StatusBadRequest)

	tk := alice.createTask(t, p, request(bob))
	if !alice.getTask(t, p, tk.TaskNumber).hasFollower(bob.User.ID) {
		t.Error("the picked user should be mentioned and follow the task")
	}

	env.admin.must(t, http.MethodDelete, p.path("/members/%s", bob.User.ID), nil, http.StatusOK, nil)
	alice.expect(t, http.MethodPost, p.path("/tasks"), request(bob), http.StatusBadRequest)
}
