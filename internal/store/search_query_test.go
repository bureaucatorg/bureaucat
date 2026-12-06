package store

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestParseSearchQuery(t *testing.T) {
	cases := []struct {
		in   string
		text string
		ops  []SearchOperator
	}{
		{"deploy rollback", "deploy rollback", []SearchOperator{}},
		{`assignee:me "exact phrase" -noise`, `"exact phrase" -noise`, []SearchOperator{{Name: "assignee", Value: "me"}}},
		{`label:"needs review" STATE:Open crash`, "crash", []SearchOperator{{Name: "label", Value: "needs review"}, {Name: "state", Value: "Open"}}},
		{"-label:bug author:@ravi", "", []SearchOperator{{Name: "label", Value: "bug", Negate: true}, {Name: "creator", Value: "@ravi"}}},
		{"created>2026-11-01 updated:<=today", "", []SearchOperator{{Name: "created", Value: ">2026-11-01"}, {Name: "updated", Value: "<=today"}}},
		{"https://example.com/x foo:bar project:", "https://example.com/x foo:bar project:", []SearchOperator{}},
		{"state>open", "state>open", []SearchOperator{}},
		{"project:eng,ops", "", []SearchOperator{{Name: "project", Value: "eng,ops"}}},
	}
	for _, tc := range cases {
		got := ParseSearchQuery(tc.in)
		if got.Text != tc.text {
			t.Errorf("%q: text = %q, want %q", tc.in, got.Text, tc.text)
		}
		if !reflect.DeepEqual(got.Operators, tc.ops) {
			t.Errorf("%q: operators = %+v, want %+v", tc.in, got.Operators, tc.ops)
		}
	}
}

func TestCompileSearchOperators(t *testing.T) {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	caller := uuid.New()
	q := ParseSearchQuery("project:eng state:open,Review -label:bug priority:high,1 assignee:me,none is:subtask has:attachment created:>2026-11-01")
	a := newArgBuffer(0)
	sql, err := compileSearchOperators(a, q.Operators, caller, now, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"p.project_key = ANY", "ps.state_type::text = ANY", "lower(ps.name) = ANY", "NOT (EXISTS (SELECT 1 FROM task_labels",
		"t.priority = ANY", "NOT EXISTS (SELECT 1 FROM task_assignees", "t.parent_task_id IS NOT NULL", "FROM attachments sa", "t.created_at >= "} {
		if !strings.Contains(sql, want) {
			t.Errorf("missing %q in %s", want, sql)
		}
	}
	if strings.Contains(sql, "eng") || strings.Contains(sql, "bug") {
		t.Errorf("values must be bound, not inlined: %s", sql)
	}
	if !reflect.DeepEqual(a.args[0], []string{"ENG"}) {
		t.Errorf("project key arg = %v, want [ENG]", a.args[0])
	}
}

func TestCompileSearchOperatorsForPagesSkipsTaskOnly(t *testing.T) {
	q := ParseSearchQuery("project:eng state:open creator:me")
	if !q.HasTaskOnlyOperators() {
		t.Fatal("state: is task-only")
	}
	sql, err := compileSearchOperators(newArgBuffer(0), q.Operators, uuid.New(), time.Now(), true)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(sql, "ps.") || !strings.Contains(sql, "pg.created_by") {
		t.Errorf("unexpected pages SQL: %s", sql)
	}
}

func TestCompileSearchOperatorErrors(t *testing.T) {
	for _, in := range []string{"priority:extreme", "is:pinned", "has:magic", "created:>someday"} {
		q := ParseSearchQuery(in)
		if _, err := compileSearchOperators(newArgBuffer(0), q.Operators, uuid.New(), time.Now(), false); err == nil {
			t.Errorf("%q: expected an error", in)
		}
	}
}

func TestSplitHeadline(t *testing.T) {
	got := splitHeadline("the " + snippetStart + "deploy" + snippetStop + " <b>failed</b>\n again " + snippetStart + "rollback" + snippetStop)
	want := []SnippetPart{{Text: "the "}, {Text: "deploy", Match: true}, {Text: " <b>failed</b> again "}, {Text: "rollback", Match: true}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestSplitSnippetRestoresMentionAt(t *testing.T) {
	source := "@Ada Lovelace can you give bucket\n accesses for the yak nodes … ping @Bob later"
	headline := "Ada Lovelace can you give bucket accesses for the " + snippetStart + "yak" + snippetStop + headlineDelimiter + "Bob later"
	got := splitSnippet(headline, source)
	want := []SnippetPart{{Text: "@Ada Lovelace can you give bucket accesses for the "}, {Text: "yak", Match: true}, {Text: " … @Bob later"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	got = splitSnippet(snippetStart+"yak"+snippetStop+" nodes", "the yak nodes")
	want = []SnippetPart{{Text: "yak", Match: true}, {Text: " nodes"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("no mention: got %+v, want %+v", got, want)
	}
}

func TestSearchTextFromTree(t *testing.T) {
	tree := FilterTree{Children: []FilterNode{
		{Predicate: &Predicate{Field: "priority", Op: "gte", Value: mustRaw(t, 3)}},
		{Predicate: &Predicate{Field: "search", Op: "contains", Value: mustRaw(t, "  deploy ")}},
	}}
	if got := SearchTextFromTree(tree); got != "deploy" {
		t.Fatalf("got %q", got)
	}
	if got := SearchTextFromTree(FilterTree{}); got != "" {
		t.Fatalf("empty tree gave %q", got)
	}
}

func TestHighlightSimilarWords(t *testing.T) {
	got := highlightSimilarWords("GPT for SEBI Circulars", "gpu")
	want := []SnippetPart{{Text: "GPT", Match: true}, {Text: " for SEBI Circulars"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("typo: got %+v, want %+v", got, want)
	}
	got = highlightSimilarWords("Kubernetes upgrade", "kuber")
	want = []SnippetPart{{Text: "Kubernetes", Match: true}, {Text: " upgrade"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("substring: got %+v, want %+v", got, want)
	}
}
