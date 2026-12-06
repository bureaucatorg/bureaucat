package store

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
)

// SearchOperator is one inline filter such as `assignee:me` or `-label:bug`.
type SearchOperator struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Negate bool   `json:"negate,omitempty"`
}

// SearchQuery is a raw query split into free text and operators.
type SearchQuery struct {
	Text      string           `json:"text"`
	Operators []SearchOperator `json:"operators"`
}

// IsEmpty reports whether the query has neither text nor operators.
func (q SearchQuery) IsEmpty() bool {
	return strings.TrimSpace(q.Text) == "" && len(q.Operators) == 0
}

var operatorAliases = map[string]string{
	"project":   "project",
	"workspace": "workspace",
	"state":     "state",
	"status":    "state",
	"is":        "is",
	"has":       "has",
	"assignee":  "assignee",
	"creator":   "creator",
	"author":    "creator",
	"commenter": "commenter",
	"label":     "label",
	"priority":  "priority",
	"created":   "created",
	"updated":   "updated",
}

// pageOperators are the operators that also apply to pages.
var pageOperators = map[string]bool{"project": true, "workspace": true, "creator": true, "created": true, "updated": true}

// HasTaskOnlyOperators reports whether any operator only makes sense for tasks.
func (q SearchQuery) HasTaskOnlyOperators() bool {
	for _, op := range q.Operators {
		if !pageOperators[op.Name] {
			return true
		}
	}
	return false
}

// ParseSearchQuery splits q into operators and the free text left for full-text matching.
// Unknown `name:value` tokens stay in the text so URLs and the like still search.
func ParseSearchQuery(q string) SearchQuery {
	out := SearchQuery{Operators: []SearchOperator{}}
	var text []string
	for _, tok := range tokenizeSearch(q) {
		if op, ok := parseOperatorToken(tok); ok {
			out.Operators = append(out.Operators, op)
			continue
		}
		text = append(text, tok)
	}
	out.Text = strings.Join(text, " ")
	return out
}

func tokenizeSearch(s string) []string {
	var toks []string
	var b strings.Builder
	inQuote := false
	for _, r := range s {
		switch {
		case r == '"':
			inQuote = !inQuote
			b.WriteRune(r)
		case unicode.IsSpace(r) && !inQuote:
			if b.Len() > 0 {
				toks = append(toks, b.String())
				b.Reset()
			}
		default:
			b.WriteRune(r)
		}
	}
	if b.Len() > 0 {
		toks = append(toks, b.String())
	}
	return toks
}

func parseOperatorToken(tok string) (SearchOperator, bool) {
	negate := false
	body := tok
	if strings.HasPrefix(body, "-") {
		negate = true
		body = body[1:]
	}
	i := strings.IndexAny(body, ":<>")
	if i <= 0 {
		return SearchOperator{}, false
	}
	name, ok := operatorAliases[strings.ToLower(body[:i])]
	if !ok {
		return SearchOperator{}, false
	}
	value := body[i:]
	if value[0] == ':' {
		value = value[1:]
	} else if name != "created" && name != "updated" {
		return SearchOperator{}, false
	}
	value = strings.Trim(value, `"`)
	if value == "" {
		return SearchOperator{}, false
	}
	return SearchOperator{Name: name, Value: value, Negate: negate}, true
}

