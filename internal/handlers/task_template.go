package handlers

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"reflect"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/store"
	"bureaucat/internal/webhooks"
)

// TaskTemplateInfo is the template a task was created from and its answers.
type TaskTemplateInfo struct {
	// ID is null once the template is deleted; the fields then stay as they were.
	ID       *uuid.UUID      `json:"id"`
	Name     string          `json:"name"`
	Guidance string          `json:"guidance,omitempty"`
	Fields   []TemplateField `json:"fields"`
	Values   map[string]any  `json:"values"`
	HTML     string          `json:"html"`
}

// taskTemplate is a task's template data with the answers fitted to the current fields.
type taskTemplate struct {
	row       store.GetTaskTemplateDataRow
	name      string
	rawFields []byte
	fields    []TemplateField
	stored    map[string]any
	values    map[string]any
	names     map[string]string
}

// templateAnswers turns checked fields into typed values by key, leaving out unanswered ones.
func templateAnswers(fields []renderedField) map[string]any {
	out := map[string]any{}
	for _, f := range fields {
		switch {
		case len(f.values) == 0:
		case f.multi:
			out[f.key] = f.values
		case f.typ == FieldNumber:
			n, _ := parseFieldNumber(f.values[0])
			out[f.key] = n
		default:
			out[f.key] = f.values[0]
		}
	}
	return out
}

// fitAnswers adapts stored answers to fields that may have changed since. Picks no longer
// offered stay allowed on this task, and answers that don't fit a new type are dropped.
func fitAnswers(fields, saved []TemplateField, stored map[string]any) map[string]any {
	savedTypes := make(map[string]string, len(saved))
	for _, f := range saved {
		savedTypes[f.Key] = f.Type
	}
	out := map[string]any{}
	for i := range fields {
		f := &fields[i]
		v, ok := stored[f.Key]
		if !ok {
			continue
		}
		if savedTypes[f.Key] != f.Type {
			if _, problem := fieldValue(*f, v); problem == "" {
				out[f.Key] = v
			}
			continue
		}
		if f.Type != FieldSelect && f.Type != FieldUser {
			out[f.Key] = v
			continue
		}
		picks, isList := v.([]any)
		if !isList {
			picks = []any{v}
		}
		for _, p := range picks {
			if s, ok := p.(string); ok && !slices.Contains(f.Options, s) {
				f.Options = append(slices.Clone(f.Options), s)
			}
		}
		if !f.Multiple && len(picks) == 1 {
			out[f.Key] = picks[0]
		} else {
			out[f.Key] = picks
		}
	}
	return out
}

// loadTaskTemplate returns nil for a task that wasn't created from a template.
func loadTaskTemplate(ctx context.Context, q store.Querier, taskID uuid.UUID) (*taskTemplate, error) {
	row, err := q.GetTaskTemplateData(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if !row.TemplateName.Valid {
		return nil, nil
	}
	t := &taskTemplate{row: row, name: row.TemplateName.String, rawFields: row.TemplateFields}
	if row.CurrentName.Valid {
		t.name, t.rawFields = row.CurrentName.String, row.CurrentFields
	}

	t.fields = []TemplateField{}
	if err := json.Unmarshal(t.rawFields, &t.fields); err != nil {
		return nil, err
	}
	var saved []TemplateField
	if err := json.Unmarshal(row.TemplateFields, &saved); err != nil {
		return nil, err
	}
	if err := json.Unmarshal(row.TemplateValues, &t.stored); err != nil {
		return nil, err
	}

	if t.names, err = limitUserFields(ctx, q, row.ProjectID, t.fields); err != nil {
		return nil, err
	}
	t.values = fitAnswers(t.fields, saved, t.stored)
	for _, f := range t.fields {
		if f.Type != FieldUser {
			continue
		}
		for _, id := range f.Options {
			if t.names[id] != "" {
				continue
			}
			t.names[id] = "Former user"
			if uid, err := uuid.Parse(id); err == nil {
				if u, err := q.GetUserByID(ctx, uid); err == nil {
					t.names[id] = mentionName(u.FirstName, u.LastName, u.Username)
				}
			}
		}
	}
	return t, nil
}

func taskTemplateInfo(ctx context.Context, q store.Querier, taskID uuid.UUID) (*TaskTemplateInfo, error) {
	t, err := loadTaskTemplate(ctx, q, taskID)
	if t == nil || err != nil {
		return nil, err
	}
	return &TaskTemplateInfo{
		ID:       pgUUIDToUUIDPtr(t.row.TemplateID),
		Name:     t.name,
		Guidance: t.row.CurrentDescription.String,
		Fields:   t.fields,
		Values:   t.values,
		HTML:     t.row.TemplateHtml.String,
	}, nil
}

// answerChange is an edit of a task's template answers; from and to only hold the keys that changed.
type answerChange struct {
	from, to         map[string]any
	oldHTML, newHTML string
}

// updateTemplateAnswers merges changes into a task's answers, where null clears one, and saves them.
// It returns nil when nothing changed.
func updateTemplateAnswers(ctx context.Context, q store.Querier, taskID uuid.UUID, changes map[string]any) (*answerChange, error) {
	failed := echo.NewHTTPError(http.StatusInternalServerError, "failed to update template fields")
	t, err := loadTaskTemplate(ctx, q, taskID)
	if err != nil {
		log.Printf("tasks: failed to load template fields of task %s: %v", taskID, err)
		return nil, failed
	}
	if t == nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, "this task has no template fields")
	}

	for k, v := range changes {
		t.values[k] = v
	}
	checked, err := checkTemplateValues(t.fields, t.values)
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	valuesJSON, err := json.Marshal(templateAnswers(checked))
	if err != nil {
		return nil, failed
	}
	// Decoded again so the values compare equal to stored ones.
	var next map[string]any
	if err := json.Unmarshal(valuesJSON, &next); err != nil {
		return nil, failed
	}

	from, to := map[string]any{}, map[string]any{}
	for k, v := range t.stored {
		if !reflect.DeepEqual(v, next[k]) {
			from[k], to[k] = v, next[k]
		}
	}
	for k, v := range next {
		if _, ok := t.stored[k]; !ok {
			from[k], to[k] = nil, v
		}
	}
	if len(to) == 0 {
		return nil, nil
	}

	rendered := renderTemplateFields(checked, t.names)
	if err := q.SetTaskTemplate(ctx, store.SetTaskTemplateParams{
		ID:             taskID,
		TemplateID:     t.row.TemplateID,
		TemplateName:   pgtype.Text{String: t.name, Valid: true},
		TemplateFields: t.rawFields,
		TemplateValues: valuesJSON,
		TemplateHtml:   pgtype.Text{String: rendered, Valid: true},
	}); err != nil {
		log.Printf("tasks: failed to save template fields of task %s: %v", taskID, err)
		return nil, failed
	}
	return &answerChange{
		from:    webhooks.TemplateValues(ctx, q, t.row.TemplateFields, from),
		to:      webhooks.TemplateValues(ctx, q, t.rawFields, to),
		oldHTML: t.row.TemplateHtml.String,
		newHTML: rendered,
	}, nil
}
