//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type templateWithFields struct {
	ID     uuid.UUID `json:"id"`
	Fields []struct {
		Key           string     `json:"key"`
		Label         string     `json:"label"`
		Options       []string   `json:"options"`
		SharedFieldID *uuid.UUID `json:"shared_field_id"`
	} `json:"fields"`
}

func TestSharedFields(t *testing.T) {
	t.Parallel()
	ws, dest := newWorkspace(t), newWorkspace(t)
	p, moved := newProjectIn(t, ws.Key, ws.ID), newProjectIn(t, ws.Key, ws.ID)
	admin, member := newUser(t), newUser(t)
	joinWorkspace(t, ws.Key, admin, "admin")
	joinWorkspace(t, ws.Key, member, "member")
	base := "/workspaces/" + ws.Key + "/shared_fields"

	location := func(options ...string) map[string]any {
		return map[string]any{"label": "Location", "type": "select", "required": true, "options": options}
	}
	var shared struct {
		ID            uuid.UUID `json:"id"`
		TemplateCount int       `json:"template_count"`
	}
	member.expect(t, http.MethodPost, base, location("BLR"), http.StatusForbidden)
	admin.must(t, http.MethodPost, base, location("BLR", "DEL"), http.StatusCreated, &shared)
	admin.expect(t, http.MethodPost, base, location("BLR"), http.StatusConflict)
	member.expect(t, http.MethodGet, base, nil, http.StatusOK)

	template := map[string]any{"name": "Seat", "title": "Seat request", "fields": []map[string]any{
		{"key": "loc", "shared_field_id": shared.ID},
		{"key": "floor", "label": "Floor", "type": "text", "show_if": map[string]any{"field": "loc", "op": "is", "values": []string{"BLR"}}},
	}}
	load := func(pr project) templateWithFields {
		t.Helper()
		var list []templateWithFields
		admin.must(t, http.MethodGet, pr.path("/templates"), nil, http.StatusOK, &list)
		if len(list) != 1 || len(list[0].Fields) != 2 {
			t.Fatalf("templates = %+v, want one with two fields", list)
		}
		return list[0]
	}
	admin.expect(t, http.MethodPost, p.path("/templates"), template, http.StatusCreated)
	admin.expect(t, http.MethodPost, moved.path("/templates"), template, http.StatusCreated)

	admin.must(t, http.MethodPut, base+"/"+shared.ID.String(), location("BLR", "DEL", "BOM"), http.StatusOK, &shared)
	if shared.TemplateCount != 2 {
		t.Errorf("template_count = %d, want 2", shared.TemplateCount)
	}
	tmpl := load(p)
	if f := tmpl.Fields[0]; f.Key != "loc" || f.Label != "Location" || len(f.Options) != 3 {
		t.Errorf("linked field = %+v, want the new option", f)
	}
	admin.expect(t, http.MethodPut, base+"/"+shared.ID.String(), location("DEL"), http.StatusConflict)
	admin.createTask(t, p, map[string]any{"template_id": tmpl.ID.String(), "fields": map[string]any{"loc": "BOM"}})

	env.admin.expect(t, http.MethodPatch, moved.path("/workspace"), map[string]string{"workspace_key": dest.Key, "missing_members": "add"}, http.StatusOK)
	var list []templateWithFields
	env.admin.must(t, http.MethodGet, moved.path("/templates"), nil, http.StatusOK, &list)
	if f := list[0].Fields[0]; f.SharedFieldID != nil || len(f.Options) != 3 {
		t.Errorf("field after the move = %+v, want an unlinked copy", f)
	}
	env.admin.expect(t, http.MethodPost, moved.path("/templates"), template, http.StatusBadRequest)

	admin.expect(t, http.MethodDelete, base+"/"+shared.ID.String(), nil, http.StatusOK)
	if f := load(p).Fields[0]; f.SharedFieldID != nil || f.Label != "Location" {
		t.Errorf("field after the delete = %+v, want an unlinked copy", f)
	}
}
