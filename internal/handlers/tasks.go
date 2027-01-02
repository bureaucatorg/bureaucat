package handlers

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"
	"bureaucat/internal/notifier"
	"bureaucat/internal/store"
	"bureaucat/internal/workflow"
)

// NullableTime distinguishes between an absent JSON field, an explicit null
// (clear the value), and a provided time value.
type NullableTime struct {
	Set   bool
	Value *time.Time
}

func (n *NullableTime) UnmarshalJSON(data []byte) error {
	n.Set = true
	if string(data) == "null" {
		return nil
	}
	var t time.Time
	if err := json.Unmarshal(data, &t); err != nil {
		return err
	}
	n.Value = &t
	return nil
}

func timestamptzToTimePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	tt := t.Time
	return &tt
}

func timePtrToTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{Valid: false}
	}
	return pgtype.Timestamptz{Time: *t, Valid: true}
}

func timePtrEqual(a, b *time.Time) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	return a.Equal(*b)
}

func pgUUIDToUUIDPtr(u pgtype.UUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	id := uuid.UUID(u.Bytes)
	return &id
}

const maxEstimate = 999

func validateEstimate(v *int) error {
	if v != nil && (*v < 0 || *v > maxEstimate) {
		return echo.NewHTTPError(http.StatusBadRequest, "estimate must be between 0 and 999")
	}
	return nil
}

func intPtrEqual(a, b *int) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func pgInt4ToIntPtr(i pgtype.Int4) *int {
	if !i.Valid {
		return nil
	}
	v := int(i.Int32)
	return &v
}

// TaskHandler handles task-related endpoints.
type TaskHandler struct {
	store               store.Querier
	pool                *pgxpool.Pool
	filterRunner        *store.FilterRunner
	activityService     *activity.Service
	notificationService *notifier.Service
}

// NewTaskHandler creates a new task handler.
func NewTaskHandler(s store.Querier, pool *pgxpool.Pool, filterRunner *store.FilterRunner, activityService *activity.Service, notificationService *notifier.Service) *TaskHandler {
	return &TaskHandler{
		store:               s,
		pool:                pool,
		filterRunner:        filterRunner,
		activityService:     activityService,
		notificationService: notificationService,
	}
}

// TaskResponse represents a task in API responses.
type TaskResponse struct {
	ID              uuid.UUID          `json:"id"`
	ProjectKey      string             `json:"project_key"`
	TaskNumber      int                `json:"task_number"`
	TaskID          string             `json:"task_id"` // e.g., "DEVOP-123"
	Title           string             `json:"title"`
	Description     *string            `json:"description,omitempty"`
	StateID         uuid.UUID          `json:"state_id"`
	StateName       string             `json:"state_name"`
	StateType       string             `json:"state_type"`
	StateColor      string             `json:"state_color"`
	Priority        int                `json:"priority"`
	Estimate        *int               `json:"estimate"`
	StartDate        *time.Time         `json:"start_date,omitempty"`
	DueDate          *time.Time         `json:"due_date,omitempty"`
	CreatedBy        uuid.UUID          `json:"created_by"`
	CreatorUsername  string             `json:"creator_username"`
	CreatorFirstName string            `json:"creator_first_name"`
	CreatorLastName  string            `json:"creator_last_name"`
	CreatorAvatarURL *string           `json:"creator_avatar_url,omitempty"`
	Assignees       []AssigneeResponse `json:"assignees,omitempty"`
	Labels          []TaskLabelInfo    `json:"labels,omitempty"`
	CommentCount    int                `json:"comment_count"`
	ParentTaskID     *uuid.UUID        `json:"parent_task_id,omitempty"`
	ParentTaskNumber *int              `json:"parent_task_number,omitempty"`
	ParentTaskTitle  *string           `json:"parent_task_title,omitempty"`
	ParentProjectKey *string           `json:"parent_project_key,omitempty"`
	// ParentHidden is set instead of the parent fields when the viewer can't open the parent's project.
	ParentHidden     bool              `json:"parent_hidden,omitempty"`
	SubtaskCount     int               `json:"subtask_count"`
	CycleID          *uuid.UUID        `json:"cycle_id,omitempty"`
	CycleTitle       *string           `json:"cycle_title,omitempty"`
	Modules          []TaskModuleInfo  `json:"modules,omitempty"`
	Followers        []FollowerResponse `json:"followers,omitempty"`
	SearchMatch      *store.TaskMatch   `json:"search_match,omitempty"`
	// Template is set on single tasks created from a template, not in lists.
	Template *TaskTemplateInfo `json:"template,omitempty"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

// FollowerResponse represents a user following a task.
type FollowerResponse struct {
	UserID    uuid.UUID `json:"user_id"`
	Username  string    `json:"username"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	AvatarURL *string   `json:"avatar_url,omitempty"`
}

