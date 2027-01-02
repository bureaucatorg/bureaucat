package handlers

import (
	"testing"

	"github.com/google/uuid"
)

func TestValidateAutoTransitions(t *testing.T) {
	a, b, c, d := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	in := map[uuid.UUID]bool{a: true, b: true, c: true}
	auto := func(from, to uuid.UUID, req ...uuid.UUID) WorkflowTransitionConfig {
		return WorkflowTransitionConfig{FromStateID: &from, ToStateID: to, IsAuto: true, RequiredStateIDs: req}
	}

	ok := []WorkflowTransitionConfig{auto(a, c, a, b), auto(b, c, a, b), {FromStateID: &a, ToStateID: b, MoverIDs: []uuid.UUID{d}}, {FromAny: true, ToStateID: b}}
	if msg := validateAutoTransitions(ok, in); msg != "" {
		t.Fatalf("valid graph rejected: %s", msg)
	}

	withMover := auto(a, c, b)
	withMover.AllowAssignees = true
	bad := map[string][]WorkflowTransitionConfig{
		"two from one state":     {auto(a, c, b), auto(a, b, c)},
		"no required states":     {auto(a, c)},
		"required outside graph": {auto(a, c, d)},
		"duplicate requirement":  {auto(a, c, b, b)},
		"movers on auto":         {withMover},
		"auto from any state":    {{FromAny: true, ToStateID: b, IsAuto: true, RequiredStateIDs: []uuid.UUID{c}}},
		"requirements on manual": {{FromStateID: &a, ToStateID: b, RequiredStateIDs: []uuid.UUID{c}}},
	}
	for name, tr := range bad {
		if validateAutoTransitions(tr, in) == "" {
			t.Errorf("%s: expected rejection", name)
		}
	}
}
