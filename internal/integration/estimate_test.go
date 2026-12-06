//go:build integration

package integration

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/google/uuid"
)

type estimatedTask struct {
	TaskNumber int  `json:"task_number"`
	Estimate   *int `json:"estimate"`
}

func TestTaskEstimate(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "admin")

	var plain, sized estimatedTask
	alice.must(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "unsized"}, http.StatusCreated, &plain)
	if plain.Estimate != nil {
		t.Fatalf("new task estimate = %d, want null", *plain.Estimate)
	}
	alice.must(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "sized", "estimate": 5}, http.StatusCreated, &sized)
	if sized.Estimate == nil || *sized.Estimate != 5 {
		t.Fatalf("estimate = %v, want 5", sized.Estimate)
	}
	alice.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "too big", "estimate": 1000}, http.StatusBadRequest)
	alice.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "negative", "estimate": -1}, http.StatusBadRequest)

	var got estimatedTask
	alice.must(t, http.MethodPatch, p.path("/tasks/%d", sized.TaskNumber), map[string]any{"estimate": 8}, http.StatusOK, &got)
	if got.Estimate == nil || *got.Estimate != 8 {
		t.Fatalf("after patch estimate = %v, want 8", got.Estimate)
	}
	alice.must(t, http.MethodPatch, p.path("/tasks/%d", sized.TaskNumber), map[string]any{"title": "renamed"}, http.StatusOK, &got)
	if got.Estimate == nil || *got.Estimate != 8 {
		t.Fatalf("estimate changed by unrelated patch: %v", got.Estimate)
	}

	filtered := func(pred map[string]any) []estimatedTask {
		tree, _ := json.Marshal(map[string]any{"children": []any{map[string]any{"predicate": pred}}})
		var res struct {
			Tasks []estimatedTask `json:"tasks"`
		}
		alice.must(t, http.MethodGet, p.path("/tasks?sort_by=estimate&sort_dir=asc&f=%s", base64.RawURLEncoding.EncodeToString(tree)), nil, http.StatusOK, &res)
		return res.Tasks
	}
	if ts := filtered(map[string]any{"field": "estimate", "op": "is_empty"}); len(ts) != 1 || ts[0].TaskNumber != plain.TaskNumber {
		t.Errorf("is_empty = %+v, want only the unsized task", ts)
	}
	if ts := filtered(map[string]any{"field": "estimate", "op": "gte", "value": 8}); len(ts) != 1 || ts[0].TaskNumber != sized.TaskNumber {
		t.Errorf("gte 8 = %+v, want only the sized task", ts)
	}

	alice.must(t, http.MethodPatch, p.path("/tasks/%d", sized.TaskNumber), map[string]any{"estimate": nil}, http.StatusOK, &got)
	if got.Estimate != nil {
		t.Fatalf("estimate after clearing = %d, want null", *got.Estimate)
	}

	var tmpl struct {
		ID              uuid.UUID `json:"id"`
		DefaultEstimate *int      `json:"default_estimate"`
	}
	alice.must(t, http.MethodPost, p.path("/templates"), map[string]any{"name": "Sized", "title": "From template", "default_estimate": 3}, http.StatusCreated, &tmpl)
	if tmpl.DefaultEstimate == nil || *tmpl.DefaultEstimate != 3 {
		t.Fatalf("template default_estimate = %v, want 3", tmpl.DefaultEstimate)
	}
	var fromTmpl, overridden estimatedTask
	alice.must(t, http.MethodPost, p.path("/tasks"), map[string]any{"template_id": tmpl.ID.String()}, http.StatusCreated, &fromTmpl)
	if fromTmpl.Estimate == nil || *fromTmpl.Estimate != 3 {
		t.Errorf("templated task estimate = %v, want 3", fromTmpl.Estimate)
	}
	alice.must(t, http.MethodPost, p.path("/tasks"), map[string]any{"template_id": tmpl.ID.String(), "estimate": 13}, http.StatusCreated, &overridden)
	if overridden.Estimate == nil || *overridden.Estimate != 13 {
		t.Errorf("overridden estimate = %v, want 13", overridden.Estimate)
	}
	alice.expect(t, http.MethodPatch, p.path("/templates/%s", tmpl.ID), map[string]any{"default_estimate": 1000}, http.StatusBadRequest)
}