// AssigneeResponse represents a task assignee.
type AssigneeResponse struct {
	ID        uuid.UUID `json:"id"`
	UserID    uuid.UUID `json:"user_id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	AvatarURL *string   `json:"avatar_url,omitempty"`
}

// TaskModuleInfo represents a module a task belongs to.
type TaskModuleInfo struct {
	ID    uuid.UUID `json:"id"`
	Title string    `json:"title"`
}

// TaskLabelInfo represents a label on a task.
type TaskLabelInfo struct {
	ID    uuid.UUID `json:"id"`
	Name  string    `json:"name"`
	Color string    `json:"color"`
}

// CreateTaskRequest represents the request to create a task.
type CreateTaskRequest struct {
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	StateID     *string    `json:"state_id"`
	Priority    *int       `json:"priority"`
	Estimate    *int       `json:"estimate"`
	StartDate   *time.Time `json:"start_date"`
	DueDate     *time.Time `json:"due_date"`
	Assignees   []string   `json:"assignees"`
	Labels      []string   `json:"labels"`
	// ParentTaskNumber, when set, creates this task as a subtask of the given
	// (project-local) parent task. One level only: the parent must not itself
	// be a subtask.
	ParentTaskNumber *int `json:"parent_task_number"`
	// TemplateID applies a template: Fields are validated against it and saved
	// on the task, and its defaults fill omitted values.
	TemplateID *string        `json:"template_id"`
	Fields     map[string]any `json:"fields"`
}

// UpdateTaskRequest represents the request to update a task.
type UpdateTaskRequest struct {
	Title       *string      `json:"title"`
	Description *string      `json:"description"`
	StateID     *string      `json:"state_id"`
	Priority    *int         `json:"priority"`
	Estimate    NullableInt  `json:"estimate"`
	StartDate   NullableTime `json:"start_date"`
	DueDate     NullableTime `json:"due_date"`
	// Fields changes template answers by key; others stay, null clears.
	Fields map[string]any `json:"fields"`
}

// PaginatedTasksResponse represents a paginated list of tasks.
type PaginatedTasksResponse struct {
	Tasks      []TaskResponse `json:"tasks"`
	Total      int64          `json:"total"`
	Page       int            `json:"page"`
	PerPage    int            `json:"per_page"`
	TotalPages int            `json:"total_pages"`
}

// ListTasks returns paginated list of tasks.
//
//	@Summary		List tasks
//	@Description	Returns a paginated list of tasks. Filters are expressed as a base64url(JSON) FilterTree in ?f=. Legacy scalar params are translated server-side.
//	@Tags			Tasks
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			page		query		int		false	"Page number"		default(1)
//	@Param			per_page	query		int		false	"Items per page"	default(20)
//	@Param			f			query		string	false	"FilterTree as base64url(JSON)"
//	@Param			view		query		string	false	"Saved view slug; used when f is omitted"
//	@Param			sort_by		query		string	false	"One of: status, created_at, updated_at, priority, estimate, due_date, start_date, title"
//	@Param			sort_dir	query		string	false	"asc or desc"
//	@Success		200			{object}	PaginatedTasksResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks [get]
func (h *TaskHandler) ListTasks(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	callerIDStr := c.Request().Header.Get(auth.HeaderUserID)
	callerID, err := uuid.Parse(callerIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.QueryParam("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}
	offset := (page - 1) * perPage

	ctx := c.Request().Context()

	// Resolve the filter tree. Precedence: ?f= (explicit tree) > ?view= (saved view) > legacy scalars.
	tree, err := h.resolveListFilter(ctx, c, projectID, callerID)
	if err != nil {
		return err
	}

	sortBy := c.QueryParam("sort_by")
	sortDir := c.QueryParam("sort_dir")

	params := store.FilterListParams{
		ProjectID: projectID,
		CallerID:  callerID,
		Tree:      tree,
		SortBy:    sortBy,
		SortDir:   sortDir,
		Limit:     int32(perPage),
		Offset:    int32(offset),
	}

	return h.respondTaskList(c, params)
}

// respondTaskList runs a filtered list and writes the paginated, decorated tasks.
func (h *TaskHandler) respondTaskList(c *echo.Context, params store.FilterListParams) error {
	ctx := c.Request().Context()
	tasks, err := h.filterRunner.ListTasks(ctx, params)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "failed to list tasks: "+err.Error())
	}

	total, err := h.filterRunner.CountTasks(ctx, params)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to count tasks")
	}

	// Batch-decorate assignees and labels in two queries total.
	assigneesByTask, labelsByTask, err := h.decorateTasks(ctx, tasks)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load task associations")
	}

	ids := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}
	parents, err := h.parentsForTasks(c, ids)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load parent tasks")
	}

	var matches map[uuid.UUID]store.TaskMatch
	if text := store.SearchTextFromTree(params.Tree); text != "" && len(tasks) > 0 {
		if matches, err = h.filterRunner.TaskMatches(ctx, ids, text); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to load search matches")
		}
	}

	taskResponses := make([]TaskResponse, len(tasks))
	for i, t := range tasks {
		taskResponses[i] = TaskResponse{
			ID:               t.ID,
			ProjectKey:       t.ProjectKey,
			TaskNumber:       int(t.TaskNumber),
			TaskID:           t.ProjectKey + "-" + strconv.Itoa(int(t.TaskNumber)),
			Title:            t.Title,
			Description:      textToStringPtr(t.Description),
			StateID:          t.StateID,
			StateName:        t.StateName,
			StateType:        t.StateType,
			StateColor:       textToString(t.StateColor, "#6B7280"),
			Priority:         int(t.Priority),
			Estimate:         pgInt4ToIntPtr(t.Estimate),
			StartDate:        timestamptzToTimePtr(t.StartDate),
			DueDate:          timestamptzToTimePtr(t.DueDate),
			CreatedBy:        t.CreatedBy,
			CreatorUsername:  t.CreatorUsername,
			CreatorFirstName: t.CreatorFirstName,
			CreatorLastName:  t.CreatorLastName,
			CreatorAvatarURL: textToStringPtr(t.CreatorAvatarUrl),
			Assignees:        assigneesByTask[t.ID],
			Labels:           labelsByTask[t.ID],
			CommentCount:     int(t.CommentCount),
			CreatedAt:        t.CreatedAt.Time,
			UpdatedAt:        t.UpdatedAt.Time,
		}
		if taskResponses[i].Assignees == nil {
			taskResponses[i].Assignees = []AssigneeResponse{}
		}
		if taskResponses[i].Labels == nil {
			taskResponses[i].Labels = []TaskLabelInfo{}
		}
		taskResponses[i].setParent(parents)
		if m, ok := matches[t.ID]; ok {
			taskResponses[i].SearchMatch = &m
		}
	}

	totalPages := int(total) / int(params.Limit)
	if int(total)%int(params.Limit) > 0 {
		totalPages++
	}

	return c.JSON(http.StatusOK, PaginatedTasksResponse{
		Tasks:      taskResponses,
		Total:      total,
		Page:       int(params.Offset/params.Limit) + 1,
		PerPage:    int(params.Limit),
		TotalPages: totalPages,
	})
}

// MyTasks lists the caller's open assigned tasks across projects, with the same
// ?f= filter tree and sorting as the project task list.
//
//	@Summary		List my tasks
//	@Tags			Tasks
//	@Produce		json
//	@Param			page			query		int		false	"Page number"		default(1)
//	@Param			per_page		query		int		false	"Items per page"	default(20)
//	@Param			workspace_id	query		string	false	"Workspace UUID to scope results"
//	@Param			f				query		string	false	"FilterTree as base64url(JSON)"
//	@Param			sort_by			query		string	false	"One of: status, created_at, updated_at, priority, estimate, due_date, start_date, title"
//	@Param			sort_dir		query		string	false	"asc or desc"
//	@Success		200				{object}	PaginatedTasksResponse
//	@Failure		400				{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/me/tasks [get]
func (h *TaskHandler) MyTasks(c *echo.Context) error {
	callerID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	perPage, _ := strconv.Atoi(c.QueryParam("per_page"))
	if perPage < 1 || perPage > 100 {
		perPage = 20
	}

	workspace := pgtype.UUID{}
	if ws := strings.TrimSpace(c.QueryParam("workspace_id")); ws != "" {
		wsID, err := uuid.Parse(ws)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid workspace_id")
		}
		workspace = pgtype.UUID{Bytes: wsID, Valid: true}
	}

	var tree store.FilterTree
	if raw := c.QueryParam("f"); raw != "" {
		if tree, err = decodeFilterParam(raw); err != nil {
			return err
		}
	}

	ctx := c.Request().Context()
	return h.respondTaskList(c, store.FilterListParams{
		CallerID: callerID,
		Assigned: &store.AssignedScope{
			IsAdmin:           c.Request().Header.Get(auth.HeaderUserType) == "admin",
			WorkspaceID:       workspace,
			AllowedProjectIDs: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
		},
		Tree:    tree,
		SortBy:  c.QueryParam("sort_by"),
		SortDir: c.QueryParam("sort_dir"),
		Limit:   int32(perPage),
		Offset:  int32((page - 1) * perPage),
	})
}

// decodeFilterParam parses a ?f= base64url(JSON) filter tree.
func decodeFilterParam(raw string) (store.FilterTree, error) {
	data, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		// Accept either raw or padded encodings from the wild.
		data, err = base64.StdEncoding.DecodeString(raw)
		if err != nil {
			return store.FilterTree{}, echo.NewHTTPError(http.StatusBadRequest, "invalid filter encoding")
		}
	}
	tree, err := store.ParseFilterTree(data)
	if err != nil {
		return store.FilterTree{}, echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	return tree, nil
}

// resolveListFilter picks the filter tree for a list request. Precedence:
// explicit ?f= base64url(JSON) tree, then a saved view referenced by ?view=.
// Absent both, the filter is empty.
func (h *TaskHandler) resolveListFilter(ctx context.Context, c *echo.Context, projectID, callerID uuid.UUID) (store.FilterTree, error) {
	if raw := c.QueryParam("f"); raw != "" {
		return decodeFilterParam(raw)
	}

	if slug := c.QueryParam("view"); slug != "" {
		view, err := h.store.GetProjectViewBySlug(ctx, store.GetProjectViewBySlugParams{
			ProjectID: projectID,
			Slug:      slug,
		})
		if err != nil {
			return store.FilterTree{}, echo.NewHTTPError(http.StatusNotFound, "view not found")
		}
		if view.Visibility == "private" && view.OwnerID != callerID {
			return store.FilterTree{}, echo.NewHTTPError(http.StatusForbidden, "view not accessible")
		}
		tree, err := store.ParseFilterTree(view.FilterTree)
		if err != nil {
			return store.FilterTree{}, echo.NewHTTPError(http.StatusInternalServerError, "stored view has invalid filter")
		}
		return tree, nil
	}

	return store.FilterTree{}, nil
}

// decorateTasks loads assignees and labels for the given rows in two queries.
func (h *TaskHandler) decorateTasks(ctx context.Context, tasks []store.FilteredTaskRow) (map[uuid.UUID][]AssigneeResponse, map[uuid.UUID][]TaskLabelInfo, error) {
	if len(tasks) == 0 {
		return map[uuid.UUID][]AssigneeResponse{}, map[uuid.UUID][]TaskLabelInfo{}, nil
	}
	ids := make([]uuid.UUID, len(tasks))
	for i, t := range tasks {
		ids[i] = t.ID
	}

	assignees, err := h.store.ListAssigneesForTasks(ctx, ids)
	if err != nil {
		return nil, nil, err
	}
	assigneesByTask := make(map[uuid.UUID][]AssigneeResponse, len(tasks))
	for _, a := range assignees {
		assigneesByTask[a.TaskID] = append(assigneesByTask[a.TaskID], AssigneeResponse{
			ID:        a.ID,
			UserID:    a.UserID,
			Username:  a.Username,
			Email:     a.Email,
			FirstName: a.FirstName,
			LastName:  a.LastName,
			AvatarURL: textToStringPtr(a.AvatarUrl),
		})
	}

	labelsByTask, err := labelsForTasks(ctx, h.store, ids)
	if err != nil {
		return nil, nil, err
	}

	return assigneesByTask, labelsByTask, nil
}

func labelsForTasks(ctx context.Context, q store.Querier, ids []uuid.UUID) (map[uuid.UUID][]TaskLabelInfo, error) {
	labelsByTask := make(map[uuid.UUID][]TaskLabelInfo, len(ids))
	if len(ids) == 0 {
		return labelsByTask, nil
	}
	labels, err := q.ListLabelsForTasks(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, l := range labels {
		labelsByTask[l.TaskID] = append(labelsByTask[l.TaskID], TaskLabelInfo{
			ID:    l.LabelID,
			Name:  l.Name,
			Color: textToString(l.Color, "#3B82F6"),
		})
	}
	return labelsByTask, nil
}

func (h *TaskHandler) ensureAssignable(ctx context.Context, projectID, userID uuid.UUID) error {
	ok, err := h.store.IsAssignableProjectMember(ctx, store.IsAssignableProjectMemberParams{ProjectID: projectID, UserID: userID})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to check assignee")
	}
	if !ok {
		return echo.NewHTTPError(http.StatusBadRequest, "assignee must be an active project member")
	}
	return nil
}

// CreateTask creates a new task.
//
//	@Summary		Create task
//	@Description	Create a new task in the project.
//	@Tags			Tasks
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Project key"
//	@Param			body		body		CreateTaskRequest	true	"Task details"
//	@Success		201			{object}	TaskResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks [post]
func (h *TaskHandler) CreateTask(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	projectKey := c.Request().Header.Get(auth.HeaderProjectKey)

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	var req CreateTaskRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	ctx := c.Request().Context()

	template, err := applyTemplate(ctx, h.store, projectID, &req)
	if err != nil {
		return err
	}

	if req.Title == "" {
		return echo.NewHTTPError(http.StatusBadRequest, "title is required")
	}

	// Get or use default state
	var stateID uuid.UUID
	if req.StateID != nil {
		stateID, err = uuid.Parse(*req.StateID)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid state_id")
		}
	} else {
		// Use default state
		defaultState, err := h.store.GetDefaultProjectState(ctx, projectID)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to get default state")
		}
		stateID = defaultState.ID
	}
	if st, err := h.store.GetProjectStateByID(ctx, stateID); err != nil || st.ProjectID != projectID {
		return echo.NewHTTPError(http.StatusBadRequest, "state does not belong to this project")
	}
	if err := workflow.CheckEntry(ctx, h.store, projectID, stateID); err != nil {
		return workflowHTTPError(err)
	}

	priority := int32(0)
	if req.Priority != nil {
		priority = int32(*req.Priority)
	}

	if err := validateEstimate(req.Estimate); err != nil {
		return err
	}

	if req.StartDate != nil && req.DueDate != nil && req.DueDate.Before(*req.StartDate) {
		return echo.NewHTTPError(http.StatusBadRequest, "due date cannot be before start date")
	}

	// Resolve parent when creating a subtask. One level only: the parent must
	// exist in this project and must not itself be a subtask.
	var parentTaskID pgtype.UUID
	if req.ParentTaskNumber != nil {
		parent, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
			ProjectID:  projectID,
			TaskNumber: int32(*req.ParentTaskNumber),
		})
		if err != nil {
			return echo.NewHTTPError(http.StatusNotFound, "parent task not found")
		}
		if parent.ParentTaskID.Valid {
			return echo.NewHTTPError(http.StatusBadRequest, "cannot create a subtask under a subtask (only one level of nesting is allowed)")
		}
		parentTaskID = pgtype.UUID{Bytes: parent.ID, Valid: true}
	}

	assigneeIDs := make([]uuid.UUID, 0, len(req.Assignees))
	for _, s := range req.Assignees {
		id, err := uuid.Parse(s)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid assignee id")
		}
		if err := h.ensureAssignable(ctx, projectID, id); err != nil {
			return err
		}
		if !slices.Contains(assigneeIDs, id) {
			assigneeIDs = append(assigneeIDs, id)
		}
	}

	var labelsToAdd []store.ProjectLabel
	for _, labelIDStr := range req.Labels {
		labelID, err := uuid.Parse(labelIDStr)
		if err != nil {
			continue
		}
		label, err := h.store.GetProjectLabelByID(ctx, labelID)
		if err != nil || label.ProjectID != projectID || slices.Contains(labelsToAdd, label) {
			continue
		}
		labelsToAdd = append(labelsToAdd, label)
	}

	createParams := store.CreateTaskParams{
		ProjectID:    projectID,
		Title:        req.Title,
		Description:  stringToPgtypeText(req.Description),
		StateID:      stateID,
		Priority:     priority,
		CreatedBy:    userID,
		StartDate:    timePtrToTimestamptz(req.StartDate),
		DueDate:      timePtrToTimestamptz(req.DueDate),
		ParentTaskID: parentTaskID,
		Estimate:     intToPgtypeInt4(req.Estimate),
	}
	var task store.CreateTaskRow
	var mentioned []uuid.UUID
	create := func(q *store.Queries, feed *activity.Feed) error {
		nextNumber, err := q.GetNextTaskNumber(ctx, projectID)
		if err != nil {
			return err
		}
		createParams.TaskNumber = int32(nextNumber)
		task, err = q.CreateTask(ctx, createParams)
		if err != nil {
			return err
		}

		text := task.Description.String
		if template != nil {
			template.ID = task.ID
			if err := q.SetTaskTemplate(ctx, *template); err != nil {
				return err
			}
			text = template.TemplateHtml.String + text
		}
		mentioned = followMentions(ctx, q, projectID, task.ID, userID, notifier.ParseMentions(text))

		createdValue := map[string]interface{}{
			"title":       task.Title,
			"description": textToStringPtr(task.Description),
			"state_id":    task.StateID.String(),
			"priority":    task.Priority,
		}
		if task.Estimate.Valid {
			createdValue["estimate"] = task.Estimate.Int32
		}
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.TaskCreated,
			ActorID:      userID,
			NewValue:     createdValue,
			Mentioned:    mentioned,
		})

		for _, assigneeID := range assigneeIDs {
			assigneeUser, err := q.GetUserByID(ctx, assigneeID)
			if err != nil {
				return err
			}
			if _, err := q.AddTaskAssignee(ctx, store.AddTaskAssigneeParams{
				TaskID:     task.ID,
				UserID:     assigneeID,
				AssignedBy: userID,
			}); err != nil {
				return err
			}
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       task.ID,
				ActivityType: activity.AssigneeAdded,
				ActorID:      userID,
				NewValue: map[string]interface{}{
					"user_id":    assigneeID.String(),
					"username":   assigneeUser.Username,
					"first_name": assigneeUser.FirstName,
					"last_name":  assigneeUser.LastName,
				},
			})
		}

		for _, label := range labelsToAdd {
			if err := q.AddTaskLabel(ctx, store.AddTaskLabelParams{
				TaskID:  task.ID,
				LabelID: label.ID,
				AddedBy: userID,
			}); err != nil {
				return err
			}
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       task.ID,
				ActivityType: activity.LabelAdded,
				ActorID:      userID,
				NewValue: map[string]interface{}{
					"label_id": label.ID.String(),
					"name":     label.Name,
					"color":    label.Color,
				},
			})
		}
		return nil
	}
	// A concurrent create can take the same number; by then it has committed, so retry with the next.
	for attempt := 0; ; attempt++ {
		err = inActivityTx(ctx, h.pool, h.activityService, create)
		if err == nil {
			break
		}
		if !isUniqueViolation(err) || attempt >= 9 {
			log.Printf("tasks: failed to create task in project %s: %v", projectKey, err)
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to create task")
		}
	}

	h.applyWorkflowOnEnter(ctx, requestBaseURL(c), projectID, projectKey, task.ID, int(task.TaskNumber), task.Title, stateID, userID)

	// Send notifications for assignees and mentions
	if h.notificationService != nil {
		actorUser, _ := h.store.GetUserByID(ctx, userID)
		actorName := actorUser.FirstName + " " + actorUser.LastName
		if actorName == " " {
			actorName = actorUser.Username
		}
		taskNum := int(task.TaskNumber)
		baseURL := requestBaseURL(c)

		// Notify assignees
		for _, assigneeIDStr := range req.Assignees {
			assigneeID, err := uuid.Parse(assigneeIDStr)
			if err != nil || assigneeID == userID {
				continue
			}
			h.notificationService.Notify(ctx, notifier.Notification{
				Event:       notifier.EventTaskAssigned,
				RecipientID: assigneeID,
				ActorName:   actorName,
				ProjectKey:  projectKey,
				TaskNumber:  taskNum,
				TaskTitle:   req.Title,
				BaseURL:     baseURL,
			})
		}
	}
	notifyMentions(ctx, h.notificationService, h.store, mentioned, userID, projectKey, int(task.TaskNumber), task.Title, requestBaseURL(c))

	// Get full task with state info
	fullTask, err := h.store.GetTaskByID(ctx, task.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get task")
	}

	// Get assignees and labels
	assignees := h.getTaskAssignees(ctx, task.ID)
	labels := h.getTaskLabels(ctx, task.ID)

	return h.respondTaskWithParent(c, http.StatusCreated, TaskResponse{
		ID:              fullTask.ID,
		ProjectKey:      projectKey,
		TaskNumber:      int(fullTask.TaskNumber),
		TaskID:          projectKey + "-" + strconv.Itoa(int(fullTask.TaskNumber)),
		Title:           fullTask.Title,
		Description:     textToStringPtr(fullTask.Description),
		StateID:         fullTask.StateID,
		StateName:       fullTask.StateName,
		StateType:       fullTask.StateType,
		StateColor:      textToString(fullTask.StateColor, "#6B7280"),
		Priority:        int(fullTask.Priority),
		Estimate:        pgInt4ToIntPtr(fullTask.Estimate),
		StartDate:       timestamptzToTimePtr(fullTask.StartDate),
		DueDate:         timestamptzToTimePtr(fullTask.DueDate),
		CreatedBy:        fullTask.CreatedBy,
		CreatorUsername:  fullTask.CreatorUsername,
		CreatorFirstName: fullTask.CreatorFirstName,
		CreatorLastName:  fullTask.CreatorLastName,
		CreatorAvatarURL: textToStringPtr(fullTask.CreatorAvatarUrl),
		Assignees:       assignees,
		Labels:          labels,
		SubtaskCount:     int(fullTask.SubtaskCount),
		CreatedAt:       fullTask.CreatedAt.Time,
		UpdatedAt:       fullTask.UpdatedAt.Time,
	})
}

// GetTask returns task details.
//
//	@Summary		Get task
//	@Description	Returns task details by task number.
//	@Tags			Tasks
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Success		200			{object}	TaskResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum} [get]
func (h *TaskHandler) GetTask(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	projectKey := c.Request().Header.Get(auth.HeaderProjectKey)

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	ctx := c.Request().Context()

	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	// Get assignees and labels
	assignees := h.getTaskAssignees(ctx, task.ID)
	labels := h.getTaskLabels(ctx, task.ID)
	cycleID, cycleTitle := h.getTaskCycle(ctx, task.ID)

	return h.respondTaskWithParent(c, http.StatusOK, TaskResponse{
		ID:              task.ID,
		ProjectKey:      projectKey,
		TaskNumber:      int(task.TaskNumber),
		TaskID:          projectKey + "-" + strconv.Itoa(int(task.TaskNumber)),
		Title:           task.Title,
		Description:     textToStringPtr(task.Description),
		StateID:         task.StateID,
		StateName:       task.StateName,
		StateType:       task.StateType,
		StateColor:      textToString(task.StateColor, "#6B7280"),
		Priority:        int(task.Priority),
		Estimate:        pgInt4ToIntPtr(task.Estimate),
		StartDate:       timestamptzToTimePtr(task.StartDate),
		DueDate:         timestamptzToTimePtr(task.DueDate),
		CreatedBy:        task.CreatedBy,
		CreatorUsername:  task.CreatorUsername,
		CreatorFirstName: task.CreatorFirstName,
		CreatorLastName:  task.CreatorLastName,
		CreatorAvatarURL: textToStringPtr(task.CreatorAvatarUrl),
		Assignees:       assignees,
		Labels:          labels,
		SubtaskCount:     int(task.SubtaskCount),
		CommentCount:     int(task.CommentCount),
		CycleID:          cycleID,
		CycleTitle:       cycleTitle,
		Modules:          h.getTaskModules(ctx, task.ID),
		Followers:        h.getTaskFollowers(ctx, task.ID),
		CreatedAt:       task.CreatedAt.Time,
		UpdatedAt:       task.UpdatedAt.Time,
	})
}

// getTaskModules returns the modules a task belongs to (possibly several).
func (h *TaskHandler) getTaskModules(ctx context.Context, taskID uuid.UUID) []TaskModuleInfo {
	rows, err := h.store.ListTaskModules(ctx, taskID)
	if err != nil {
		return []TaskModuleInfo{}
	}
	modules := make([]TaskModuleInfo, len(rows))
	for i, r := range rows {
		modules[i] = TaskModuleInfo{ID: r.ID, Title: r.Title}
	}
	return modules
}

// getTaskCycle returns the cycle a task belongs to, if any. A task belongs to
// at most one cycle.
func (h *TaskHandler) getTaskCycle(ctx context.Context, taskID uuid.UUID) (*uuid.UUID, *string) {
	cycleID, err := h.store.GetTaskCycleID(ctx, taskID)
	if err != nil {
		return nil, nil
	}
	cycle, err := h.store.GetCycleByID(ctx, cycleID)
	if err != nil {
		return &cycleID, nil
	}
	return &cycleID, &cycle.Title
}

// UpdateTask updates a task.
//
//	@Summary		Update task
//	@Description	Update task fields. Changes are logged in the activity log.
//	@Tags			Tasks
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Project key"
//	@Param			taskNum		path		int					true	"Task number"
//	@Param			body		body		UpdateTaskRequest	true	"Fields to update"
//	@Success		200			{object}	TaskResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum} [patch]
func (h *TaskHandler) UpdateTask(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	projectKey := c.Request().Header.Get(auth.HeaderProjectKey)

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	var req UpdateTaskRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	ctx := c.Request().Context()

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update task")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	oldTask, err := lockTaskByNumber(ctx, q, projectID, int32(taskNum))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	var stateID pgtype.UUID
	if req.StateID != nil {
		id, err := uuid.Parse(*req.StateID)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid state_id")
		}
		stateID = pgtype.UUID{Bytes: id, Valid: true}
		if st, err := q.GetProjectStateByID(ctx, id); err != nil || st.ProjectID != projectID {
			return echo.NewHTTPError(http.StatusBadRequest, "state does not belong to this project")
		}
		if err := workflow.CheckTransition(ctx, q, projectID, oldTask.ID, oldTask.CreatedBy, oldTask.StateID, id, userID); err != nil {
			return workflowHTTPError(err)
		}
	}

	// Build nullable date args: only applied when the field was present in the request.
	var startDateArg, dueDateArg pgtype.Timestamptz
	if req.StartDate.Set && req.StartDate.Value != nil {
		startDateArg = pgtype.Timestamptz{Time: *req.StartDate.Value, Valid: true}
	}
	if req.DueDate.Set && req.DueDate.Value != nil {
		dueDateArg = pgtype.Timestamptz{Time: *req.DueDate.Value, Valid: true}
	}

	// Validate against the task's post-update state: start must not be after due.
	effectiveStart := timestamptzToTimePtr(oldTask.StartDate)
	if req.StartDate.Set {
		effectiveStart = req.StartDate.Value
	}
	effectiveDue := timestamptzToTimePtr(oldTask.DueDate)
	if req.DueDate.Set {
		effectiveDue = req.DueDate.Value
	}
	if effectiveStart != nil && effectiveDue != nil && effectiveDue.Before(*effectiveStart) {
		return echo.NewHTTPError(http.StatusBadRequest, "due date cannot be before start date")
	}

	if err := validateEstimate(req.Estimate.Value); err != nil {
		return err
	}

	var answers *answerChange
	if len(req.Fields) > 0 {
		if answers, err = updateTemplateAnswers(ctx, q, oldTask.ID, req.Fields); err != nil {
			return err
		}
	}

	task, err := q.UpdateTask(ctx, store.UpdateTaskParams{
		ID:              oldTask.ID,
		ProjectID:       projectID,
		Title:           stringToPgtypeText(req.Title),
		Description:     stringToPgtypeText(req.Description),
		StateID:         stateID,
		Priority:        intToPgtypeInt4(req.Priority),
		UpdateStartDate: req.StartDate.Set,
		StartDate:       startDateArg,
		UpdateDueDate:   req.DueDate.Set,
		DueDate:         dueDateArg,
		UpdateEstimate:  req.Estimate.Set,
		Estimate:        intToPgtypeInt4(req.Estimate.Value),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update task")
	}

	feed := h.activityService.Feed(q)
	if req.Title != nil && *req.Title != oldTask.Title {
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.TaskUpdated,
			ActorID:      userID,
			FieldName:    activity.StringPtr("title"),
			OldValue:     oldTask.Title,
			NewValue:     *req.Title,
		})
	}
	oldDesc := textToStringPtr(oldTask.Description)
	var mentioned []uuid.UUID
	if req.Description != nil && (oldDesc == nil || *req.Description != *oldDesc) {
		mentioned = followMentions(ctx, q, projectID, task.ID, userID, notifier.DiffMentions(oldTask.Description.String, *req.Description))
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.TaskUpdated,
			ActorID:      userID,
			FieldName:    activity.StringPtr("description"),
			OldValue:     oldDesc,
			NewValue:     *req.Description,
			Mentioned:    mentioned,
		})
	}
	if answers != nil {
		before := answers.oldHTML + oldTask.Description.String + task.Description.String
		added := followMentions(ctx, q, projectID, task.ID, userID, notifier.DiffMentions(before, answers.newHTML))
		mentioned = append(mentioned, added...)
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.TaskUpdated,
			ActorID:      userID,
			FieldName:    activity.StringPtr("fields"),
			OldValue:     answers.from,
			NewValue:     answers.to,
			Mentioned:    added,
		})
	}
	if req.Priority != nil && int32(*req.Priority) != oldTask.Priority {
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.TaskUpdated,
			ActorID:      userID,
			FieldName:    activity.StringPtr("priority"),
			OldValue:     oldTask.Priority,
			NewValue:     *req.Priority,
		})
	}
	if req.Estimate.Set {
		oldEstimate := pgInt4ToIntPtr(oldTask.Estimate)
		if !intPtrEqual(oldEstimate, req.Estimate.Value) {
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       task.ID,
				ActivityType: activity.TaskUpdated,
				ActorID:      userID,
				FieldName:    activity.StringPtr("estimate"),
				OldValue:     oldEstimate,
				NewValue:     req.Estimate.Value,
			})
		}
	}
	if req.StartDate.Set {
		oldStart := timestamptzToTimePtr(oldTask.StartDate)
		if !timePtrEqual(oldStart, req.StartDate.Value) {
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       task.ID,
				ActivityType: activity.TaskUpdated,
				ActorID:      userID,
				FieldName:    activity.StringPtr("start_date"),
				OldValue:     oldStart,
				NewValue:     req.StartDate.Value,
			})
		}
	}
	if req.DueDate.Set {
		oldDue := timestamptzToTimePtr(oldTask.DueDate)
		if !timePtrEqual(oldDue, req.DueDate.Value) {
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       task.ID,
				ActivityType: activity.TaskUpdated,
				ActorID:      userID,
				FieldName:    activity.StringPtr("due_date"),
				OldValue:     oldDue,
				NewValue:     req.DueDate.Value,
			})
		}
	}
	// Logged last, so the workflow entries that follow stay next to it in the feed.
	stateChanged := stateID.Valid && stateID.Bytes != oldTask.StateID
	if stateChanged {
		oldState, _ := q.GetProjectStateByID(ctx, oldTask.StateID)
		newState, _ := q.GetProjectStateByID(ctx, uuid.UUID(stateID.Bytes))
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.StateChanged,
			ActorID:      userID,
			OldValue: map[string]interface{}{
				"state_id": oldTask.StateID.String(),
				"name":     oldState.Name,
			},
			NewValue: map[string]interface{}{
				"state_id": uuid.UUID(stateID.Bytes).String(),
				"name":     newState.Name,
			},
		})
	}
	if err := feed.Err(); err != nil {
		log.Printf("tasks: failed to log update of task %s: %v", task.ID, err)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update task")
	}
	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update task")
	}
	feed.Notify()

	if stateChanged {
		h.applyWorkflowOnEnter(ctx, requestBaseURL(c), projectID, projectKey, task.ID, taskNum, task.Title, task.StateID, userID)
		h.applyWorkflowAutoAdvance(ctx, requestBaseURL(c), projectID, projectKey, task.ID, taskNum, task.Title, task.StateID, userID)
	}

	notifyMentions(ctx, h.notificationService, h.store, mentioned, userID, projectKey, taskNum, task.Title, requestBaseURL(c))

	// Get updated task with state info
	fullTask, err := h.store.GetTaskByID(ctx, task.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to get task")
	}

	// Get assignees and labels
	assignees := h.getTaskAssignees(ctx, task.ID)
	labels := h.getTaskLabels(ctx, task.ID)

	return h.respondTaskWithParent(c, http.StatusOK, TaskResponse{
		ID:              fullTask.ID,
		ProjectKey:      projectKey,
		TaskNumber:      int(fullTask.TaskNumber),
		TaskID:          projectKey + "-" + strconv.Itoa(int(fullTask.TaskNumber)),
		Title:           fullTask.Title,
		Description:     textToStringPtr(fullTask.Description),
		StateID:         fullTask.StateID,
		StateName:       fullTask.StateName,
		StateType:       fullTask.StateType,
		StateColor:      textToString(fullTask.StateColor, "#6B7280"),
		Priority:        int(fullTask.Priority),
		Estimate:        pgInt4ToIntPtr(fullTask.Estimate),
		StartDate:       timestamptzToTimePtr(fullTask.StartDate),
		DueDate:         timestamptzToTimePtr(fullTask.DueDate),
		CreatedBy:        fullTask.CreatedBy,
		CreatorUsername:  fullTask.CreatorUsername,
		CreatorFirstName: fullTask.CreatorFirstName,
		CreatorLastName:  fullTask.CreatorLastName,
		CreatorAvatarURL: textToStringPtr(fullTask.CreatorAvatarUrl),
		Assignees:       assignees,
		Labels:          labels,
		SubtaskCount:    int(fullTask.SubtaskCount),
		CommentCount:    int(fullTask.CommentCount),
		CreatedAt:       fullTask.CreatedAt.Time,
		UpdatedAt:       fullTask.UpdatedAt.Time,
	})
}

// DeleteTask soft deletes a task.
//
//	@Summary		Delete task
//	@Description	Soft-delete a task. Requires project admin role or task creator.
//	@Tags			Tasks
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Success		200			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum} [delete]
func (h *TaskHandler) DeleteTask(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	ctx := c.Request().Context()

	// Get task
	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	// Only admins or the task creator can delete
	role := c.Request().Header.Get(auth.HeaderProjectRole)
	if role != "admin" && task.CreatedBy != userID {
		return echo.NewHTTPError(http.StatusForbidden, "only admins or the task creator can delete this task")
	}

	// Soft delete the task and cascade to its subtasks atomically. The FK's
	// ON DELETE CASCADE does not fire on a soft delete, so children are
	// detached-and-deleted explicitly inside the transaction.
	if err := h.deleteTaskTx(ctx, task, userID); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to delete task")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "task deleted"})
}

// SubtaskResponse is a child task as it appears under its parent. It carries the
// creator plus assignees so the UI can show the same "users" column as the main
// task list.
type SubtaskResponse struct {
	ID               uuid.UUID          `json:"id"`
	ProjectKey       string             `json:"project_key"`
	TaskNumber       int                `json:"task_number"`
	TaskID           string             `json:"task_id"`
	Title            string             `json:"title"`
	StateID          uuid.UUID          `json:"state_id"`
	StateName        string             `json:"state_name"`
	StateType        string             `json:"state_type"`
	StateColor       string             `json:"state_color"`
	Priority         int                `json:"priority"`
	CreatedBy        uuid.UUID          `json:"created_by"`
	CreatorFirstName string             `json:"creator_first_name"`
	CreatorLastName  string             `json:"creator_last_name"`
	CreatorAvatarURL *string            `json:"creator_avatar_url,omitempty"`
	Assignees        []AssigneeResponse `json:"assignees"`
}

// headerHiddenCount tells how many entries a list left out because the caller
// can't open their projects.
const headerHiddenCount = "X-Hidden-Count"

// ListSubtasks returns the direct children of a task.
//
//	@Summary		List subtasks
//	@Description	Returns the direct child tasks of the given task, own project first. The X-Hidden-Count header counts the ones in projects the caller can't open.
//	@Tags			Tasks
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Parent task number"
//	@Success		200			{array}		SubtaskResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/subtasks [get]
func (h *TaskHandler) ListSubtasks(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}
	viewerID, viewerIsAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	rows, err := h.store.ListSubtasks(ctx, store.ListSubtasksParams{
		ParentID:          task.ID,
		ProjectID:         task.ProjectID,
		ViewerID:          viewerID,
		ViewerIsAdmin:     viewerIsAdmin,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list subtasks")
	}

	ids := make([]uuid.UUID, 0, len(rows))
	for _, t := range rows {
		if t.Visible {
			ids = append(ids, t.ID)
		}
	}
	assigneesByTask, err := h.assigneesForTasks(ctx, ids)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load subtask assignees")
	}

	out := make([]SubtaskResponse, 0, len(ids))
	for _, t := range rows {
		if !t.Visible {
			continue
		}
		assignees := assigneesByTask[t.ID]
		if assignees == nil {
			assignees = []AssigneeResponse{}
		}
		out = append(out, SubtaskResponse{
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
		})
	}
	c.Response().Header().Set(headerHiddenCount, strconv.Itoa(len(rows)-len(out)))
	return c.JSON(http.StatusOK, out)
}

// parentsForTasks loads the parents of the given tasks, keyed by child id. Tasks
// without a parent are absent.
func (h *TaskHandler) parentsForTasks(c *echo.Context, ids []uuid.UUID) (map[uuid.UUID]store.ListTaskParentsRow, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	viewerID, viewerIsAdmin, err := activityViewer(c)
	if err != nil {
		return nil, err
	}
	ctx := c.Request().Context()
	rows, err := h.store.ListTaskParents(ctx, store.ListTaskParentsParams{
		TaskIds:           ids,
		ViewerID:          viewerID,
		ViewerIsAdmin:     viewerIsAdmin,
		AllowedProjectIds: auth.AllowedProjectIDsFor(ctx, auth.PATTasks),
	})
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]store.ListTaskParentsRow, len(rows))
	for _, r := range rows {
		out[r.ChildID] = r
	}
	return out, nil
}

// setParent fills in the task's parent, or only marks it hidden when the viewer
// can't open the parent's project.
func (t *TaskResponse) setParent(parents map[uuid.UUID]store.ListTaskParentsRow) {
	p, ok := parents[t.ID]
	if !ok {
		return
	}
	if !p.Visible {
		t.ParentHidden = true
		return
	}
	number := int(p.TaskNumber)
	t.ParentTaskID, t.ParentProjectKey = &p.ParentID, &p.ProjectKey
	t.ParentTaskNumber, t.ParentTaskTitle = &number, &p.Title
}

// respondTaskWithParent writes a single task after adding its parent and template answers.
func (h *TaskHandler) respondTaskWithParent(c *echo.Context, status int, resp TaskResponse) error {
	parents, err := h.parentsForTasks(c, []uuid.UUID{resp.ID})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load parent task")
	}
	resp.setParent(parents)
	if resp.Template, err = taskTemplateInfo(c.Request().Context(), h.store, resp.ID); err != nil {
		log.Printf("tasks: failed to load template fields of task %s: %v", resp.ID, err)
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load template fields")
	}
	return c.JSON(status, resp)
}

// assigneesForTasks batch-loads assignees keyed by task id (mirrors decorateTasks).
func (h *TaskHandler) assigneesForTasks(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]AssigneeResponse, error) {
	out := map[uuid.UUID][]AssigneeResponse{}
	if len(ids) == 0 {
		return out, nil
	}
	assignees, err := h.store.ListAssigneesForTasks(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, a := range assignees {
		out[a.TaskID] = append(out[a.TaskID], AssigneeResponse{
			ID:        a.ID,
			UserID:    a.UserID,
			Username:  a.Username,
			Email:     a.Email,
			FirstName: a.FirstName,
			LastName:  a.LastName,
			AvatarURL: textToStringPtr(a.AvatarUrl),
		})
	}
	return out, nil
}

// SubtaskCandidateResponse is a task offered in the "attach existing subtask"
// picker.
type SubtaskCandidateResponse struct {
	SubtaskResponse
	// Set when the task is already a subtask elsewhere, so attaching re-parents it.
	// ParentHidden replaces the others when the caller can't open that parent's project.
	ParentTaskID *string `json:"parent_task_id,omitempty"`
	ParentTitle  *string `json:"parent_title,omitempty"`
	ParentHidden bool    `json:"parent_hidden,omitempty"`
}

// ListSubtaskCandidates serves the "Existing" tab of the Add Subtask dialog: tasks
// attachable to the given parent, from every project of its workspace the caller can open.
func (h *TaskHandler) ListSubtaskCandidates(c *echo.Context) error {
	parent, err := h.taskFromPath(c)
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
	rows, err := h.store.ListSubtaskCandidates(ctx, store.ListSubtaskCandidatesParams{
		ProjectID:         parent.ProjectID,
		ParentID:          parent.ID,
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
	parents, err := h.parentsForTasks(c, ids)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load candidate parents")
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
		if p, ok := parents[t.ID]; ok {
			if p.Visible {
				key := p.ProjectKey + "-" + strconv.Itoa(int(p.TaskNumber))
				out[i].ParentTaskID, out[i].ParentTitle = &key, &p.Title
			} else {
				out[i].ParentHidden = true
			}
		}
	}
	return c.JSON(http.StatusOK, out)
}

// AttachSubtasksRequest carries the ids of existing tasks to attach as subtasks.
type AttachSubtasksRequest struct {
	TaskIDs []string `json:"task_ids"`
}

// AttachSubtasks makes tasks of the same workspace children of the given parent, re-parenting
// if needed. One level only: the parent must be top-level and no child may have children.
func (h *TaskHandler) AttachSubtasks(c *echo.Context) error {
	userID, isAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}

	var req AttachSubtasksRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.TaskIDs) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "task_ids is required")
	}

	parent, err := h.taskFromPath(c)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to attach subtasks")
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	if err := q.LockTaskBlockers(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to attach subtasks")
	}
	parent, err = lockTaskByNumber(ctx, q, parent.ProjectID, parent.TaskNumber)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}
	if parent.ParentTaskID.Valid {
		return echo.NewHTTPError(http.StatusBadRequest, "cannot attach a subtask under a subtask (only one level of nesting is allowed)")
	}

	for _, idStr := range req.TaskIDs {
		childID, err := uuid.Parse(idStr)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid task id: "+idStr)
		}
		if childID == parent.ID {
			return echo.NewHTTPError(http.StatusBadRequest, "a task cannot be its own subtask")
		}
		child, err := q.GetBlockerTaskRef(ctx, blockerRefParams(ctx, parent.ID, childID, userID, isAdmin))
		if err != nil {
			return echo.NewHTTPError(http.StatusNotFound, "task not found: "+idStr)
		}
		if !child.SameWorkspace {
			return echo.NewHTTPError(http.StatusBadRequest, blockerTaskKey(child)+" is in another workspace")
		}
		if child.Disabled {
			return echo.NewHTTPError(http.StatusBadRequest, "project "+child.ProjectKey+" is disabled (read-only)")
		}
		hasSubtasks, err := q.HasSubtasks(ctx, childID)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to attach subtasks")
		}
		if hasSubtasks {
			return echo.NewHTTPError(http.StatusBadRequest, "a task that already has subtasks cannot become a subtask")
		}
		if err := q.SetTaskParent(ctx, store.SetTaskParentParams{
			ID:           childID,
			ParentTaskID: pgtype.UUID{Bytes: parent.ID, Valid: true},
		}); err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to attach subtasks")
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to attach subtasks")
	}
	return c.JSON(http.StatusOK, map[string]int{"attached": len(req.TaskIDs)})
}

// DetachSubtask removes a subtask from its parent, making it a top-level task.
//
//	@Summary		Detach subtask
//	@Tags			Tasks
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Parent task number"
//	@Param			taskId		path		string	true	"Subtask UUID"
//	@Success		200			{object}	MessageResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/subtasks/{taskId} [delete]
func (h *TaskHandler) DetachSubtask(c *echo.Context) error {
	childID, err := uuid.Parse(c.Param("taskId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task id")
	}

	parent, err := h.taskFromPath(c)
	if err != nil {
		return err
	}

	userID, isAdmin, err := activityViewer(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	if _, err := h.store.GetBlockerTaskRef(ctx, blockerRefParams(ctx, parent.ID, childID, userID, isAdmin)); err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "subtask not found")
	}

	n, err := h.store.DetachSubtask(ctx, store.DetachSubtaskParams{
		ID:       childID,
		ParentID: parent.ID,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to detach subtask")
	}
	if n == 0 {
		return echo.NewHTTPError(http.StatusNotFound, "subtask not found")
	}

	return c.JSON(http.StatusOK, MessageResponse{Message: "subtask detached"})
}

// AddAssigneeRequest represents the request to add an assignee.
type AddAssigneeRequest struct {
	UserID string `json:"user_id"`
}

// AddAssignee adds an assignee to a task.
//
//	@Summary		Add assignee
//	@Description	Add a user as an assignee to a task.
//	@Tags			Task Assignees
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Project key"
//	@Param			taskNum		path		int					true	"Task number"
//	@Param			body		body		AddAssigneeRequest	true	"Assignee details"
//	@Success		201			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		409			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/assignees [post]
func (h *TaskHandler) AddAssignee(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	var req AddAssigneeRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	assigneeID, err := uuid.Parse(req.UserID)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid user_id")
	}

	ctx := c.Request().Context()

	// Get task
	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	// Check if already assigned
	isAssigned, err := h.store.IsTaskAssignee(ctx, store.IsTaskAssigneeParams{
		TaskID: task.ID,
		UserID: assigneeID,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to check assignee")
	}
	if isAssigned {
		return echo.NewHTTPError(http.StatusConflict, "user is already assigned")
	}

	// Get assignee user info for activity log
	assigneeUser, err := h.store.GetUserByID(ctx, assigneeID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "assignee user not found")
	}
	if err := h.ensureAssignable(ctx, projectID, assigneeID); err != nil {
		return err
	}

	// Add assignee
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		_, err := q.AddTaskAssignee(ctx, store.AddTaskAssigneeParams{
			TaskID:     task.ID,
			UserID:     assigneeID,
			AssignedBy: userID,
		})
		if err != nil {
			return err
		}
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.AssigneeAdded,
			ActorID:      userID,
			NewValue: map[string]interface{}{
				"user_id":    assigneeID.String(),
				"username":   assigneeUser.Username,
				"first_name": assigneeUser.FirstName,
				"last_name":  assigneeUser.LastName,
			},
		})
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add assignee")
	}

	h.notifyAssigned(ctx, requestBaseURL(c), userID, assigneeID, c.Request().Header.Get(auth.HeaderProjectKey), taskNum, task.Title)

	return c.JSON(http.StatusCreated, map[string]string{"message": "assignee added"})
}

// RemoveAssignee removes an assignee from a task.
//
//	@Summary		Remove assignee
//	@Description	Remove a user from a task's assignees.
//	@Tags			Task Assignees
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Param			userId		path		string	true	"User ID"
//	@Success		200			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/assignees/{userId} [delete]
func (h *TaskHandler) RemoveAssignee(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	assigneeIDStr := c.Param("userId")
	assigneeID, err := uuid.Parse(assigneeIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid user ID")
	}

	ctx := c.Request().Context()

	// Get task
	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	// Get assignee user info for activity log
	assigneeUser, err := h.store.GetUserByID(ctx, assigneeID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "assignee user not found")
	}

	// Remove assignee
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		err := q.RemoveTaskAssignee(ctx, store.RemoveTaskAssigneeParams{
			TaskID: task.ID,
			UserID: assigneeID,
		})
		if err != nil {
			return err
		}
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.AssigneeRemoved,
			ActorID:      userID,
			OldValue: map[string]interface{}{
				"user_id":    assigneeID.String(),
				"username":   assigneeUser.Username,
				"first_name": assigneeUser.FirstName,
				"last_name":  assigneeUser.LastName,
			},
		})
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove assignee")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "assignee removed"})
}

// FollowTask subscribes the current user to a task's notifications.
//
//	@Summary		Follow task
//	@Description	Follow a task to receive notifications on its activity.
//	@Tags			Task Followers
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Success		200			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/follow [post]
func (h *TaskHandler) FollowTask(c *echo.Context) error {
	return h.setFollowing(c, true)
}

// UnfollowTask unsubscribes the current user from a task's notifications.
//
//	@Summary		Unfollow task
//	@Description	Stop following a task.
//	@Tags			Task Followers
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Success		200			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/follow [delete]
func (h *TaskHandler) UnfollowTask(c *echo.Context) error {
	return h.setFollowing(c, false)
}

func (h *TaskHandler) setFollowing(c *echo.Context, follow bool) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNum, err := strconv.Atoi(c.Param("taskNum"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	ctx := c.Request().Context()

	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	if follow {
		err = h.store.FollowTask(ctx, store.FollowTaskParams{TaskID: task.ID, UserID: userID})
	} else {
		err = h.store.UnfollowTask(ctx, store.UnfollowTaskParams{TaskID: task.ID, UserID: userID})
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update follow status")
	}

	if follow {
		return c.JSON(http.StatusOK, map[string]string{"message": "task followed"})
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "task unfollowed"})
}

// AddLabelRequest represents the request to add a label.
type AddLabelRequest struct {
	LabelID string `json:"label_id"`
}

// AddLabel adds a label to a task.
//
//	@Summary		Add label to task
//	@Description	Add a project label to a task.
//	@Tags			Task Labels
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string			true	"Project key"
//	@Param			taskNum		path		int				true	"Task number"
//	@Param			body		body		AddLabelRequest	true	"Label details"
//	@Success		201			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		409			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/labels [post]
func (h *TaskHandler) AddLabel(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	var req AddLabelRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	labelID, err := uuid.Parse(req.LabelID)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid label_id")
	}

	ctx := c.Request().Context()

	// Get task
	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	// Check if label already on task
	hasLabel, err := h.store.HasTaskLabel(ctx, store.HasTaskLabelParams{
		TaskID:  task.ID,
		LabelID: labelID,
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to check label")
	}
	if hasLabel {
		return echo.NewHTTPError(http.StatusConflict, "label already on task")
	}

	// Get label info for activity log
	label, err := h.store.GetProjectLabelByID(ctx, labelID)
	if err != nil || label.ProjectID != projectID {
		return echo.NewHTTPError(http.StatusNotFound, "label not found")
	}

	// Add label
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		err := q.AddTaskLabel(ctx, store.AddTaskLabelParams{
			TaskID:  task.ID,
			LabelID: labelID,
			AddedBy: userID,
		})
		if err != nil {
			return err
		}
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.LabelAdded,
			ActorID:      userID,
			NewValue: map[string]interface{}{
				"label_id": labelID.String(),
				"name":     label.Name,
				"color":    label.Color,
			},
		})
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add label")
	}

	return c.JSON(http.StatusCreated, map[string]string{"message": "label added"})
}

// RemoveLabel removes a label from a task.
//
//	@Summary		Remove label from task
//	@Description	Remove a label from a task.
//	@Tags			Task Labels
//	@Produce		json
//	@Param			projectKey	path		string	true	"Project key"
//	@Param			taskNum		path		int		true	"Task number"
//	@Param			labelId		path		string	true	"Label ID"
//	@Success		200			{object}	MessageResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Failure		500			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/labels/{labelId} [delete]
func (h *TaskHandler) RemoveLabel(c *echo.Context) error {
	projectIDStr := c.Request().Header.Get(auth.HeaderProjectID)
	projectID, err := uuid.Parse(projectIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}

	userIDStr := c.Request().Header.Get(auth.HeaderUserID)
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	taskNumStr := c.Param("taskNum")
	taskNum, err := strconv.Atoi(taskNumStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	labelIDStr := c.Param("labelId")
	labelID, err := uuid.Parse(labelIDStr)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid label ID")
	}

	ctx := c.Request().Context()

	// Get task
	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}

	// Get label info for activity log
	label, err := h.store.GetProjectLabelByID(ctx, labelID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "label not found")
	}

	// Remove label
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		err := q.RemoveTaskLabel(ctx, store.RemoveTaskLabelParams{
			TaskID:  task.ID,
			LabelID: labelID,
		})
		if err != nil {
			return err
		}
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.LabelRemoved,
			ActorID:      userID,
			OldValue: map[string]interface{}{
				"label_id": labelID.String(),
				"name":     label.Name,
				"color":    label.Color,
			},
		})
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove label")
	}

	return c.JSON(http.StatusOK, map[string]string{"message": "label removed"})
}

// Helper functions

// MoveTaskRequest is the body for moving a single task.
type MoveTaskRequest struct {
	TargetProjectKey string `json:"target_project_key"`
}

// MoveTasksRequest is the body for moving multiple tasks.
type MoveTasksRequest struct {
	TargetProjectKey string `json:"target_project_key"`
	TaskNumbers      []int  `json:"task_numbers"`
}

// MoveTaskResult reports the outcome of moving one task in a bulk operation.
type MoveTaskResult struct {
	TaskNumber    int    `json:"task_number"`
	Success       bool   `json:"success"`
	NewTaskID     string `json:"new_task_id,omitempty"`
	NewTaskNumber int    `json:"new_task_number,omitempty"`
	Error         string `json:"error,omitempty"`
}

// MoveTasksResponse is the response body for a bulk move.
type MoveTasksResponse struct {
	Moved   int              `json:"moved"`
	Failed  int              `json:"failed"`
	Results []MoveTaskResult `json:"results"`
}

// DeleteTasksRequest is the body for deleting multiple tasks.
type DeleteTasksRequest struct {
	TaskNumbers []int `json:"task_numbers"`
}

// DeleteTaskResult reports the outcome of deleting one task in a bulk operation.
type DeleteTaskResult struct {
	TaskNumber int    `json:"task_number"`
	Success    bool   `json:"success"`
	Error      string `json:"error,omitempty"`
}

// DeleteTasksResponse is the response body for a bulk delete.
type DeleteTasksResponse struct {
	Deleted int                `json:"deleted"`
	Failed  int                `json:"failed"`
	Results []DeleteTaskResult `json:"results"`
}

// resolveMoveTarget looks up the destination project by key and verifies the
// caller may move tasks into it: site admins are always allowed, otherwise the
// caller must be a member of the destination project.
func (h *TaskHandler) resolveMoveTarget(ctx context.Context, c *echo.Context, targetKey string, userID uuid.UUID) (store.Project, error) {
	if targetKey == "" {
		return store.Project{}, echo.NewHTTPError(http.StatusBadRequest, "target_project_key is required")
	}
	dest, err := h.store.GetProjectByKey(ctx, targetKey)
	if err != nil {
		return store.Project{}, echo.NewHTTPError(http.StatusNotFound, "target project not found")
	}
	if grant, ok := auth.PATGrantFromContext(ctx); ok {
		if !grant.AllowsProject(dest.ID) {
			return store.Project{}, echo.NewHTTPError(http.StatusNotFound, "target project not found")
		}
		if !grant.AllowsInProject(auth.PATTasks, auth.PATWrite, dest.ID) {
			return store.Project{}, echo.NewHTTPError(http.StatusForbidden, "token has read-only access to the target project")
		}
	}
	if c.Request().Header.Get(auth.HeaderProjectID) == dest.ID.String() {
		return store.Project{}, echo.NewHTTPError(http.StatusBadRequest, "task is already in this project")
	}
	if dest.Disabled {
		return store.Project{}, echo.NewHTTPError(http.StatusForbidden, "target project is disabled (read-only)")
	}
	if c.Request().Header.Get(auth.HeaderUserType) != "admin" {
		role, err := h.store.GetEffectiveProjectRole(ctx, store.GetEffectiveProjectRoleParams{
			ProjectID: dest.ID,
			UserID:    userID,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return store.Project{}, echo.NewHTTPError(http.StatusForbidden, "not a member of the target project")
		}
		if err != nil {
			return store.Project{}, echo.NewHTTPError(http.StatusInternalServerError, "failed to check membership")
		}
		if role == "guest" {
			return store.Project{}, echo.NewHTTPError(http.StatusForbidden, "guests can't move tasks into the target project")
		}
	}
	return dest, nil
}

const errMoveNotAllowed = "only admins or the task creator can move this task"

// canMoveOut mirrors the delete rule, so a move can't be used to remove others' tasks.
func canMoveOut(role string, createdBy, userID uuid.UUID) bool {
	return role == "admin" || createdBy == userID
}

// pickEntryState returns the default state when it is an entry state, else the
// first entry state by position. states must be ordered by position.
func pickEntryState(states []store.ProjectState, entry map[uuid.UUID]bool) (store.ProjectState, bool) {
	for _, s := range states {
		if s.IsDefault && entry[s.ID] {
			return s, true
		}
	}
	for _, s := range states {
		if entry[s.ID] {
			return s, true
		}
	}
	return store.ProjectState{}, false
}

// destEntryState returns the state moved tasks must land in when dest enforces
// a workflow, or nil when it does not.
func destEntryState(ctx context.Context, q store.Querier, projectID uuid.UUID) (*store.ProjectState, error) {
	on, err := workflow.Enabled(ctx, q, projectID)
	if err != nil || !on {
		return nil, err
	}
	wfStates, err := q.ListWorkflowStates(ctx, projectID)
	if err != nil {
		return nil, err
	}
	entry := make(map[uuid.UUID]bool, len(wfStates))
	for _, ws := range wfStates {
		if ws.IsEntry {
			entry[ws.StateID] = true
		}
	}
	states, err := q.ListProjectStates(ctx, projectID)
	if err != nil {
		return nil, err
	}
	st, ok := pickEntryState(states, entry)
	if !ok {
		return nil, &workflow.Error{Status: http.StatusUnprocessableEntity, Message: "the target project's workflow has no entry state to move tasks into"}
	}
	return &st, nil
}

var errTaskGone = errors.New("task not found")

// lockTaskByNumber row-locks the task in q's transaction and returns it as read after the lock,
// so checks run against the version the write replaces. errTaskGone if it left the project.
func lockTaskByNumber(ctx context.Context, q *store.Queries, projectID uuid.UUID, num int32) (store.GetTaskByProjectAndNumberRow, error) {
	params := store.GetTaskByProjectAndNumberParams{ProjectID: projectID, TaskNumber: num}
	t, err := q.GetTaskByProjectAndNumber(ctx, params)
	if err != nil {
		return t, errTaskGone
	}
	if _, err := q.LockTask(ctx, store.LockTaskParams{ID: t.ID, ProjectID: projectID}); err != nil {
		return t, errTaskGone
	}
	locked, err := q.GetTaskByProjectAndNumber(ctx, params)
	if err != nil || locked.ID != t.ID {
		return locked, errTaskGone
	}
	return locked, nil
}

// moveFailure maps a moveTaskTx error to the status and message the caller sees.
func moveFailure(err error) (int, string) {
	var wfErr *workflow.Error
	if errors.As(err, &wfErr) {
		return wfErr.Status, wfErr.Message
	}
	if errors.Is(err, errTaskGone) {
		return http.StatusNotFound, "task not found"
	}
	return http.StatusInternalServerError, "failed to move task"
}

type movedTask struct {
	row        store.MoveTaskRow
	oldNumber  int32
	oldStateID uuid.UUID
	oldState   string
	newState   string
}

// moveTaskTx moves a task, remapping state and labels and dropping cycle/module links and
// blocker and subtask links that would span workspaces. It returns the new task number.
func (h *TaskHandler) moveTaskTx(ctx context.Context, task store.GetTaskByProjectAndNumberRow, dest store.Project, actorID uuid.UUID, baseURL string) (int32, error) {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	if err := q.LockTaskBlockers(ctx); err != nil {
		return 0, err
	}
	task, err = lockTaskByNumber(ctx, q, task.ProjectID, task.TaskNumber)
	if err != nil {
		return 0, err
	}

	entry, err := destEntryState(ctx, q, dest.ID)
	if err != nil {
		return 0, err
	}

	parent, newState, err := h.moveOneWithinTx(ctx, q, task.ID, task.StateName, dest, entry, actorID)
	if err != nil {
		return 0, err
	}
	newNumber := parent.TaskNumber
	entered := []movedTask{{row: parent, oldNumber: task.TaskNumber, oldStateID: task.StateID, oldState: task.StateName, newState: newState}}

	// Subtasks of the same project move along and keep their parent link; ones in other
	// projects stay put. GetNextTaskNumber sees prior uncommitted moves in this tx.
	children, err := q.ListSubtaskIDsForMove(ctx, store.ListSubtaskIDsForMoveParams{ParentID: task.ID, ProjectID: task.ProjectID})
	if err != nil {
		return 0, err
	}
	for _, child := range children {
		moved, newState, err := h.moveOneWithinTx(ctx, q, child.ID, child.StateName, dest, entry, actorID)
		if err != nil {
			return 0, err
		}
		entered = append(entered, movedTask{row: moved, oldNumber: child.TaskNumber, oldStateID: child.StateID, oldState: child.StateName, newState: newState})
	}

	movedIDs := make([]uuid.UUID, len(entered))
	for i, m := range entered {
		movedIDs[i] = m.row.ID
	}
	if err := q.DeleteCrossWorkspaceBlockerLinks(ctx, movedIDs); err != nil {
		return 0, err
	}
	if err := q.DetachCrossWorkspaceSubtasks(ctx, movedIDs); err != nil {
		return 0, err
	}

	feed := h.activityService.Feed(q)
	for _, m := range entered {
		feed.Log(ctx, activity.LogActivityParams{
			TaskID:       m.row.ID,
			ActivityType: activity.TaskMoved,
			ActorID:      actorID,
			FromProjectID: task.ProjectID,
			OldValue: map[string]interface{}{
				"project_key": task.ProjectKey,
				"task_id":     task.ProjectKey + "-" + strconv.Itoa(int(m.oldNumber)),
				"state_id":    m.oldStateID.String(),
				"state_name":  m.oldState,
			},
			NewValue: map[string]interface{}{
				"project_key": dest.ProjectKey,
				"task_id":     dest.ProjectKey + "-" + strconv.Itoa(int(m.row.TaskNumber)),
				"state_id":    m.row.StateID.String(),
				"state_name":  m.newState,
			},
		})
	}
	if err := feed.Err(); err != nil {
		return 0, err
	}
	if err := tx.Commit(ctx); err != nil {
		return 0, err
	}
	feed.Notify()

	for _, m := range entered {
		h.applyWorkflowOnEnter(ctx, baseURL, dest.ID, dest.ProjectKey, m.row.ID, int(m.row.TaskNumber), m.row.Title, m.row.StateID, actorID)
		h.applyWorkflowAutoAdvance(ctx, baseURL, dest.ID, dest.ProjectKey, m.row.ID, int(m.row.TaskNumber), m.row.Title, m.row.StateID, actorID)
	}

	return newNumber, nil
}

// moveOneWithinTx moves a single task to dest within an existing transaction:
// lands it in entry (when set) or remaps its state by name, remaps labels and
// drops cycle/module links. The task's parent_task_id is preserved.
func (h *TaskHandler) moveOneWithinTx(ctx context.Context, q *store.Queries, taskID uuid.UUID, stateName string, dest store.Project, entry *store.ProjectState, actorID uuid.UUID) (store.MoveTaskRow, string, error) {
	var newStateID uuid.UUID
	var newStateName string
	if entry != nil {
		newStateID, newStateName = entry.ID, entry.Name
	} else if st, err := q.GetProjectStateByProjectAndName(ctx, store.GetProjectStateByProjectAndNameParams{
		ProjectID: dest.ID,
		Name:      stateName,
	}); err == nil {
		newStateID, newStateName = st.ID, st.Name
	} else {
		def, err := q.GetDefaultProjectState(ctx, dest.ID)
		if err != nil {
			return store.MoveTaskRow{}, "", err
		}
		newStateID, newStateName = def.ID, def.Name
	}

	nextNumber, err := q.GetNextTaskNumber(ctx, dest.ID)
	if err != nil {
		return store.MoveTaskRow{}, "", err
	}

	moved, err := q.MoveTask(ctx, store.MoveTaskParams{
		ID:         taskID,
		ProjectID:  dest.ID,
		TaskNumber: nextNumber,
		StateID:    newStateID,
	})
	if err != nil {
		return store.MoveTaskRow{}, "", err
	}

	// Drop project-scoped cycle/module associations.
	if err := q.DeleteTaskCycleLinks(ctx, taskID); err != nil {
		return store.MoveTaskRow{}, "", err
	}
	if err := q.DeleteTaskModuleLinks(ctx, taskID); err != nil {
		return store.MoveTaskRow{}, "", err
	}

	// Remap labels by name: drop the source labels, re-add matching ones from
	// the destination project. Unmatched labels are silently dropped.
	labels, err := q.ListTaskLabels(ctx, taskID)
	if err != nil {
		return store.MoveTaskRow{}, "", err
	}
	for _, l := range labels {
		if err := q.RemoveTaskLabel(ctx, store.RemoveTaskLabelParams{
			TaskID:  taskID,
			LabelID: l.LabelID,
		}); err != nil {
			return store.MoveTaskRow{}, "", err
		}
		destLabel, err := q.GetProjectLabelByProjectAndName(ctx, store.GetProjectLabelByProjectAndNameParams{
			ProjectID: dest.ID,
			Name:      l.Name,
		})
		if err != nil {
			continue
		}
		if err := q.AddTaskLabel(ctx, store.AddTaskLabelParams{
			TaskID:  taskID,
			LabelID: destLabel.ID,
			AddedBy: actorID,
		}); err != nil {
			return store.MoveTaskRow{}, "", err
		}
	}

	return moved, newStateName, nil
}

// MoveTask moves a single task to another project.
//
//	@Summary		Move task
//	@Description	Move a task to a different project, assigning a new task number and remapping state/labels.
//	@Tags			Tasks
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string			true	"Source project key"
//	@Param			taskNum		path		int				true	"Task number"
//	@Param			body		body		MoveTaskRequest	true	"Target project"
//	@Success		200			{object}	TaskResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		403			{object}	ErrorResponse
//	@Failure		404			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/{taskNum}/move [post]
func (h *TaskHandler) MoveTask(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	taskNum, err := strconv.Atoi(c.Param("taskNum"))
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid task number")
	}

	var req MoveTaskRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}

	ctx := c.Request().Context()

	dest, err := h.resolveMoveTarget(ctx, c, req.TargetProjectKey, userID)
	if err != nil {
		return err
	}

	task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
		ProjectID:  projectID,
		TaskNumber: int32(taskNum),
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "task not found")
	}
	if task.ParentInProject {
		return echo.NewHTTPError(http.StatusBadRequest, "cannot move a subtask; move its parent task instead")
	}
	if !canMoveOut(c.Request().Header.Get(auth.HeaderProjectRole), task.CreatedBy, userID) {
		return echo.NewHTTPError(http.StatusForbidden, errMoveNotAllowed)
	}

	newNumber, err := h.moveTaskTx(ctx, task, dest, userID, requestBaseURL(c))
	if err != nil {
		return echo.NewHTTPError(moveFailure(err))
	}

	// Return the moved task in its new project context.
	fullTask, err := h.store.GetTaskByID(ctx, task.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load moved task")
	}
	assignees := h.getTaskAssignees(ctx, task.ID)
	labels := h.getTaskLabels(ctx, task.ID)

	return h.respondTaskWithParent(c, http.StatusOK, TaskResponse{
		ID:               fullTask.ID,
		ProjectKey:       dest.ProjectKey,
		TaskNumber:       int(newNumber),
		TaskID:           dest.ProjectKey + "-" + strconv.Itoa(int(newNumber)),
		Title:            fullTask.Title,
		Description:      textToStringPtr(fullTask.Description),
		StateID:          fullTask.StateID,
		StateName:        fullTask.StateName,
		StateType:        fullTask.StateType,
		StateColor:       textToString(fullTask.StateColor, "#6B7280"),
		Priority:         int(fullTask.Priority),
		Estimate:         pgInt4ToIntPtr(fullTask.Estimate),
		StartDate:        timestamptzToTimePtr(fullTask.StartDate),
		DueDate:          timestamptzToTimePtr(fullTask.DueDate),
		CreatedBy:        fullTask.CreatedBy,
		CreatorUsername:  fullTask.CreatorUsername,
		CreatorFirstName: fullTask.CreatorFirstName,
		CreatorLastName:  fullTask.CreatorLastName,
		CreatorAvatarURL: textToStringPtr(fullTask.CreatorAvatarUrl),
		Assignees:        assignees,
		Labels:           labels,
		SubtaskCount:     int(fullTask.SubtaskCount),
		CommentCount:     int(fullTask.CommentCount),
		CreatedAt:        fullTask.CreatedAt.Time,
		UpdatedAt:        fullTask.UpdatedAt.Time,
	})
}

// MoveTasks moves multiple tasks to another project, best-effort per task.
//
//	@Summary		Bulk move tasks
//	@Description	Move multiple tasks to a different project. Each task is moved independently; failures do not roll back successful moves.
//	@Tags			Tasks
//	@Accept			json
//	@Produce		json
//	@Param			projectKey	path		string				true	"Source project key"
//	@Param			body		body		MoveTasksRequest	true	"Target project and task numbers"
//	@Success		200			{object}	MoveTasksResponse
//	@Failure		400			{object}	ErrorResponse
//	@Failure		403			{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{projectKey}/tasks/move [post]
func (h *TaskHandler) MoveTasks(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	var req MoveTasksRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.TaskNumbers) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "task_numbers is required")
	}

	ctx := c.Request().Context()

	dest, err := h.resolveMoveTarget(ctx, c, req.TargetProjectKey, userID)
	if err != nil {
		return err
	}
	role := c.Request().Header.Get(auth.HeaderProjectRole)

	resp := MoveTasksResponse{Results: make([]MoveTaskResult, 0, len(req.TaskNumbers))}
	for _, num := range req.TaskNumbers {
		result := MoveTaskResult{TaskNumber: num}
		task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
			ProjectID:  projectID,
			TaskNumber: int32(num),
		})
		if err != nil {
			result.Error = "task not found"
			resp.Failed++
			resp.Results = append(resp.Results, result)
			continue
		}
		if task.ParentInProject {
			result.Error = "cannot move a subtask; move its parent task instead"
			resp.Failed++
			resp.Results = append(resp.Results, result)
			continue
		}
		if !canMoveOut(role, task.CreatedBy, userID) {
			result.Error = errMoveNotAllowed
			resp.Failed++
			resp.Results = append(resp.Results, result)
			continue
		}
		newNumber, err := h.moveTaskTx(ctx, task, dest, userID, requestBaseURL(c))
		if err != nil {
			_, result.Error = moveFailure(err)
			resp.Failed++
			resp.Results = append(resp.Results, result)
			continue
		}
		result.Success = true
		result.NewTaskNumber = int(newNumber)
		result.NewTaskID = dest.ProjectKey + "-" + strconv.Itoa(int(newNumber))
		resp.Moved++
		resp.Results = append(resp.Results, result)
	}

	return c.JSON(http.StatusOK, resp)
}

// DeleteTasks soft-deletes multiple top-level tasks (and cascades to their
// subtasks). Admin-only; the route is guarded by the admin project-role
// middleware. Subtasks cannot be targeted directly — delete the parent instead.
//
//	@Summary		Delete multiple tasks
//	@Description	Soft-deletes the given tasks and their subtasks. Admin only.
//	@Tags			Tasks
//	@Accept			json
//	@Produce		json
//	@Param			key		path		string				true	"Project key"
//	@Param			body	body		DeleteTasksRequest	true	"Task numbers to delete"
//	@Success		200		{object}	DeleteTasksResponse
//	@Failure		400		{object}	ErrorResponse
//	@Security		BearerAuth
//	@Router			/projects/{key}/tasks/delete [post]
func (h *TaskHandler) DeleteTasks(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}

	var req DeleteTasksRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	if len(req.TaskNumbers) == 0 {
		return echo.NewHTTPError(http.StatusBadRequest, "task_numbers is required")
	}

	ctx := c.Request().Context()

	resp := DeleteTasksResponse{Results: make([]DeleteTaskResult, 0, len(req.TaskNumbers))}
	for _, num := range req.TaskNumbers {
		result := DeleteTaskResult{TaskNumber: num}

		task, err := h.store.GetTaskByProjectAndNumber(ctx, store.GetTaskByProjectAndNumberParams{
			ProjectID:  projectID,
			TaskNumber: int32(num),
		})
		if err != nil {
			result.Error = "task not found"
			resp.Failed++
			resp.Results = append(resp.Results, result)
			continue
		}

		if err := h.deleteTaskTx(ctx, task, userID); err != nil {
			result.Error = "failed to delete task"
			resp.Failed++
			resp.Results = append(resp.Results, result)
			continue
		}

		result.Success = true
		resp.Deleted++
		resp.Results = append(resp.Results, result)
	}

	return c.JSON(http.StatusOK, resp)
}

// deleteTaskTx soft-deletes a task and its subtasks in one transaction, logging the
// deletion. Subtasks in other projects become top-level tasks instead.
func (h *TaskHandler) deleteTaskTx(ctx context.Context, task store.GetTaskByProjectAndNumberRow, actorID uuid.UUID) error {
	return inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		if err := q.SoftDeleteTask(ctx, task.ID); err != nil {
			return err
		}
		subtasks, err := q.CascadeSoftDeleteSubtasks(ctx, store.CascadeSoftDeleteSubtasksParams{ParentID: task.ID, ProjectID: task.ProjectID})
		if err != nil {
			return err
		}
		if err := q.DetachSubtasksInOtherProjects(ctx, store.DetachSubtasksInOtherProjectsParams{ParentID: task.ID, ProjectID: task.ProjectID}); err != nil {
			return err
		}
		feed.Log(ctx, deletedActivity(task.ID, actorID, task.Title, task.Description, task.StateID, task.Priority))
		// Subtasks went with their parent, so only the parent's deletion notifies.
		for _, st := range subtasks {
			feed.Log(activity.WithoutNotifications(ctx), deletedActivity(st.ID, actorID, st.Title, st.Description, st.StateID, st.Priority))
		}
		return nil
	})
}

func deletedActivity(taskID, actorID uuid.UUID, title string, description pgtype.Text, stateID uuid.UUID, priority int32) activity.LogActivityParams {
	return activity.LogActivityParams{
		TaskID:       taskID,
		ActivityType: activity.TaskDeleted,
		ActorID:      actorID,
		OldValue: map[string]interface{}{
			"title":       title,
			"description": textToStringPtr(description),
			"state_id":    stateID.String(),
			"priority":    priority,
		},
	}
}

func (h *TaskHandler) getTaskAssignees(ctx context.Context, taskID uuid.UUID) []AssigneeResponse {
	assignees, err := h.store.ListTaskAssignees(ctx, taskID)
	if err != nil {
		return []AssigneeResponse{}
	}

	result := make([]AssigneeResponse, len(assignees))
	for i, a := range assignees {
		result[i] = AssigneeResponse{
			ID:        a.ID,
			UserID:    a.UserID,
			Username:  a.Username,
			Email:     a.Email,
			FirstName: a.FirstName,
			LastName:  a.LastName,
			AvatarURL: textToStringPtr(a.AvatarUrl),
		}
	}
	return result
}

func (h *TaskHandler) getTaskFollowers(ctx context.Context, taskID uuid.UUID) []FollowerResponse {
	followers, err := h.store.ListTaskFollowers(ctx, taskID)
	if err != nil {
		return []FollowerResponse{}
	}

	result := make([]FollowerResponse, len(followers))
	for i, f := range followers {
		result[i] = FollowerResponse{
			UserID:    f.UserID,
			Username:  f.Username,
			FirstName: f.FirstName,
			LastName:  f.LastName,
			AvatarURL: textToStringPtr(f.AvatarUrl),
		}
	}
	return result
}

// requestBaseURL extracts the base URL from the request (e.g. "https://bureaucat.example.com").
func requestBaseURL(c *echo.Context) string {
	if c.Request().Host == "" {
		return ""
	}
	scheme := "https"
	if c.Request().TLS == nil {
		if proto := c.Request().Header.Get("X-Forwarded-Proto"); proto != "" {
			scheme = proto
		} else {
			scheme = "http"
		}
	}
	return scheme + "://" + c.Request().Host
}

func (h *TaskHandler) getTaskLabels(ctx context.Context, taskID uuid.UUID) []TaskLabelInfo {
	labels, err := h.store.ListTaskLabels(ctx, taskID)
	if err != nil {
		return []TaskLabelInfo{}
	}

	result := make([]TaskLabelInfo, len(labels))
	for i, l := range labels {
		result[i] = TaskLabelInfo{
			ID:    l.LabelID,
			Name:  l.Name,
			Color: textToString(l.Color, "#3B82F6"),
		}
	}
	return result
}

// notifyAssigned sends the task-assigned notification unless users assign themselves.
func (h *TaskHandler) notifyAssigned(ctx context.Context, baseURL string, actorID, assigneeID uuid.UUID, projectKey string, taskNum int, title string) {
	if h.notificationService == nil || assigneeID == actorID || activity.Silent(ctx) {
		return
	}
	actorUser, _ := h.store.GetUserByID(ctx, actorID)
	actorName := actorUser.FirstName + " " + actorUser.LastName
	if actorName == " " {
		actorName = actorUser.Username
	}
	if auth.ViaFromContext(ctx) == auth.ViaWorkflow {
		actorName = "Workflow Engine"
	}
	h.notificationService.Notify(ctx, notifier.Notification{
		Event:       notifier.EventTaskAssigned,
		RecipientID: assigneeID,
		ActorName:   actorName,
		ProjectKey:  projectKey,
		TaskNumber:  taskNum,
		TaskTitle:   title,
		BaseURL:     baseURL,
	})
}

// applyWorkflowOnEnter runs the state's workflow actions (best-effort). They are
// logged with via=workflow; actorID stays as the user whose move triggered them.
func (h *TaskHandler) applyWorkflowOnEnter(ctx context.Context, baseURL string, projectID uuid.UUID, projectKey string, taskID uuid.UUID, taskNum int, title string, stateID, actorID uuid.UUID) {
	ctx = auth.WithVia(ctx, auth.ViaWorkflow)
	var added []uuid.UUID
	err := inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		var removed []uuid.UUID
		var err error
		added, removed, err = workflow.ApplyOnEnter(ctx, q, projectID, taskID, stateID, actorID)
		if err != nil {
			return err
		}
		for _, id := range added {
			u, _ := q.GetUserByID(ctx, id)
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       taskID,
				ActivityType: activity.AssigneeAdded,
				ActorID:      actorID,
				NewValue: map[string]interface{}{
					"user_id":    id.String(),
					"username":   u.Username,
					"first_name": u.FirstName,
					"last_name":  u.LastName,
				},
			})
		}
		for _, id := range removed {
			u, _ := q.GetUserByID(ctx, id)
			feed.Log(ctx, activity.LogActivityParams{
				TaskID:       taskID,
				ActivityType: activity.AssigneeRemoved,
				ActorID:      actorID,
				OldValue: map[string]interface{}{
					"user_id":    id.String(),
					"username":   u.Username,
					"first_name": u.FirstName,
					"last_name":  u.LastName,
				},
			})
		}
		return nil
	})
	if err != nil {
		log.Printf("workflow: failed to run on-enter actions for task %s: %v", taskID, err)
		return
	}
	for _, id := range added {
		h.notifyAssigned(ctx, baseURL, actorID, id, projectKey, taskNum, title)
	}
}

// applyWorkflowAutoAdvance follows stateID's automatic transition (best-effort).
// The target's own automatic transition is not followed, so it moves one hop at most.
func (h *TaskHandler) applyWorkflowAutoAdvance(ctx context.Context, baseURL string, projectID uuid.UUID, projectKey string, taskID uuid.UUID, taskNum int, title string, stateID, actorID uuid.UUID) {
	to, ok, err := workflow.AutoAdvance(ctx, h.store, projectID, taskID, stateID)
	if err != nil || !ok {
		return
	}
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		if _, err := q.UpdateTask(ctx, store.UpdateTaskParams{ID: taskID, ProjectID: projectID, StateID: pgtype.UUID{Bytes: to, Valid: true}}); err != nil {
			return err
		}
		fromState, _ := q.GetProjectStateByID(ctx, stateID)
		toState, _ := q.GetProjectStateByID(ctx, to)
		feed.Log(auth.WithVia(ctx, auth.ViaWorkflow), activity.LogActivityParams{
			TaskID:       taskID,
			ActivityType: activity.StateChanged,
			ActorID:      actorID,
			OldValue:     map[string]interface{}{"state_id": stateID.String(), "name": fromState.Name},
			NewValue:     map[string]interface{}{"state_id": to.String(), "name": toState.Name},
		})
		return nil
	})
	if err != nil {
		log.Printf("workflow: failed to auto-advance task %s: %v", taskID, err)
		return
	}
	h.applyWorkflowOnEnter(ctx, baseURL, projectID, projectKey, taskID, taskNum, title, to, actorID)
}

func workflowHTTPError(err error) error {
	var wfErr *workflow.Error
	if errors.As(err, &wfErr) {
		return echo.NewHTTPError(wfErr.Status, wfErr.Message)
	}
	return echo.NewHTTPError(http.StatusInternalServerError, "failed to check workflow rules")
}
