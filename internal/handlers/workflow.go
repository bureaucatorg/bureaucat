package handlers

import (
	"errors"
	"log"
	"net/http"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"
	"bureaucat/internal/store"
	"bureaucat/internal/workflow"
)

// WorkflowStateConfig is a state's node in the workflow graph.
type WorkflowStateConfig struct {
	StateID         uuid.UUID   `json:"state_id"`
	IsEntry         bool        `json:"is_entry"`
	PosX            float64     `json:"pos_x"`
	PosY            float64     `json:"pos_y"`
	AddAssignees    []uuid.UUID `json:"add_assignees"`
	RemoveAssignees []uuid.UUID `json:"remove_assignees"`
}

// WorkflowTransitionConfig is an allowed transition and who may make it. An
// automatic one is never made by hand: it fires once RequiredStateIDs are all visited.
// FromAny (FromStateID null) applies from every state without its own transition to ToStateID.
type WorkflowTransitionConfig struct {
	FromStateID      *uuid.UUID  `json:"from_state_id"`
	FromAny          bool        `json:"from_any"`
	ToStateID        uuid.UUID   `json:"to_state_id"`
	AllowAssignees   bool        `json:"allow_assignees"`
	AllowCreator     bool        `json:"allow_creator"`
	MoverIDs         []uuid.UUID `json:"mover_ids"`
	IsAuto           bool        `json:"is_auto"`
	RequiredStateIDs []uuid.UUID `json:"required_state_ids"`
}

// WorkflowResponse is a project's workflow configuration.
type WorkflowResponse struct {
	Configured  bool                       `json:"configured"`
	Enabled     bool                       `json:"enabled"`
	States      []WorkflowStateConfig      `json:"states"`
	Transitions []WorkflowTransitionConfig `json:"transitions"`
}

// SaveWorkflowRequest replaces a project's workflow graph.
type SaveWorkflowRequest struct {
	States      []WorkflowStateConfig      `json:"states"`
	Transitions []WorkflowTransitionConfig `json:"transitions"`
}

// SetWorkflowEnabledRequest toggles workflow enforcement.
type SetWorkflowEnabledRequest struct {
	Enabled bool `json:"enabled"`
}

// GetWorkflow returns the project's workflow configuration.
//
//	@Summary		Get workflow
//	@Description	Get the project's workflow states, transitions and rules.
//	@Tags			Workflow
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Success		200			{object}	WorkflowResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/workflow [get]
func (h *TaskHandler) GetWorkflow(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	resp, err := h.loadWorkflow(c, projectID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load workflow")
	}
	return c.JSON(http.StatusOK, resp)
}

func (h *TaskHandler) loadWorkflow(c *echo.Context, projectID uuid.UUID) (WorkflowResponse, error) {
	ctx := c.Request().Context()
	resp := WorkflowResponse{
		States:      []WorkflowStateConfig{},
		Transitions: []WorkflowTransitionConfig{},
	}

	wf, err := h.store.GetProjectWorkflow(ctx, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return resp, nil
	}
	if err != nil {
		return resp, err
	}
	resp.Configured = true
	resp.Enabled = wf.Enabled

	states, err := h.store.ListWorkflowStates(ctx, projectID)
	if err != nil {
		return resp, err
	}
	actions, err := h.store.ListWorkflowStateActions(ctx, projectID)
	if err != nil {
		return resp, err
	}
	stateIdx := map[uuid.UUID]int{}
	for _, s := range states {
		stateIdx[s.StateID] = len(resp.States)
		resp.States = append(resp.States, WorkflowStateConfig{
			StateID: s.StateID, IsEntry: s.IsEntry, PosX: s.PosX, PosY: s.PosY,
			AddAssignees: []uuid.UUID{}, RemoveAssignees: []uuid.UUID{},
		})
	}
	for _, a := range actions {
		i, ok := stateIdx[a.StateID]
		if !ok {
			continue
		}
		if a.Action == workflow.ActionAddAssignee {
			resp.States[i].AddAssignees = append(resp.States[i].AddAssignees, a.UserID)
		} else {
			resp.States[i].RemoveAssignees = append(resp.States[i].RemoveAssignees, a.UserID)
		}
	}

	transitions, err := h.store.ListWorkflowTransitions(ctx, projectID)
	if err != nil {
		return resp, err
	}
	movers, err := h.store.ListWorkflowTransitionMovers(ctx, projectID)
	if err != nil {
		return resp, err
	}
	requirements, err := h.store.ListWorkflowTransitionRequirements(ctx, projectID)
	if err != nil {
		return resp, err
	}
	trIdx := map[uuid.UUID]int{}
	for _, t := range transitions {
		trIdx[t.ID] = len(resp.Transitions)
		resp.Transitions = append(resp.Transitions, WorkflowTransitionConfig{
			FromStateID: pgUUIDToUUIDPtr(t.FromStateID), FromAny: !t.FromStateID.Valid, ToStateID: t.ToStateID,
			AllowAssignees: t.AllowAssignees, AllowCreator: t.AllowCreator,
			MoverIDs: []uuid.UUID{}, IsAuto: t.IsAuto, RequiredStateIDs: []uuid.UUID{},
		})
	}
	for _, m := range movers {
		if i, ok := trIdx[m.TransitionID]; ok {
			resp.Transitions[i].MoverIDs = append(resp.Transitions[i].MoverIDs, m.UserID)
		}
	}
	for _, r := range requirements {
		if i, ok := trIdx[r.TransitionID]; ok {
			resp.Transitions[i].RequiredStateIDs = append(resp.Transitions[i].RequiredStateIDs, r.StateID)
		}
	}
	return resp, nil
}