func splitValues(v string) []string {
	parts := strings.Split(v, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

var stateTypes = map[string][]string{
	"open":      {"backlog", "unstarted", "started"},
	"closed":    {"completed", "cancelled"},
	"backlog":   {"backlog"},
	"unstarted": {"unstarted"},
	"started":   {"started"},
	"completed": {"completed"},
	"done":      {"completed"},
	"cancelled": {"cancelled"},
	"canceled":  {"cancelled"},
}

var priorityNames = map[string]int32{"none": 0, "low": 1, "medium": 2, "high": 3, "urgent": 4}

// compileSearchOperators renders the operators as ANDed SQL over tasks (t, p, ps)
// or, when forPages is set, over pages (pg, p). Task-only operators are skipped for pages.
func compileSearchOperators(a *argBuffer, ops []SearchOperator, callerID uuid.UUID, now time.Time, forPages bool) (string, error) {
	var parts []string
	for _, op := range ops {
		if forPages && !pageOperators[op.Name] {
			continue
		}
		frag, err := compileSearchOperator(a, op, callerID, now, forPages)
		if err != nil {
			return "", err
		}
		if op.Negate {
			frag = "NOT (" + frag + ")"
		}
		parts = append(parts, "("+frag+")")
	}
	if len(parts) == 0 {
		return "", nil
	}
	return " AND " + strings.Join(parts, " AND "), nil
}

func usernames(values []string) (me bool, names []string) {
	for _, v := range values {
		v = strings.ToLower(strings.TrimPrefix(v, "@"))
		if v == "me" {
			me = true
			continue
		}
		names = append(names, v)
	}
	return me, names
}

// userMatch renders `col` matching @me and/or usernames.
func userMatch(a *argBuffer, col string, values []string, callerID uuid.UUID) string {
	me, names := usernames(values)
	var ors []string
	if me {
		ors = append(ors, col+" = "+a.push(callerID))
	}
	if len(names) > 0 {
		ors = append(ors, col+" IN (SELECT su.id FROM users su WHERE lower(su.username) = ANY("+a.push(names)+"::text[]))")
	}
	if len(ors) == 0 {
		return "FALSE"
	}
	return strings.Join(ors, " OR ")
}

func compileSearchOperator(a *argBuffer, op SearchOperator, callerID uuid.UUID, now time.Time, forPages bool) (string, error) {
	values := splitValues(op.Value)
	if len(values) == 0 {
		return "", fmt.Errorf("%s: missing value", op.Name)
	}
	switch op.Name {
	case "project":
		keys := make([]string, len(values))
		for i, v := range values {
			keys[i] = strings.ToUpper(v)
		}
		return "p.project_key = ANY(" + a.push(keys) + "::text[])", nil

	case "workspace":
		keys := make([]string, len(values))
		for i, v := range values {
			keys[i] = strings.ToUpper(v)
		}
		return "p.workspace_id IN (SELECT sw.id FROM workspaces sw WHERE upper(sw.workspace_key) = ANY(" + a.push(keys) + "::text[]))", nil

	case "state":
		var types, names []string
		for _, v := range values {
			if ts, ok := stateTypes[strings.ToLower(v)]; ok {
				types = append(types, ts...)
			} else {
				names = append(names, strings.ToLower(v))
			}
		}
		var ors []string
		if len(types) > 0 {
			ors = append(ors, "ps.state_type::text = ANY("+a.push(types)+"::text[])")
		}
		if len(names) > 0 {
			ors = append(ors, "lower(ps.name) = ANY("+a.push(names)+"::text[])")
		}
		return strings.Join(ors, " OR "), nil

	case "is":
		var ors []string
		for _, v := range values {
			switch strings.ToLower(v) {
			case "open", "closed":
				ors = append(ors, "ps.state_type::text = ANY("+a.push(stateTypes[strings.ToLower(v)])+"::text[])")
			case "subtask":
				ors = append(ors, "t.parent_task_id IS NOT NULL")
			case "parent":
				ors = append(ors, "EXISTS (SELECT 1 FROM tasks sk WHERE sk.parent_task_id = t.id AND sk.deleted_at IS NULL)")
			case "overdue":
				ors = append(ors, "(t.due_date < "+a.push(now.UTC())+" AND ps.state_type NOT IN ('completed', 'cancelled'))")
			default:
				return "", fmt.Errorf("is: unknown value %q (use open, closed, subtask, parent, overdue)", v)
			}
		}
		return strings.Join(ors, " OR "), nil

	case "has":
		var ors []string
		for _, v := range values {
			switch strings.ToLower(v) {
			case "attachment", "attachments":
				ors = append(ors, "EXISTS (SELECT 1 FROM attachments sa WHERE sa.entity_type = 'task' AND sa.entity_id = t.id) OR EXISTS (SELECT 1 FROM attachments sa JOIN comments sc ON sa.entity_type = 'comment' AND sa.entity_id = sc.id WHERE sc.task_id = t.id AND sc.deleted_at IS NULL)")
			case "comment", "comments":
				ors = append(ors, "EXISTS (SELECT 1 FROM comments sc WHERE sc.task_id = t.id AND sc.deleted_at IS NULL)")
			case "assignee", "assignees":
				ors = append(ors, "EXISTS (SELECT 1 FROM task_assignees ta WHERE ta.task_id = t.id)")
			case "label", "labels":
				ors = append(ors, "EXISTS (SELECT 1 FROM task_labels tl WHERE tl.task_id = t.id)")
			case "estimate":
				ors = append(ors, "t.estimate IS NOT NULL")
			case "due", "due_date":
				ors = append(ors, "t.due_date IS NOT NULL")
			default:
				return "", fmt.Errorf("has: unknown value %q (use attachment, comment, assignee, label, estimate, due)", v)
			}
		}
		return strings.Join(ors, " OR "), nil

	case "assignee":
		var ors []string
		var rest []string
		for _, v := range values {
			if strings.EqualFold(v, "none") {
				ors = append(ors, "NOT EXISTS (SELECT 1 FROM task_assignees ta WHERE ta.task_id = t.id)")
			} else {
				rest = append(rest, v)
			}
		}
		if len(rest) > 0 {
			ors = append(ors, "EXISTS (SELECT 1 FROM task_assignees ta WHERE ta.task_id = t.id AND ("+userMatch(a, "ta.user_id", rest, callerID)+"))")
		}
		return strings.Join(ors, " OR "), nil

	case "creator":
		col := "t.created_by"
		if forPages {
			col = "pg.created_by"
		}
		return userMatch(a, col, values, callerID), nil

	case "commenter":
		return "EXISTS (SELECT 1 FROM comments sc WHERE sc.task_id = t.id AND sc.deleted_at IS NULL AND (" + userMatch(a, "sc.created_by", values, callerID) + "))", nil

	case "label":
		names := make([]string, len(values))
		for i, v := range values {
			names[i] = strings.ToLower(v)
		}
		return "EXISTS (SELECT 1 FROM task_labels tl JOIN project_labels sl ON sl.id = tl.label_id WHERE tl.task_id = t.id AND lower(sl.name) = ANY(" + a.push(names) + "::text[]))", nil

	case "priority":
		nums := make([]int32, 0, len(values))
		for _, v := range values {
			if n, ok := priorityNames[strings.ToLower(v)]; ok {
				nums = append(nums, n)
				continue
			}
			n, err := strconv.Atoi(v)
			if err != nil || n < 0 || n > 4 {
				return "", fmt.Errorf("priority: unknown value %q (use urgent, high, medium, low, none or 0-4)", v)
			}
			nums = append(nums, int32(n))
		}
		return "t.priority = ANY(" + a.push(nums) + "::int[])", nil

	case "created", "updated":
		col := "t." + op.Name + "_at"
		if forPages {
			col = "pg." + op.Name + "_at"
		}
		return dateOperator(a, col, op.Value, now)
	}
	return "", fmt.Errorf("unknown operator %q", op.Name)
}

// dateOperator handles `>X`, `>=X`, `<X`, `<=X` and `X` (within that day or range).
func dateOperator(a *argBuffer, col, value string, now time.Time) (string, error) {
	cmp := ""
	for _, p := range []string{">=", "<=", ">", "<"} {
		if strings.HasPrefix(value, p) {
			cmp, value = p, value[len(p):]
			break
		}
	}
	anchor, err := resolveDateAnchor(value, now)
	if err != nil {
		return "", err
	}
	switch cmp {
	case ">":
		return col + " >= " + a.push(anchor.hi), nil
	case ">=":
		return col + " >= " + a.push(anchor.lo), nil
	case "<":
		return col + " < " + a.push(anchor.lo), nil
	case "<=":
		return col + " < " + a.push(anchor.hi), nil
	}
	return col + " >= " + a.push(anchor.lo) + " AND " + col + " < " + a.push(anchor.hi), nil
}
