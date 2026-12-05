package handlers

import (
	"testing"

	"github.com/google/uuid"

	"bereaucat/internal/store"
)

func TestPickEntryState(t *testing.T) {
	backlog := store.ProjectState{ID: uuid.New(), Name: "Backlog", IsDefault: true}
	todo := store.ProjectState{ID: uuid.New(), Name: "Todo"}
	done := store.ProjectState{ID: uuid.New(), Name: "Done"}
	states := []store.ProjectState{backlog, todo, done}

	cases := map[string]struct {
		entry map[uuid.UUID]bool
		want  string
		ok    bool
	}{
		"default is entry":     {map[uuid.UUID]bool{todo.ID: true, backlog.ID: true}, "Backlog", true},
		"default not entry":    {map[uuid.UUID]bool{done.ID: true, todo.ID: true}, "Todo", true},
		"no entry states":      {map[uuid.UUID]bool{}, "", false},
		"entry outside states": {map[uuid.UUID]bool{uuid.New(): true}, "", false},
	}
	for name, tc := range cases {
		got, ok := pickEntryState(states, tc.entry)
		if ok != tc.ok || got.Name != tc.want {
			t.Errorf("%s: got (%q, %v), want (%q, %v)", name, got.Name, ok, tc.want, tc.ok)
		}
	}
}

func TestCanMoveOut(t *testing.T) {
	creator, other := uuid.New(), uuid.New()
	if !canMoveOut("admin", creator, other) {
		t.Error("project admin should be able to move any task")
	}
	if !canMoveOut("member", creator, creator) {
		t.Error("creator should be able to move their own task")
	}
	if canMoveOut("member", creator, other) {
		t.Error("member must not move a task they did not create")
	}
	if canMoveOut("guest", creator, other) {
		t.Error("guest must not move a task they did not create")
	}
}
