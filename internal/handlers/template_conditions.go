package handlers

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

const (
	CondIs          = "is"
	CondIsNot       = "is_not"
	CondContains    = "contains"
	CondNotContains = "not_contains"
	CondGt          = "gt"
	CondGte         = "gte"
	CondLt          = "lt"
	CondLte         = "lte"
	CondFilled      = "filled"
	CondEmpty       = "empty"
)

var conditionOps = map[string][]string{
	FieldText:     {CondIs, CondIsNot, CondContains, CondNotContains, CondFilled, CondEmpty},
	FieldTextarea: {CondIs, CondIsNot, CondContains, CondNotContains, CondFilled, CondEmpty},
	FieldNumber:   {CondIs, CondIsNot, CondGt, CondGte, CondLt, CondLte, CondFilled, CondEmpty},
	FieldSelect:   {CondIs, CondIsNot, CondFilled, CondEmpty},
	FieldUser:     {CondIs, CondIsNot, CondFilled, CondEmpty},
}

// FieldCondition shows a field only when an earlier field's answer matches.
// Values holds the options for a select or user field, one value otherwise, none for filled/empty.
type FieldCondition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values,omitempty"`
}

// normalizeCondition validates a condition against the fields before its own,
// which also rules out cycles.
func normalizeCondition(c FieldCondition, earlier []TemplateField) (*FieldCondition, error) {
	c.Field = strings.TrimSpace(c.Field)
	i := slices.IndexFunc(earlier, func(f TemplateField) bool { return f.Key == c.Field })
	if i < 0 {
		return nil, fmt.Errorf("show_if must refer to a field above it, got %q", c.Field)
	}
	src := earlier[i]
	if !slices.Contains(conditionOps[src.Type], c.Op) {
		return nil, fmt.Errorf("show_if op for a %s field must be one of %s", src.Type, strings.Join(conditionOps[src.Type], ", "))
	}
	if c.Op == CondFilled || c.Op == CondEmpty {
		c.Values = nil
		return &c, nil
	}

	values := make([]string, 0, len(c.Values))
	for _, v := range c.Values {
		v = strings.TrimSpace(v)
		if src.Type == FieldText {
			v = strings.Join(strings.Fields(v), " ")
		}
		if id, err := uuid.Parse(v); err == nil && src.Type == FieldUser {
			v = id.String()
		}
		if v != "" && !slices.Contains(values, v) {
			values = append(values, v)
		}
	}
	if src.Type == FieldSelect || src.Type == FieldUser {
		if len(values) == 0 {
			return nil, fmt.Errorf("show_if needs at least one option of %q", src.Label)
		}
		for _, v := range values {
			if !slices.Contains(src.Options, v) {
				return nil, fmt.Errorf("show_if value %q is not an option of %q", v, src.Label)
			}
		}
		c.Values = values
		return &c, nil
	}

	if len(values) != 1 {
		return nil, fmt.Errorf("show_if on %q needs exactly one value", src.Label)
	}
	if len(values[0]) > maxFieldValueLen {
		return nil, fmt.Errorf("show_if value must be at most %d characters", maxFieldValueLen)
	}
	if src.Type == FieldNumber {
		n, err := parseFieldNumber(values[0])
		if err != nil {
			return nil, fmt.Errorf("show_if value for %q must be a number", src.Label)
		}
		values[0] = strconv.FormatFloat(n, 'f', -1, 64)
	}
	c.Values = values
	return &c, nil
}

// matches evaluates the condition against the answers of visible fields.
// A hidden field has no entry and never matches; an unanswered one only matches empty.
func (c FieldCondition) matches(answers map[string][]string, types map[string]string) bool {
	answer, visible := answers[c.Field]
	if !visible {
		return false
	}
	if len(answer) == 0 || c.Op == CondEmpty {
		return len(answer) == 0 && c.Op == CondEmpty
	}
	if c.Op == CondFilled {
		return true
	}
	if len(c.Values) == 0 {
		return false
	}

	switch types[c.Field] {
	case FieldSelect, FieldUser:
		hit := slices.ContainsFunc(answer, func(a string) bool { return slices.Contains(c.Values, a) })
		return hit == (c.Op == CondIs)
	case FieldNumber:
		got, err1 := strconv.ParseFloat(answer[0], 64)
		want, err2 := strconv.ParseFloat(c.Values[0], 64)
		if err1 != nil || err2 != nil {
			return false
		}
		switch c.Op {
		case CondIs:
			return got == want
		case CondIsNot:
			return got != want
		case CondGt:
			return got > want
		case CondGte:
			return got >= want
		case CondLt:
			return got < want
		case CondLte:
			return got <= want
		}
	case FieldText, FieldTextarea:
		got, want := strings.ToLower(answer[0]), strings.ToLower(c.Values[0])
		switch c.Op {
		case CondIs:
			return got == want
		case CondIsNot:
			return got != want
		case CondContains:
			return strings.Contains(got, want)
		case CondNotContains:
			return !strings.Contains(got, want)
		}
	}
	return false
}