// SaveWorkflow replaces the project's workflow graph atomically.
//
//	@Summary		Save workflow
//	@Description	Replace the project's workflow states, transitions and rules. Enforcement is unchanged.
//	@Tags			Workflow
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Project key"
//	@Param			body		body		SaveWorkflowRequest	true	"Workflow graph"
//	@Success		200			{object}	WorkflowResponse
//	@Failure		400			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/workflow [put]
func (h *TaskHandler) SaveWorkflow(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	var req SaveWorkflowRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	ctx := c.Request().Context()

	projectStates, err := h.store.ListProjectStates(ctx, projectID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load states")
	}
	validStates := map[uuid.UUID]bool{}
	for _, s := range projectStates {
		validStates[s.ID] = true
	}
	members, err := h.store.ListProjectMembers(ctx, projectID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load members")
	}
	validUsers := map[uuid.UUID]bool{}
	for _, m := range members {
		validUsers[m.UserID] = true
	}
	usersValid := func(ids []uuid.UUID) bool {
		for _, id := range ids {
			if !validUsers[id] {
				return false
			}
		}
		return true
	}

	hasEntry := false
	seenStates := map[uuid.UUID]bool{}
	for _, s := range req.States {
		if !validStates[s.StateID] || seenStates[s.StateID] {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid or duplicate state in workflow")
		}
		seenStates[s.StateID] = true
		if !usersValid(s.AddAssignees) || !usersValid(s.RemoveAssignees) {
			return echo.NewHTTPError(http.StatusBadRequest, "on-enter actions may only reference project members")
		}
		hasEntry = hasEntry || s.IsEntry
	}
	if !hasEntry {
		return echo.NewHTTPError(http.StatusBadRequest, "mark at least one state as an entry state")
	}
	seenEdges := map[[2]uuid.UUID]bool{}
	for _, t := range req.Transitions {
		if t.FromAny == (t.FromStateID != nil) {
			return echo.NewHTTPError(http.StatusBadRequest, "a transition needs either from_state_id or from_any")
		}
		key := [2]uuid.UUID{uuid.Nil, t.ToStateID}
		if !t.FromAny {
			key[0] = *t.FromStateID
		}
		if key[0] == t.ToStateID || (!t.FromAny && !seenStates[key[0]]) || !seenStates[t.ToStateID] || seenEdges[key] {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid or duplicate transition in workflow")
		}
		seenEdges[key] = true
		if !usersValid(t.MoverIDs) {
			return echo.NewHTTPError(http.StatusBadRequest, "transition movers must be project members")
		}
	}
	if msg := validateAutoTransitions(req.Transitions, seenStates); msg != "" {
		return echo.NewHTTPError(http.StatusBadRequest, msg)
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save workflow")
	}
	defer tx.Rollback(ctx)
	if err := saveWorkflowTx(c, store.New(tx), projectID, req); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save workflow")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save workflow")
	}
	h.catchUpAutoTransitions(c, projectID)

	resp, err := h.loadWorkflow(c, projectID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load workflow")
	}
	return c.JSON(http.StatusOK, resp)
}

// validateAutoTransitions returns why the automatic transitions are invalid, or "".
func validateAutoTransitions(transitions []WorkflowTransitionConfig, inWorkflow map[uuid.UUID]bool) string {
	autoFrom := map[uuid.UUID]bool{}
	for _, t := range transitions {
		if !t.IsAuto {
			if len(t.RequiredStateIDs) > 0 {
				return "only automatic transitions can have required states"
			}
			continue
		}
		if t.FromStateID == nil {
			return "a transition from any state cannot be automatic"
		}
		if autoFrom[*t.FromStateID] {
			return "a state can have only one automatic transition"
		}
		autoFrom[*t.FromStateID] = true
		if len(t.MoverIDs) > 0 || t.AllowAssignees || t.AllowCreator {
			return "automatic transitions cannot be limited to movers"
		}
		if len(t.RequiredStateIDs) == 0 {
			return "automatic transitions need at least one required state"
		}
		for i, id := range t.RequiredStateIDs {
			if !inWorkflow[id] || slices.Contains(t.RequiredStateIDs[:i], id) {
				return "required states must be distinct states in the workflow"
			}
		}
	}
	return ""
}

