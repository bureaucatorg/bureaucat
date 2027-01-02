package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

// SharedFieldDefinition is the part of a template field that a workspace can share.
type SharedFieldDefinition struct {
	Label       string `json:"label"`
	Type        string `json:"type"`
	Description string `json:"description,omitempty"`
	Required    bool   `json:"required"`
	// Options are the choices of a select, or the user IDs a user field offers.
	Options  []string `json:"options,omitempty"`
	Multiple bool     `json:"multiple,omitempty"`
	Min      *float64 `json:"min,omitempty"`
	Max      *float64 `json:"max,omitempty"`
}

// SharedFieldResponse is a workspace shared field and how many templates use it.
type SharedFieldResponse struct {
	ID uuid.UUID `json:"id"`
	SharedFieldDefinition
	TemplateCount int64     `json:"template_count"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (d SharedFieldDefinition) applyTo(f *TemplateField) {
	f.Label, f.Type, f.Description, f.Required = d.Label, d.Type, d.Description, d.Required
	f.Options, f.Multiple, f.Min, f.Max = d.Options, d.Multiple, d.Min, d.Max
}

func normalizeSharedField(d SharedFieldDefinition) (SharedFieldDefinition, error) {
	f := TemplateField{Key: "shared"}
	d.applyTo(&f)
	out, err := normalizeTemplateFields([]TemplateField{f})
	if err != nil {
		return d, err
	}
	f = out[0]
	return SharedFieldDefinition{
		Label: f.Label, Type: f.Type, Description: f.Description, Required: f.Required,
		Options: f.Options, Multiple: f.Multiple, Min: f.Min, Max: f.Max,
	}, nil
}

// applySharedField copies a definition onto the fields linked to it and validates the
// result, so a change that breaks a condition depending on the field is refused.
func applySharedField(fields []TemplateField, id uuid.UUID, d SharedFieldDefinition) ([]TemplateField, error) {
	out := make([]TemplateField, len(fields))
	for i, f := range fields {
		if f.SharedFieldID != nil && *f.SharedFieldID == id {
			d.applyTo(&f)
		}
		out[i] = f
	}
	return normalizeTemplateFields(out)
}

// unlinkSharedFields turns linked fields into normal ones, all of them when id is nil.
func unlinkSharedFields(fields []TemplateField, id *uuid.UUID) (changed bool) {
	for i, f := range fields {
		if f.SharedFieldID != nil && (id == nil || *f.SharedFieldID == *id) {
			fields[i].SharedFieldID = nil
			changed = true
		}
	}
	return changed
}

func saveTemplateFields(ctx context.Context, q store.Querier, templateID uuid.UUID, fields []TemplateField) error {
	b, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	return q.SetTaskTemplateFields(ctx, store.SetTaskTemplateFieldsParams{ID: templateID, Fields: b})
}

// prepareTemplateFields validates a template's fields, taking linked ones from their
// current shared definition. Run it in the transaction that saves the template: the
// locks it takes keep a shared field edit or a project move from slipping in between.
func prepareTemplateFields(ctx context.Context, q store.Querier, projectID uuid.UUID, fields []TemplateField) ([]TemplateField, error) {
	var ids []uuid.UUID
	for _, f := range fields {
		if f.SharedFieldID != nil {
			ids = append(ids, *f.SharedFieldID)
		}
	}
	if len(ids) > 0 {
		workspaceID, err := q.HoldProjectWorkspace(ctx, projectID)
		if err != nil {
			return nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to load project")
		}
		rows, err := q.HoldSharedFields(ctx, store.HoldSharedFieldsParams{WorkspaceID: workspaceID, Ids: ids})
		if err != nil {
			return nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to load shared fields")
		}
		defs := make(map[uuid.UUID]SharedFieldDefinition, len(rows))
		for _, r := range rows {
			var d SharedFieldDefinition
			if err := json.Unmarshal(r.Definition, &d); err != nil {
				return nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to read shared field")
			}
			defs[r.ID] = d
		}
		for i, f := range fields {
			if f.SharedFieldID == nil {
				continue
			}
			d, ok := defs[*f.SharedFieldID]
			if !ok {
				return nil, echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("field %q: shared field %s is not in this project's workspace", f.Label, *f.SharedFieldID))
			}
			d.applyTo(&fields[i])
		}
	}

	out, err := normalizeTemplateFields(fields)
	if err != nil {
		return nil, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if err := checkFieldUsers(ctx, q, projectID, out); err != nil {
		return nil, err
	}
	return out, nil
}

func contextWorkspaceID(c *echo.Context) (uuid.UUID, error) {
	id, err := uuid.Parse(c.Request().Header.Get(auth.HeaderWorkspaceID))
	if err != nil {
		return uuid.Nil, echo.NewHTTPError(http.StatusInternalServerError, "invalid workspace ID in context")
	}
	return id, nil
}

// bindSharedField reads and validates a definition, returning it with its stored form.
func (h *WorkspaceHandler) bindSharedField(c *echo.Context, workspaceID uuid.UUID) (SharedFieldDefinition, []byte, error) {
	var d SharedFieldDefinition
	if err := c.Bind(&d); err != nil {
		return d, nil, echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	d, err := normalizeSharedField(d)
	if err != nil {
		return d, nil, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if d.Type == FieldUser {
		members, err := h.store.ListWorkspaceMembers(c.Request().Context(), store.ListWorkspaceMembersParams{WorkspaceID: workspaceID})
		if err != nil {
			return d, nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to load workspace members")
		}
		ids := make(map[string]bool, len(members))
		for _, m := range members {
			ids[m.UserID.String()] = true
		}
		for _, id := range d.Options {
			if !ids[id] {
				return d, nil, echo.NewHTTPError(http.StatusBadRequest, fmt.Sprintf("user %s is not a workspace member", id))
			}
		}
	}
	b, err := json.Marshal(d)
	if err != nil {
		return d, nil, echo.NewHTTPError(http.StatusInternalServerError, "failed to encode shared field")
	}
	return d, b, nil
}

func sharedFieldResponse(f store.WorkspaceSharedField, templateCount int64) SharedFieldResponse {
	resp := SharedFieldResponse{
		ID: f.ID, TemplateCount: templateCount,
		CreatedAt: f.CreatedAt.Time, UpdatedAt: f.UpdatedAt.Time,
	}
	_ = json.Unmarshal(f.Definition, &resp.SharedFieldDefinition)
	return resp
}

// ListSharedFields returns the workspace's shared template fields.
//
//	@Summary		List shared fields
//	@Description	Template fields that the workspace's projects can link to, sorted by label.
//	@Tags			Shared Fields
//	@Produce		json
//	@Param			workspaceKey	path		string	true	"Workspace key"
//	@Success		200				{array}		SharedFieldResponse
//	@Failure		500				{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/workspaces/{workspaceKey}/shared_fields [get]
func (h *WorkspaceHandler) ListSharedFields(c *echo.Context) error {
	workspaceID, err := contextWorkspaceID(c)
	if err != nil {
		return err
	}
	rows, err := h.store.ListSharedFields(c.Request().Context(), workspaceID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list shared fields")
	}
	resp := make([]SharedFieldResponse, len(rows))
	for i, r := range rows {
		resp[i] = sharedFieldResponse(store.WorkspaceSharedField{
			ID: r.ID, WorkspaceID: r.WorkspaceID, Definition: r.Definition, CreatedAt: r.CreatedAt, UpdatedAt: r.UpdatedAt,
		}, r.TemplateCount)
	}
	return c.JSON(http.StatusOK, resp)
}

// CreateSharedField adds a shared template field.
//
//	@Summary		Create shared field
//	@Description	Requires workspace admin role. Labels are unique in a workspace.
//	@Tags			Shared Fields
//	@Accept			json
//	@Produce		json
//	@Param			workspaceKey	path		string					true	"Workspace key"
//	@Param			body			body		SharedFieldDefinition	true	"Field definition"
//	@Success		201				{object}	SharedFieldResponse
//	@Failure		400				{object}	ErrorResponse
//	@Failure		409				{object}	ErrorResponse
//	@Failure		500				{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/workspaces/{workspaceKey}/shared_fields [post]
func (h *WorkspaceHandler) CreateSharedField(c *echo.Context) error {
	workspaceID, err := contextWorkspaceID(c)
	if err != nil {
		return err
	}
	_, definition, err := h.bindSharedField(c, workspaceID)
	if err != nil {
		return err
	}
	f, err := h.store.CreateSharedField(c.Request().Context(), store.CreateSharedFieldParams{WorkspaceID: workspaceID, Definition: definition})
	if isUniqueViolation(err) {
		return echo.NewHTTPError(http.StatusConflict, "a shared field with this label already exists")
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to create shared field")
	}
	return c.JSON(http.StatusCreated, sharedFieldResponse(f, 0))
}

// lockSharedField loads the field in the URL for a change, holding off others.
func lockSharedField(c *echo.Context, q store.Querier, workspaceID uuid.UUID) (store.WorkspaceSharedField, error) {
	id, err := uuid.Parse(c.Param("fieldId"))
	if err != nil {
		return store.WorkspaceSharedField{}, echo.NewHTTPError(http.StatusBadRequest, "invalid shared field ID")
	}
	f, err := q.LockSharedField(c.Request().Context(), store.LockSharedFieldParams{ID: id, WorkspaceID: workspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return f, echo.NewHTTPError(http.StatusNotFound, "shared field not found")
	}
	if err != nil {
		return f, echo.NewHTTPError(http.StatusInternalServerError, "failed to load shared field")
	}
	return f, nil
}

// UpdateSharedField replaces a shared field's definition, in every linked template too.
//
//	@Summary		Update shared field
//	@Description	Replaces the definition and updates every template linked to it. Refused with 409 when a template's condition depends on something the change removes. Requires workspace admin role.
//	@Tags			Shared Fields
//	@Accept			json
//	@Produce		json
//	@Param			workspaceKey	path		string					true	"Workspace key"
//	@Param			fieldId			path		string					true	"Shared field ID"
//	@Param			body			body		SharedFieldDefinition	true	"Field definition"
//	@Success		200				{object}	SharedFieldResponse
//	@Failure		400				{object}	ErrorResponse
//	@Failure		404				{object}	ErrorResponse
//	@Failure		409				{object}	ErrorResponse
//	@Failure		500				{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/workspaces/{workspaceKey}/shared_fields/{fieldId} [put]
func (h *WorkspaceHandler) UpdateSharedField(c *echo.Context) error {
	workspaceID, err := contextWorkspaceID(c)
	if err != nil {
		return err
	}
	d, definition, err := h.bindSharedField(c, workspaceID)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	failed := echo.NewHTTPError(http.StatusInternalServerError, "failed to update shared field")
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return failed
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	existing, err := lockSharedField(c, q, workspaceID)
	if err != nil {
		return err
	}
	updated, err := q.UpdateSharedField(ctx, store.UpdateSharedFieldParams{ID: existing.ID, Definition: definition})
	if isUniqueViolation(err) {
		return echo.NewHTTPError(http.StatusConflict, "a shared field with this label already exists")
	}
	if err != nil {
		return failed
	}

	templates, err := q.LockTemplatesWithSharedField(ctx, existing.ID.String())
	if err != nil {
		return failed
	}
	var conflicts []string
	var count int64
	for _, t := range templates {
		var fields []TemplateField
		if err := json.Unmarshal(t.Fields, &fields); err != nil {
			return failed
		}
		next, err := applySharedField(fields, existing.ID, d)
		if err != nil && !t.ProjectDeleted {
			conflicts = append(conflicts, fmt.Sprintf("%s / %s (%s)", t.ProjectKey, t.Name, err))
			continue
		}
		if err != nil {
			// Nobody can fix a deleted project's template, so it keeps the old field unlinked.
			unlinkSharedFields(fields, &existing.ID)
			next = fields
		}
		if err := saveTemplateFields(ctx, q, t.ID, next); err != nil {
			return failed
		}
		if !t.ProjectDeleted {
			count++
		}
	}
	if len(conflicts) > 0 {
		return echo.NewHTTPError(http.StatusConflict, "this change breaks conditions in these templates, update them first: "+strings.Join(conflicts, "; "))
	}
	if err := tx.Commit(ctx); err != nil {
		return failed
	}
	return c.JSON(http.StatusOK, sharedFieldResponse(updated, count))
}

// DeleteSharedField deletes a shared field; linked templates keep it as a normal field.
//
//	@Summary		Delete shared field
//	@Description	Linked templates keep their copy as a normal field. Requires workspace admin role.
//	@Tags			Shared Fields
//	@Produce		json
//	@Param			workspaceKey	path		string	true	"Workspace key"
//	@Param			fieldId			path		string	true	"Shared field ID"
//	@Success		200				{object}	MessageResponse
//	@Failure		404				{object}	ErrorResponse
//	@Failure		500				{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/workspaces/{workspaceKey}/shared_fields/{fieldId} [delete]
func (h *WorkspaceHandler) DeleteSharedField(c *echo.Context) error {
	workspaceID, err := contextWorkspaceID(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	failed := echo.NewHTTPError(http.StatusInternalServerError, "failed to delete shared field")
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return failed
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	existing, err := lockSharedField(c, q, workspaceID)
	if err != nil {
		return err
	}
	templates, err := q.LockTemplatesWithSharedField(ctx, existing.ID.String())
	if err != nil {
		return failed
	}
	for _, t := range templates {
		var fields []TemplateField
		if err := json.Unmarshal(t.Fields, &fields); err != nil {
			return failed
		}
		unlinkSharedFields(fields, &existing.ID)
		if err := saveTemplateFields(ctx, q, t.ID, fields); err != nil {
			return failed
		}
	}
	if err := q.DeleteSharedField(ctx, existing.ID); err != nil {
		return failed
	}
	if err := tx.Commit(ctx); err != nil {
		return failed
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "shared field deleted"})
}

// unlinkProjectTemplates turns a project's linked fields into normal ones, for a
// project leaving the workspace that owns them.
func unlinkProjectTemplates(ctx context.Context, q store.Querier, projectID uuid.UUID) error {
	templates, err := q.LockProjectTemplates(ctx, projectID)
	if err != nil {
		return err
	}
	for _, t := range templates {
		var fields []TemplateField
		if err := json.Unmarshal(t.Fields, &fields); err != nil {
			return err
		}
		if !unlinkSharedFields(fields, nil) {
			continue
		}
		if err := saveTemplateFields(ctx, q, t.ID, fields); err != nil {
			return err
		}
	}
	return nil
}
