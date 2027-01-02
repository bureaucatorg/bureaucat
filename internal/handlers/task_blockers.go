package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

const (
	blockerRelationBlockedBy = "blocked_by"
	blockerRelationBlocking  = "blocking"
)

// TaskBlockersResponse lists both sides of a task's blocker links, shaped like
// subtasks. Linked tasks in projects the caller can't open are only counted.
type TaskBlockersResponse struct {
	BlockedBy       []SubtaskResponse `json:"blocked_by"`
	Blocking        []SubtaskResponse `json:"blocking"`
	BlockedByHidden int               `json:"blocked_by_hidden"`
	BlockingHidden  int               `json:"blocking_hidden"`
}

// AddTaskBlockersRequest links existing tasks to this task. Relation is
// "blocked_by" (they block this task) or "blocking" (this task blocks them).
type AddTaskBlockersRequest struct {
	TaskIDs  []string `json:"task_ids"`
	Relation string   `json:"relation"`
}

func (h *TaskHandler) taskFromPath(c *echo.Context) (store.GetTaskByProjectAndNumberRow, error) {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return store.GetTaskByProjectAndNumberRow{}, echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	taskNum, err := strconv.Atoi(c.Param("taskNum"))
	if err != nil {
		return store.GetTaskByProjectAndNumberRow{}, echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}
	task, err := h.store.GetTaskByProjectAndNumber(c.Request().Context(), store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return store.GetTaskByProjectAndNumberRow{}, echo.NewHTTPError(http.StatusNotFound, "task not found")
	}
	return task, nil
}

// ListTaskBlockers returns both sides of a task's blocker links.
//
//	@Summary		List task blockers
//	@Tags			Task Blockers
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Success		200			{object}	TaskBlockersResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/blockers [get]
func (h *TaskHandler) ListTaskBlockers(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}

	viewerID, viewerIsAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	rows, err := h.store.ListTaskBlockerLinks(ctx, store.ListTaskBlockerLinksParams{
		TaskID:            task.ID,
		ViewerID:          viewerID,
		ViewerIsAdmin:     viewerIsAdmin,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list blockers")
	}

	ids := make([]uuid.UUID, 0, len(rows))
	for _, r := range rows {
		if r.Visible {
			ids = append(ids, r.ID)
		}
	}
	assigneesByTask, err := h.assigneesForTasks(ctx, ids)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load blocker assignees")
	}

	out := TaskBlockersResponse{BlockedBy: []SubtaskResponse{}, Blocking: []SubtaskResponse{}}
	for _, r := range rows {
		if !r.Visible {
			if r.IsBlockedBy {
				out.BlockedByHidden++
			} else {
				out.BlockingHidden++
			}
			continue
		}
		assignees := assigneesByTask[r.ID]
		if assignees == nil {
			assignees = []AssigneeResponse{}
		}
		item := SubtaskResponse{
			ID:               r.ID,
			ProjectKey:       r.ProjectKey,
			TaskNumber:       int(r.TaskNumber),
			TaskID:           r.ProjectKey + "-" + strconv.Itoa(int(r.TaskNumber)),
			Title:            r.Title,
			StateID:          r.StateID,
			StateName:        r.StateName,
			StateType:        r.StateType,
			StateColor:       textToString(r.StateColor, "#6B7280"),
			Priority:         int(r.Priority),
			CreatedBy:        r.CreatedBy,
			CreatorFirstName: r.CreatorFirstName,
			CreatorLastName:  r.CreatorLastName,
			CreatorAvatarURL: textToStringPtr(r.CreatorAvatarUrl),
			Assignees:        assignees,
		}
		if r.IsBlockedBy {
			out.BlockedBy = append(out.BlockedBy, item)
		} else {
			out.Blocking = append(out.Blocking, item)
		}
	}
	return c.JSON(http.StatusOK, out)
}