func saveWorkflowTx(c *echo.Context, q *store.Queries, projectID uuid.UUID, req SaveWorkflowRequest) error {
	ctx := c.Request().Context()
	if err := q.UpsertProjectWorkflow(ctx, projectID); err != nil {
		return err
	}
	if err := q.DeleteWorkflowTransitions(ctx, projectID); err != nil {
		return err
	}
	if err := q.DeleteWorkflowStates(ctx, projectID); err != nil {
		return err
	}
	for _, s := range req.States {
		if err := q.CreateWorkflowState(ctx, store.CreateWorkflowStateParams{
			StateID: s.StateID, ProjectID: projectID, IsEntry: s.IsEntry, PosX: s.PosX, PosY: s.PosY,
		}); err != nil {
			return err
		}
		for action, ids := range map[string][]uuid.UUID{
			workflow.ActionAddAssignee:    s.AddAssignees,
			workflow.ActionRemoveAssignee: s.RemoveAssignees,
		} {
			for _, id := range ids {
				if err := q.AddWorkflowStateAction(ctx, store.AddWorkflowStateActionParams{StateID: s.StateID, Action: action, UserID: id}); err != nil {
					return err
				}
			}
		}
	}
	for _, t := range req.Transitions {
		var from pgtype.UUID
		if t.FromStateID != nil {
			from = pgtype.UUID{Bytes: *t.FromStateID, Valid: true}
		}
		id, err := q.CreateWorkflowTransition(ctx, store.CreateWorkflowTransitionParams{
			ProjectID: projectID, FromStateID: from, ToStateID: t.ToStateID,
			AllowAssignees: t.AllowAssignees, AllowCreator: t.AllowCreator, IsAuto: t.IsAuto,
		})
		if err != nil {
			return err
		}
		for _, uid := range t.MoverIDs {
			if err := q.AddWorkflowTransitionMover(ctx, store.AddWorkflowTransitionMoverParams{TransitionID: id, UserID: uid}); err != nil {
				return err
			}
		}
		for _, sid := range t.RequiredStateIDs {
			if err := q.AddWorkflowTransitionRequirement(ctx, store.AddWorkflowTransitionRequirementParams{TransitionID: id, StateID: sid}); err != nil {
				return err
			}
		}
	}
	return nil
}

// SetWorkflowEnabled switches workflow enforcement on or off, keeping the configuration.
//
//	@Summary		Toggle workflow
//	@Description	Enable or disable workflow enforcement. A workflow must be saved before it can be enabled.
//	@Tags			Workflow
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string						true	"Project key"
//	@Param			body		body		SetWorkflowEnabledRequest	true	"Enabled flag"
//	@Success		200			{object}	WorkflowResponse
//	@Failure		400			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/workflow/enabled [put]
func (h *TaskHandler) SetWorkflowEnabled(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	var req SetWorkflowEnabledRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	rows, err := h.store.SetProjectWorkflowEnabled(c.Request().Context(), store.SetProjectWorkflowEnabledParams{
		ProjectID: projectID, Enabled: req.Enabled,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update workflow")
	}
	if rows == 0 && req.Enabled {
		return echo.NewHTTPError(http.StatusBadRequest, "save a workflow before enabling it")
	}
	if req.Enabled {
		h.catchUpAutoTransitions(c, projectID)
	}
	resp, err := h.loadWorkflow(c, projectID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load workflow")
	}
	return c.JSON(http.StatusOK, resp)
}

// catchUpAutoTransitions advances tasks already parked in a state whose automatic
// transition is now satisfied (e.g. the edge was added after they arrived), silently.
func (h *TaskHandler) catchUpAutoTransitions(c *echo.Context, projectID uuid.UUID) {
	actorID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return
	}
	ctx := activity.WithoutNotifications(c.Request().Context())
	tasks, err := h.store.ListTasksInAutoTransitionStates(ctx, projectID)
	if err != nil {
		log.Printf("workflow: failed to list tasks for auto transitions in project %s: %v", projectID, err)
		return
	}
	projectKey := c.Request().Header.Get(auth.HeaderProjectKey)
	for _, t := range tasks {
		h.applyWorkflowAutoAdvance(ctx, requestBaseURL(c), projectID, projectKey, t.ID, int(t.TaskNumber), t.Title, t.StateID, actorID)
	}
}
