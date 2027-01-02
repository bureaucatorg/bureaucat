//go:build integration

package integration

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
)

func TestSavingAutoTransitionAdvancesParkedTasks(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")

	var states []struct {
		ID uuid.UUID `json:"id"`
	}
	env.admin.must(t, http.MethodGet, p.path("/states"), nil, http.StatusOK, &states)
	if len(states) < 3 {
		t.Fatalf("need 3 states, project has %d", len(states))
	}
	entry, review, done := states[0].ID, states[1].ID, states[2].ID

	graph := func(auto bool) map[string]any {
		transitions := []map[string]any{{"from_state_id": entry, "to_state_id": review}}
		if auto {
			transitions = append(transitions, map[string]any{
				"from_state_id": review, "to_state_id": done, "is_auto": true, "required_state_ids": []uuid.UUID{entry, review},
			})
		}
		return map[string]any{
			"states": []map[string]any{
				{"state_id": entry, "is_entry": true},
				{"state_id": review},
				{"state_id": done},
			},
			"transitions": transitions,
		}
	}
	env.admin.must(t, http.MethodPut, p.path("/workflow"), graph(false), http.StatusOK, nil)
	env.admin.must(t, http.MethodPut, p.path("/workflow/enabled"), map[string]bool{"enabled": true}, http.StatusOK, nil)

	tk := alice.createTask(t, p, map[string]any{"state_id": entry.String()})
	alice.must(t, http.MethodPatch, p.path("/tasks/%d", tk.TaskNumber), map[string]any{"state_id": review.String()}, http.StatusOK, nil)
	if got := alice.getTask(t, p, tk.TaskNumber); got.StateID != review {
		t.Fatalf("task in %s before the auto edge exists, want %s", got.StateID, review)
	}

	env.admin.must(t, http.MethodPut, p.path("/workflow"), graph(true), http.StatusOK, nil)
	if got := alice.getTask(t, p, tk.TaskNumber); got.StateID != done {
		t.Fatalf("parked task in %s after saving the auto edge, want %s", got.StateID, done)
	}
}

func TestMoveInFiresSatisfiedAutoTransition(t *testing.T) {
	t.Parallel()
	src, dst := newProject(t), newProject(t)

	var states []struct {
		ID uuid.UUID `json:"id"`
	}
	env.admin.must(t, http.MethodGet, dst.path("/states"), nil, http.StatusOK, &states)
	if len(states) < 2 {
		t.Fatalf("need 2 states, project has %d", len(states))
	}
	entry, next := states[0].ID, states[1].ID
	env.admin.must(t, http.MethodPut, dst.path("/workflow"), map[string]any{
		"states": []map[string]any{{"state_id": entry, "is_entry": true}, {"state_id": next}},
		"transitions": []map[string]any{{
			"from_state_id": entry, "to_state_id": next, "is_auto": true, "required_state_ids": []uuid.UUID{entry},
		}},
	}, http.StatusOK, nil)
	env.admin.must(t, http.MethodPut, dst.path("/workflow/enabled"), map[string]bool{"enabled": true}, http.StatusOK, nil)

	tk := env.admin.createTask(t, src, map[string]any{})
	var moved task
	env.admin.must(t, http.MethodPost, src.path("/tasks/%d/move", tk.TaskNumber), map[string]string{"target_project_key": dst.Key}, http.StatusOK, &moved)
	if got := env.admin.getTask(t, dst, moved.TaskNumber); got.StateID != next {
		t.Fatalf("moved-in task in %s, want auto-advanced to %s", got.StateID, next)
	}
}

func TestTransitionFromAnyState(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")

	var states []struct {
		ID uuid.UUID `json:"id"`
	}
	env.admin.must(t, http.MethodGet, p.path("/states"), nil, http.StatusOK, &states)
	if len(states) < 4 {
		t.Fatalf("need 4 states, project has %d", len(states))
	}
	open, review, stop, locked := states[0].ID, states[1].ID, states[2].ID, states[3].ID
	save := func(want int, transitions ...map[string]any) {
		t.Helper()
		env.admin.must(t, http.MethodPut, p.path("/workflow"), map[string]any{
			"states": []map[string]any{
				{"state_id": open, "is_entry": true}, {"state_id": review, "is_entry": true},
				{"state_id": stop}, {"state_id": locked, "is_entry": true},
			},
			"transitions": transitions,
		}, want, nil)
	}

	anyToStop := map[string]any{"from_any": true, "to_state_id": stop}
	save(http.StatusBadRequest, map[string]any{"to_state_id": stop})
	save(http.StatusBadRequest, map[string]any{"from_any": true, "from_state_id": open, "to_state_id": stop})
	save(http.StatusBadRequest, anyToStop, anyToStop)
	save(http.StatusOK, anyToStop, map[string]any{"from_state_id": locked, "to_state_id": stop, "allow_assignees": true})
	env.admin.must(t, http.MethodPut, p.path("/workflow/enabled"), map[string]bool{"enabled": true}, http.StatusOK, nil)

	move := func(from, to uuid.UUID, want int) {
		t.Helper()
		tk := alice.createTask(t, p, map[string]any{"state_id": from.String()})
		alice.must(t, http.MethodPatch, p.path("/tasks/%d", tk.TaskNumber), map[string]any{"state_id": to.String()}, want, nil)
	}
	move(open, stop, http.StatusOK)
	move(review, stop, http.StatusOK)
	move(open, review, http.StatusUnprocessableEntity)
	move(locked, stop, http.StatusForbidden)
}
