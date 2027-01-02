package handlers

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"bureaucat/internal/notifier"
)

func fptr(f float64) *float64 { return &f }

func TestNormalizeTemplateFields(t *testing.T) {
	got, err := normalizeTemplateFields([]TemplateField{
		{Key: "env", Label: " Environment ", Type: FieldSelect, Options: []string{"dev", " dev", "", "prod"}, Min: fptr(1)},
		{Key: "ram", Label: "RAM", Type: FieldNumber, Options: []string{"x"}, Multiple: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Label != "Environment" || strings.Join(got[0].Options, ",") != "dev,prod" || got[0].Min != nil {
		t.Errorf("select not normalized: %+v", got[0])
	}
	if got[1].Options != nil || got[1].Multiple {
		t.Errorf("number kept select attributes: %+v", got[1])
	}

	bad := [][]TemplateField{
		{{Key: "a", Label: "", Type: FieldText}},
		{{Key: "A b", Label: "A", Type: FieldText}},
		{{Key: "a", Label: "A", Type: FieldText}, {Key: "a", Label: "B", Type: FieldText}},
		{{Key: "a", Label: "A", Type: FieldSelect}},
		{{Key: "a", Label: "A", Type: FieldNumber, Min: fptr(5), Max: fptr(1)}},
		{{Key: "a", Label: "A", Type: "date"}},
	}
	for i, fields := range bad {
		if _, err := normalizeTemplateFields(fields); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

var ec2Fields = []TemplateField{
	{Key: "reason", Label: "Why is it needed", Type: FieldTextarea, Required: true},
	{Key: "ram", Label: "RAM (GB)", Type: FieldNumber, Required: true, Min: fptr(1), Max: fptr(512)},
	{Key: "env", Label: "Account", Type: FieldSelect, Required: true, Options: []string{"dev", "kite"}},
	{Key: "ports", Label: "Ports", Type: FieldSelect, Multiple: true, Options: []string{"22", "443"}},
	{Key: "note", Label: "Note", Type: FieldText},
}

func TestCheckTemplateValues(t *testing.T) {
	_, err := checkTemplateValues(ec2Fields, map[string]any{"ram": "1024", "env": "prod", "extra": "x"})
	if err == nil {
		t.Fatal("expected error")
	}
	for _, want := range []string{`"Why is it needed" is required`, `"RAM (GB)" must be at most 512`, `"Account" has invalid option "prod"`, `unknown field "extra"`} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q missing %q", err, want)
		}
	}

	got, err := checkTemplateValues(ec2Fields, map[string]any{
		"reason": "load test", "ram": float64(16), "env": "dev", "ports": []any{"443", "443", "22"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got[1].values[0] != "16" || strings.Join(got[3].values, ",") != "443,22" || len(got[4].values) != 0 {
		t.Errorf("unexpected values: %+v", got)
	}
}

func TestRenderTemplateFields(t *testing.T) {
	fields := []renderedField{
		{label: "Why <b>", values: []string{"line1\n<script>"}},
		{label: "Ports", values: []string{"22", "443"}, multi: true},
		{label: "Note"},
	}

	h := renderTemplateFields(fields, nil)
	for _, want := range []string{"<h3>Why &lt;b&gt;</h3>", "<p>line1<br>&lt;script&gt;</p>", "<li><p>443</p></li>", "<em>No response</em>"} {
		if !strings.Contains(h, want) {
			t.Errorf("html %q missing %q", h, want)
		}
	}
}

func TestFitAnswers(t *testing.T) {
	saved := []TemplateField{
		{Key: "env", Type: FieldSelect, Options: []string{"dev", "old"}},
		{Key: "ports", Type: FieldSelect, Options: []string{"22"}},
		{Key: "size", Type: FieldText},
		{Key: "gone", Type: FieldText},
	}
	fields := []TemplateField{
		{Key: "env", Label: "Env", Type: FieldSelect, Options: []string{"dev"}},
		{Key: "ports", Label: "Ports", Type: FieldSelect, Multiple: true, Options: []string{"22"}},
		{Key: "size", Label: "Size", Type: FieldNumber},
	}
	got := fitAnswers(fields, saved, map[string]any{"env": "old", "ports": "22", "size": "large", "gone": "x"})
	checked, err := checkTemplateValues(fields, got)
	if err != nil {
		t.Fatal(err)
	}
	values := templateAnswers(checked)
	if values["env"] != "old" {
		t.Errorf("a removed option should stay on the task: %v", values)
	}
	if ports, _ := values["ports"].([]string); len(ports) != 1 {
		t.Errorf("a single pick should become a list: %v", values)
	}
	if len(values) != 2 {
		t.Errorf("answers that no longer fit should be dropped: %v", values)
	}
}

func TestNormalizeFieldConditions(t *testing.T) {
	env := TemplateField{Key: "env", Label: "Env", Type: FieldSelect, Options: []string{"dev", "prod"}}
	ram := TemplateField{Key: "ram", Label: "RAM", Type: FieldNumber}
	note := func(c FieldCondition) TemplateField {
		return TemplateField{Key: "note", Label: "Note", Type: FieldText, ShowIf: &c}
	}

	got, err := normalizeTemplateFields([]TemplateField{env, ram, note(FieldCondition{Field: "ram", Op: CondGt, Values: []string{" 64.0 "}})})
	if err != nil {
		t.Fatal(err)
	}
	if v := got[2].ShowIf.Values; len(v) != 1 || v[0] != "64" {
		t.Errorf("number value not normalized: %v", v)
	}

	bad := [][]TemplateField{
		{note(FieldCondition{Field: "env", Op: CondFilled}), env},
		{note(FieldCondition{Field: "note", Op: CondFilled})},
		{env, note(FieldCondition{Field: "env", Op: CondGt, Values: []string{"dev"}})},
		{env, note(FieldCondition{Field: "env", Op: CondIs, Values: []string{"uat"}})},
		{env, note(FieldCondition{Field: "env", Op: CondIs})},
		{ram, note(FieldCondition{Field: "ram", Op: CondGt, Values: []string{"lots"}})},
		{ram, note(FieldCondition{Field: "ram", Op: CondGt, Values: []string{"NaN"}})},
		{ram, note(FieldCondition{Field: "ram", Op: CondGt, Values: []string{"1", "2"}})},
	}
	for i, fields := range bad {
		if _, err := normalizeTemplateFields(fields); err == nil {
			t.Errorf("case %d: expected error", i)
		}
	}
}

func TestFieldConditionMatches(t *testing.T) {
	types := map[string]string{"text": FieldText, "num": FieldNumber, "sel": FieldSelect}
	cases := []struct {
		field  string
		op     string
		values []string
		answer []string
		want   bool
	}{
		{"sel", CondIs, []string{"a", "b"}, []string{"b", "c"}, true},
		{"sel", CondIs, []string{"a"}, []string{"c"}, false},
		{"sel", CondIsNot, []string{"a"}, []string{"c"}, true},
		{"sel", CondIsNot, []string{"a"}, []string{"a", "c"}, false},
		{"sel", CondIsNot, []string{"a"}, nil, false},
		{"num", CondGt, []string{"9"}, []string{"10"}, true},
		{"num", CondGt, []string{"10"}, []string{"10"}, false},
		{"num", CondGte, []string{"10"}, []string{"10"}, true},
		{"num", CondLt, []string{"10"}, []string{"9"}, true},
		{"num", CondLte, []string{"10"}, []string{"11"}, false},
		{"text", CondIs, []string{"Prod"}, []string{"prod"}, true},
		{"text", CondContains, []string{"prod"}, []string{"the PROD box"}, true},
		{"text", CondNotContains, []string{"prod"}, []string{"dev"}, true},
		{"text", CondFilled, nil, []string{"x"}, true},
		{"text", CondFilled, nil, nil, false},
		{"text", CondEmpty, nil, nil, true},
		{"text", CondEmpty, nil, []string{"x"}, false},
	}
	for i, c := range cases {
		cond := FieldCondition{Field: c.field, Op: c.op, Values: c.values}
		if got := cond.matches(map[string][]string{c.field: c.answer}, types); got != c.want {
			t.Errorf("case %d (%s %s): got %v, want %v", i, c.field, c.op, got, c.want)
		}
	}
	if (FieldCondition{Field: "text", Op: CondEmpty}).matches(map[string][]string{}, types) {
		t.Error("a hidden field should not match empty")
	}
}

func TestCheckTemplateValuesHiddenFields(t *testing.T) {
	fields := []TemplateField{
		{Key: "env", Label: "Env", Type: FieldSelect, Required: true, Options: []string{"dev", "prod"}},
		{Key: "approver", Label: "Approver", Type: FieldText, Required: true, ShowIf: &FieldCondition{Field: "env", Op: CondIs, Values: []string{"prod"}}},
		{Key: "ticket", Label: "Ticket", Type: FieldText, Required: true, ShowIf: &FieldCondition{Field: "approver", Op: CondFilled}},
	}

	got, err := checkTemplateValues(fields, map[string]any{"env": "dev", "approver": "x", "ticket": "y"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0].label != "Env" {
		t.Errorf("hidden fields should be left out, chain included: %+v", got)
	}

	_, err = checkTemplateValues(fields, map[string]any{"env": "prod"})
	if err == nil || !strings.Contains(err.Error(), `"Approver" is required`) || strings.Contains(err.Error(), "Ticket") {
		t.Errorf("only the visible required field should be reported, got %v", err)
	}
}

func TestUserFields(t *testing.T) {
	const ada, bob = "11111111-1111-4111-8111-11111111111a", "22222222-2222-4222-8222-22222222222b"

	fields, err := normalizeTemplateFields([]TemplateField{
		{Key: "approver", Label: "Approver", Type: FieldUser, Required: true, Options: []string{strings.ToUpper(ada), ada, bob}},
		{Key: "reviewers", Label: "Reviewers", Type: FieldUser, Multiple: true, Options: []string{ada, bob}},
		{Key: "note", Label: "Note", Type: FieldText, ShowIf: &FieldCondition{Field: "approver", Op: CondIs, Values: []string{strings.ToUpper(bob)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(fields[0].Options, ",") != ada+","+bob {
		t.Errorf("user options not normalized: %v", fields[0].Options)
	}
	for i, opts := range [][]string{nil, {"ada"}} {
		if _, err := normalizeTemplateFields([]TemplateField{{Key: "a", Label: "A", Type: FieldUser, Options: opts}}); err == nil {
			t.Errorf("options case %d: expected error", i)
		}
	}

	for i, v := range []any{nil, "33333333-3333-4333-8333-333333333333", []any{ada, bob}} {
		if _, err := checkTemplateValues(fields, map[string]any{"approver": v}); err == nil {
			t.Errorf("value case %d: expected error", i)
		}
	}
	got, err := checkTemplateValues(fields, map[string]any{"approver": strings.ToUpper(bob), "reviewers": []any{ada, bob}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Errorf("the note should show when bob is picked: %+v", got)
	}

	names := map[string]string{ada: mentionName("Ada", "[x] L", "ada"), bob: "Bob <b>"}
	h := renderTemplateFields(got, names)
	if ids := notifier.ParseMentions(h); len(ids) != 2 {
		t.Errorf("want 2 mentions, got %v in %q", ids, h)
	}
	if !strings.Contains(h, `<a href="/profile/`+bob+`">@Bob &lt;b&gt;</a>`) {
		t.Errorf("name not escaped: %q", h)
	}

	fields[0].Options = nil
	if _, err := checkTemplateValues(fields, nil); err == nil || !strings.Contains(err.Error(), "nobody left to pick") {
		t.Errorf("an emptied user list should say so, got %v", err)
	}
}

func TestApplySharedField(t *testing.T) {
	id := uuid.New()
	location := SharedFieldDefinition{Label: "Location", Type: FieldSelect, Options: []string{"BLR", "DEL"}}
	fields := []TemplateField{
		{Key: "loc", SharedFieldID: &id},
		{Key: "floor", Label: "Floor", Type: FieldText, ShowIf: &FieldCondition{Field: "loc", Op: CondIs, Values: []string{"BLR"}}},
	}

	got, err := applySharedField(fields, id, location)
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Key != "loc" || got[0].Label != "Location" || len(got[0].Options) != 2 || got[0].SharedFieldID == nil {
		t.Errorf("definition not applied: %+v", got[0])
	}
	if fields[0].Label != "" {
		t.Error("the input fields should not change")
	}

	location.Options = []string{"DEL"}
	if _, err := applySharedField(got, id, location); err == nil {
		t.Error("removing an option a condition uses should fail")
	}

	if other := uuid.New(); unlinkSharedFields(got, &other) {
		t.Error("unlinked a field with another ID")
	}
	if !unlinkSharedFields(got, nil) || got[0].SharedFieldID != nil || got[0].Label != "Location" {
		t.Errorf("an unlinked field should keep its definition: %+v", got[0])
	}
}