// ListBlockerCandidates serves the blocker picker: tasks not yet linked to this
// task, from every project of its workspace that the caller can open.
//
//	@Summary		List blocker candidates
//	@Tags			Task Blockers
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Param			search		query		string	false	"Title or task ID search"
//	@Param			limit		query		int		false	"Max results (default 50, max 200)"
//	@Success		200			{array}		SubtaskCandidateResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/blockers/candidates [get]
func (h *TaskHandler) ListBlockerCandidates(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}

	viewerID, viewerIsAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}

	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	if limit < 1 || limit > 200 {
		limit = 50
	}
	searchParam := pgtype.Text{}
	if s := strings.TrimSpace(c.QueryParam("search")); s != "" {
		searchParam = pgtype.Text{String: s, Valid: true}
	}

	ctx := c.Request().Context()
	rows, err := h.store.ListBlockerCandidates(ctx, store.ListBlockerCandidatesParams{
		ProjectID:         task.ProjectID,
		TaskID:            task.ID,
		Limit:             int32(limit),
		Search:            searchParam,
		ViewerID:          viewerID,
		ViewerIsAdmin:     viewerIsAdmin,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list candidate tasks")
	}

	ids := make([]uuid.UUID, len(rows))
	for i, t := range rows {
		ids[i] = t.ID
	}
	assigneesByTask, err := h.assigneesForTasks(ctx, ids)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load candidate assignees")
	}

	out := make([]SubtaskCandidateResponse, len(rows))
	for i, t := range rows {
		assignees := assigneesByTask[t.ID]
		if assignees == nil {
			assignees = []AssigneeResponse{}
		}
		out[i] = SubtaskCandidateResponse{SubtaskResponse: SubtaskResponse{
			ID:               t.ID,
			ProjectKey:       t.ProjectKey,
			TaskNumber:       int(t.TaskNumber),
			TaskID:           t.ProjectKey + "-" + strconv.Itoa(int(t.TaskNumber)),
			Title:            t.Title,
			StateID:          t.StateID,
			StateName:        t.StateName,
			StateType:        t.StateType,
			StateColor:       textToString(t.StateColor, "#6B7280"),
			Priority:         int(t.Priority),
			CreatedBy:        t.CreatedBy,
			CreatorFirstName: t.CreatorFirstName,
			CreatorLastName:  t.CreatorLastName,
			CreatorAvatarURL: textToStringPtr(t.CreatorAvatarUrl),
			Assignees:        assignees,
		}}
	}
	return c.JSON(http.StatusOK, out)
}

// AddTaskBlockers links tasks of the same workspace that the caller can open. The
// batch is validated (including cycle checks) and written in one transaction.
//
//	@Summary		Add task blockers
//	@Tags			Task Blockers
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string					true	"Project key"
//	@Param			taskNum		path		int						true	"Task number"
//	@Param			body		body		AddTaskBlockersRequest	true	"Tasks and relation"
//	@Success		200			{object}	map[string]int
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/blockers [post]
func (h *TaskHandler) AddTaskBlockers(c *echo.Context) error {
	userID, isAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}

	var req AddTaskBlockersRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.TaskIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "task_ids is required")
	}
	if req.Relation != blockerRelationBlockedBy && req.Relation != blockerRelationBlocking {
		return echo.NewHTTPError(http.StatusBadRequest, "relation must be 'blocked_by' or 'blocking'")
	}

	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add blockers")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	if err := q.LockTaskBlockers(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add blockers")
	}

	others := make([]store.GetBlockerTaskRefRow, 0, len(req.TaskIDs))
	for _, idStr := range req.TaskIDs {
		otherID, err := uuid.Parse(idStr)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid task id: "+idStr)
		}
		if otherID == task.ID {
			return echo.NewHTTPError(http.StatusBadRequest, "a task cannot block itself")
		}
		other, err := q.GetBlockerTaskRef(ctx, blockerRefParams(ctx, task.ID, otherID, userID, isAdmin))
		if err != nil {
			return echo.NewHTTPError(http.StatusNotFound, "task not found: "+idStr)
		}
		if !other.SameWorkspace {
			return echo.NewHTTPError(http.StatusBadRequest, blockerTaskKey(other)+" is in another workspace")
		}
		if other.Disabled {
			return echo.NewHTTPError(http.StatusBadRequest, "project "+other.ProjectKey+" is disabled (read-only)")
		}
		blockedID, blockerID := blockerPair(task.ID, other.ID, req.Relation)
		cycle, err := q.BlockerLinkWouldCycle(ctx, store.BlockerLinkWouldCycleParams{
			BlockedID: blockedID,
			BlockerID: blockerID,
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to add blockers")
		}
		if cycle {
			return echo.NewHTTPError(http.StatusBadRequest, "linking "+blockerTaskKey(other)+" would create a circular dependency")
		}
		others = append(others, other)
	}

	added := make([]store.GetBlockerTaskRefRow, 0, len(others))
	for _, other := range others {
		blockedID, blockerID := blockerPair(task.ID, other.ID, req.Relation)
		n, err := q.AddTaskBlocker(ctx, store.AddTaskBlockerParams{
			TaskID:        blockedID,
			BlockerTaskID: blockerID,
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to add blockers")
		}
		if n > 0 {
			added = append(added, other)
		}
	}

	feed := h.activityService.Feed(q)
	for _, other := range added {
		logBlockerActivity(ctx, feed, activity.BlockerAdded, task, other, req.Relation, userID)
	}
	if err := feed.Err(); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add blockers")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add blockers")
	}
	feed.Notify()

	return c.JSON(http.StatusOK, map[string]int{"added": len(added)})
}

// RemoveTaskBlocker removes the link between this task and another, in
// whichever direction it exists.
//
//	@Summary		Remove task blocker
//	@Tags			Task Blockers
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Param			taskId		path		string	true	"Linked task UUID"
//	@Success		200			{object}	MessageResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/blockers/{taskId} [delete]
func (h *TaskHandler) RemoveTaskBlocker(c *echo.Context) error {
	userID, isAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}
	otherID, err := uuid.Parse(c.Param("taskId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task id")
	}

	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	other, err := h.store.GetBlockerTaskRef(ctx, blockerRefParams(ctx, task.ID, otherID, userID, isAdmin))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	var removed []store.RemoveTaskBlockerLinkRow
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		var err error
		removed, err = q.RemoveTaskBlockerLink(ctx, store.RemoveTaskBlockerLinkParams{
			AID: task.ID,
			BID: other.ID,
		})
		if err != nil {
			return err
		}
		for _, r := range removed {
			relation := blockerRelationBlocking
			if r.TaskID == task.ID {
				relation = blockerRelationBlockedBy
			}
			logBlockerActivity(ctx, feed, activity.BlockerRemoved, task, other, relation, userID)
		}
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove blocker")
	}
	if len(removed) == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "link not found")
	}

	return c.JSON(http.StatusOK, MessageResponse{Message: "blocker removed"})
}

func blockerRefParams(ctx context.Context, linkedTo, otherID, viewerID uuid.UUID, viewerIsAdmin bool) store.GetBlockerTaskRefParams {
	return store.GetBlockerTaskRefParams{
		ID:                otherID,
		LinkedTo:          linkedTo,
		ViewerID:          viewerID,
		ViewerIsAdmin:     viewerIsAdmin,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	}
}

func blockerTaskKey(t store.GetBlockerTaskRefRow) string {
	return t.ProjectKey + "-" + strconv.Itoa(int(t.TaskNumber))
}

// blockerPair returns (blocked, blocker) for a link between task and other.
func blockerPair(taskID, otherID uuid.UUID, relation string) (uuid.UUID, uuid.UUID) {
	if relation == blockerRelationBlockedBy {
		return taskID, otherID
	}
	return otherID, taskID
}

// logBlockerActivity records the link change on both tasks, each from its own
// point of view (field_name is the relation as seen from that task).
func logBlockerActivity(ctx context.Context, feed *activity.Feed, t activity.ActivityType, task store.GetTaskByProjectAndNumberRow, other store.GetBlockerTaskRefRow, relation string, actorID uuid.UUID) {
	inverse := blockerRelationBlockedBy
	if relation == blockerRelationBlockedBy {
		inverse = blockerRelationBlocking
	}
	sides := []struct {
		taskID   uuid.UUID
		relation string
		ref      map[string]interface{}
	}{
		{task.ID, relation, map[string]interface{}{
			"id":      other.ID.String(),
			"task_id": blockerTaskKey(other),
			"title":   other.Title,
		}},
		{other.ID, inverse, map[string]interface{}{
			"id":      task.ID.String(),
			"task_id": task.ProjectKey + "-" + strconv.Itoa(int(task.TaskNumber)),
			"title":   task.Title,
		}},
	}
	for _, s := range sides {
		params := activity.LogActivityParams{
			TaskID:       s.taskID,
			ActivityType: t,
			ActorID:      actorID,
			FieldName:    activity.StringPtr(s.relation),
		}
		if t == activity.BlockerAdded {
			params.NewValue = s.ref
		} else {
			params.OldValue = s.ref
		}
		feed.Log(ctx, params)
	}
}

// blockerActivity points at the values of one activity row, so a blocker entry
// naming a task the viewer can't open can be redacted in place.
type blockerActivity struct {
	activityType string
	oldValue     *[]byte
	newValue     *[]byte
}

var hiddenBlockerValue = []byte(`{"hidden":true}`)

// linkedTaskID returns the task a blocker entry names. Entries from before
// cross-project links carry no id; they only name tasks of the same project.
func (a blockerActivity) linkedTaskID() (*[]byte, uuid.UUID) {
	var value *[]byte
	switch activity.ActivityType(a.activityType) {
	case activity.BlockerAdded:
		value = a.newValue
	case activity.BlockerRemoved:
		value = a.oldValue
	default:
		return nil, uuid.Nil
	}
	var ref struct {
		ID uuid.UUID `json:"id"`
	}
	if json.Unmarshal(*value, &ref) != nil {
		return value, uuid.Nil
	}
	return value, ref.ID
}

func redactHiddenBlockers(ctx context.Context, q store.Querier, rows []blockerActivity, viewerID uuid.UUID, viewerIsAdmin bool) error {
	var ids []uuid.UUID
	for _, r := range rows {
		if _, id := r.linkedTaskID(); id != uuid.Nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return nil
	}
	openable, err := q.ListOpenableTaskIDs(ctx, store.ListOpenableTaskIDsParams{
		TaskIds:           ids,
		ViewerID:          viewerID,
		ViewerIsAdmin:     viewerIsAdmin,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return err
	}
	for _, r := range rows {
		if value, id := r.linkedTaskID(); id != uuid.Nil && !slices.Contains(openable, id) {
			*value = hiddenBlockerValue
		}
	}
	return nil
}
