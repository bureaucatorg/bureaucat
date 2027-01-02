package handlers

import (
	"errors"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

const maxTaskLinks = 50

// TaskPullRequestResponse is a pull/merge request linked to a task by its key.
type TaskPullRequestResponse struct {
	ID           uuid.UUID `json:"id"`
	Provider     string    `json:"provider"`
	Repo         string    `json:"repo"`
	Number       int       `json:"number"`
	Title        string    `json:"title"`
	URL          string    `json:"url"`
	SourceBranch string    `json:"source_branch"`
	TargetBranch string    `json:"target_branch"`
	State        string    `json:"state"`
	Author       string    `json:"author,omitempty"`
	UpdatedAt    time.Time `json:"updated_at"`
	LinkedAt     time.Time `json:"linked_at"`
}

// TaskPullRequestsResponse lists a task's linked PRs and the ones unlinked by hand.
// Connected is false when no forge connection covers the project.
type TaskPullRequestsResponse struct {
	Connected            bool                      `json:"connected"`
	PullRequests         []TaskPullRequestResponse `json:"pull_requests"`
	UnlinkedPullRequests []TaskPullRequestResponse `json:"unlinked_pull_requests"`
}

// TaskLinkResponse is a manually added link. PR is set when the URL is a pull
// request a workspace connection has delivered.
type TaskLinkResponse struct {
	ID        uuid.UUID          `json:"id"`
	URL       string             `json:"url"`
	Title     string             `json:"title"`
	CreatedAt time.Time          `json:"created_at"`
	PR        *TaskLinkPRDetails `json:"pull_request,omitempty"`
}

// TaskLinkPRDetails is the live state of a linked pull request.
type TaskLinkPRDetails struct {
	Provider string `json:"provider"`
	Repo     string `json:"repo"`
	Number   int    `json:"number"`
	State    string `json:"state"`
}

// CreateTaskLinkRequest adds a manual link.
type CreateTaskLinkRequest struct {
	URL   string `json:"url"`
	Title string `json:"title"`
}

// ProjectGitSettingsResponse is the project's auto-close configuration.
type ProjectGitSettingsResponse struct {
	AutoClose    bool               `json:"auto_close"`
	CloseStateID *uuid.UUID         `json:"close_state_id"`
	Errors       []GitErrorResponse `json:"errors"`
}

// UpdateProjectGitSettingsRequest replaces the auto-close configuration.
type UpdateProjectGitSettingsRequest struct {
	AutoClose    bool    `json:"auto_close"`
	CloseStateID *string `json:"close_state_id"`
}

// ListTaskPullRequests returns the pull requests linked to a task.
//
//	@Summary	List task pull requests
//	@Tags		Git
//	@Produce	json
//	@Param		projectKey	path		string	true	"Project key"
//	@Param		taskNum		path		int		true	"Task number"
//	@Success	200			{object}	TaskPullRequestsResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/tasks/{taskNum}/pull_requests [get]
func (h *TaskHandler) ListTaskPullRequests(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	rows, err := h.store.ListTaskPullRequests(ctx, task.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list pull requests")
	}
	connected, err := h.store.ProjectHasGitConnection(ctx, task.ProjectID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to check git connections")
	}
	resp := TaskPullRequestsResponse{
		Connected:            connected,
		PullRequests:         []TaskPullRequestResponse{},
		UnlinkedPullRequests: []TaskPullRequestResponse{},
	}
	// Rows come back grouped by URL for deduplication; show them in link order.
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].LinkedAt.Time.Before(rows[j].LinkedAt.Time) })
	for _, r := range rows {
		pr := TaskPullRequestResponse{
			ID:           r.ID,
			Provider:     r.Provider,
			Repo:         r.RepoName,
			Number:       int(r.Number),
			Title:        r.Title,
			URL:          r.Url,
			SourceBranch: r.SourceBranch,
			TargetBranch: r.TargetBranch,
			State:        r.State,
			Author:       r.Author,
			UpdatedAt:    r.ForgeUpdatedAt.Time,
			LinkedAt:     r.LinkedAt.Time,
		}
		if r.UnlinkedAt.Valid {
			resp.UnlinkedPullRequests = append(resp.UnlinkedPullRequests, pr)
		} else {
			resp.PullRequests = append(resp.PullRequests, pr)
		}
	}
	return c.JSON(http.StatusOK, resp)
}

// UnlinkTaskPullRequest removes an automatic PR link by hand. Webhooks won't link it again and auto-close isn't run.
//
//	@Summary	Unlink task pull request
//	@Tags		Git
//	@Param		projectKey		path	string	true	"Project key"
//	@Param		taskNum			path	int		true	"Task number"
//	@Param		pullRequestId	path	string	true	"Pull request ID"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/tasks/{taskNum}/pull_requests/{pullRequestId} [delete]
func (h *TaskHandler) UnlinkTaskPullRequest(c *echo.Context) error {
	return h.setTaskPullRequestLinked(c, false)
}

// RestoreTaskPullRequest brings back a PR link that was unlinked by hand. Auto-close isn't run.
//
//	@Summary	Restore task pull request
//	@Tags		Git
//	@Param		projectKey		path	string	true	"Project key"
//	@Param		taskNum			path	int		true	"Task number"
//	@Param		pullRequestId	path	string	true	"Pull request ID"
//	@Success	204
//	@Failure	404	{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/tasks/{taskNum}/pull_requests/{pullRequestId}/restore [post]
func (h *TaskHandler) RestoreTaskPullRequest(c *echo.Context) error {
	return h.setTaskPullRequestLinked(c, true)
}

func (h *TaskHandler) setTaskPullRequestLinked(c *echo.Context, linked bool) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	prID, err := uuid.Parse(c.Param("pullRequestId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "pull request not found")
	}
	ctx := c.Request().Context()
	pr, err := h.store.GetTaskPullRequest(ctx, store.GetTaskPullRequestParams{TaskID: task.ID, PullRequestID: prID})
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(http.StatusNotFound, "pull request not found")
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to load pull request")
	}

	entry := activity.LogActivityParams{TaskID: task.ID, ActorID: userID}
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		var changed int64
		var err error
		if linked {
			changed, err = q.RestoreTaskPullRequestByURL(ctx, store.RestoreTaskPullRequestByURLParams{TaskID: task.ID, Url: pr.Url})
			entry.ActivityType = activity.PRLinked
			entry.NewValue = pullRequestValue(pr, "")
		} else {
			changed, err = q.UnlinkTaskPullRequestByURL(ctx, store.UnlinkTaskPullRequestByURLParams{TaskID: task.ID, Url: pr.Url})
			entry.ActivityType = activity.PRUnlinked
			entry.OldValue = pullRequestValue(pr, "")
		}
		if err != nil {
			return err
		}
		if changed > 0 {
			feed.Log(activity.WithoutNotifications(ctx), entry)
		}
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to update pull request link")
	}
	return c.NoContent(http.StatusNoContent)
}

// ListTaskLinks returns a task's manual links.
//
//	@Summary	List task links
//	@Tags		Git
//	@Produce	json
//	@Param		projectKey	path		string	true	"Project key"
//	@Param		taskNum		path		int		true	"Task number"
//	@Success	200			{array}		TaskLinkResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/tasks/{taskNum}/links [get]
func (h *TaskHandler) ListTaskLinks(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}
	ctx := c.Request().Context()
	links, err := h.store.ListTaskLinks(ctx, task.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to list links")
	}
	prs := map[string]store.ListPullRequestsByURLsRow{}
	if len(links) > 0 {
		project, err := h.store.GetProjectByID(ctx, task.ProjectID)
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to load project")
		}
		urls := make([]string, len(links))
		for i, l := range links {
			urls[i] = l.Url
		}
		rows, err := h.store.ListPullRequestsByURLs(ctx, store.ListPullRequestsByURLsParams{WorkspaceID: project.WorkspaceID, Urls: urls})
		if err != nil {
			return echo.NewHTTPError(http.StatusInternalServerError, "failed to look up pull requests")
		}
		for _, r := range rows {
			prs[r.Url] = r
		}
	}
	out := make([]TaskLinkResponse, len(links))
	for i, l := range links {
		out[i] = TaskLinkResponse{ID: l.ID, URL: l.Url, Title: l.Title, CreatedAt: l.CreatedAt.Time}
		if pr, ok := prs[l.Url]; ok {
			out[i].PR = &TaskLinkPRDetails{Provider: pr.Provider, Repo: pr.RepoName, Number: int(pr.Number), State: pr.State}
		}
	}
	return c.JSON(http.StatusOK, out)
}

func normalizeLinkURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 2048 {
		return "", errors.New("url must be 1-2048 characters")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", errors.New("url must be an http(s) address")
	}
	return u.String(), nil
}

// CreateTaskLink adds a manual link to a task.
//
//	@Summary	Add task link
//	@Tags		Git
//	@Accept		json
//	@Produce	json
//	@Param		projectKey	path		string					true	"Project key"
//	@Param		taskNum		path		int						true	"Task number"
//	@Param		body		body		CreateTaskLinkRequest	true	"Link"
//	@Success	201			{object}	TaskLinkResponse
//	@Failure	409			{object}	ErrorResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/tasks/{taskNum}/links [post]
func (h *TaskHandler) CreateTaskLink(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	var req CreateTaskLinkRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	link, err := normalizeLinkURL(req.URL)
	if err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	title := strings.TrimSpace(req.Title)
	if utf8.RuneCountInString(title) > 255 {
		return echo.NewHTTPError(http.StatusBadRequest, "title must be at most 255 characters")
	}

	ctx := c.Request().Context()
	count, err := h.store.CountTaskLinks(ctx, task.ID)
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add link")
	}
	if count >= maxTaskLinks {
		return echo.NewHTTPError(http.StatusBadRequest, "a task can have at most 50 links")
	}
	var row store.TaskLink
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		var err error
		row, err = q.CreateTaskLink(ctx, store.CreateTaskLinkParams{
			TaskID:    task.ID,
			Url:       link,
			Title:     title,
			CreatedBy: pgtype.UUID{Bytes: userID, Valid: true},
		})
		if err != nil {
			return err
		}
		feed.Log(activity.WithoutNotifications(ctx), activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.LinkAdded,
			ActorID:      userID,
			NewValue:     map[string]any{"link_id": row.ID.String(), "url": row.Url, "title": row.Title},
		})
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return echo.NewHTTPError(http.StatusConflict, "this link is already on the task")
	}
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to add link")
	}
	return c.JSON(http.StatusCreated, TaskLinkResponse{ID: row.ID, URL: row.Url, Title: row.Title, CreatedAt: row.CreatedAt.Time})
}

// DeleteTaskLink removes a manual link.
//
//	@Summary	Remove task link
//	@Tags		Git
//	@Param		projectKey	path	string	true	"Project key"
//	@Param		taskNum		path	int		true	"Task number"
//	@Param		linkId		path	string	true	"Link ID"
//	@Success	204
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/tasks/{taskNum}/links/{linkId} [delete]
func (h *TaskHandler) DeleteTaskLink(c *echo.Context) error {
	task, err := h.taskFromPath(c)
	if err != nil {
		return err
	}
	userID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderUserID))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid user ID")
	}
	linkID, err := uuid.Parse(c.Param("linkId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "link not found")
	}
	ctx := c.Request().Context()
	link, err := h.store.GetTaskLink(ctx, store.GetTaskLinkParams{ID: linkID, TaskID: task.ID})
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "link not found")
	}
	err = inActivityTx(ctx, h.pool, h.activityService, func(q *store.Queries, feed *activity.Feed) error {
		if err := q.DeleteTaskLink(ctx, store.DeleteTaskLinkParams{ID: linkID, TaskID: task.ID}); err != nil {
			return err
		}
		feed.Log(activity.WithoutNotifications(ctx), activity.LogActivityParams{
			TaskID:       task.ID,
			ActivityType: activity.LinkRemoved,
			ActorID:      userID,
			OldValue:     map[string]any{"link_id": link.ID.String(), "url": link.Url, "title": link.Title},
		})
		return nil
	})
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to remove link")
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *TaskHandler) projectGitSettingsResponse(c *echo.Context, projectID uuid.UUID) (ProjectGitSettingsResponse, error) {
	ctx := c.Request().Context()
	resp := ProjectGitSettingsResponse{Errors: []GitErrorResponse{}}
	settings, err := h.store.GetProjectGitSettings(ctx, projectID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return resp, echo.NewHTTPError(http.StatusInternalServerError, "failed to load git settings")
	}
	if err == nil {
		resp.AutoClose = settings.AutoClose
		resp.CloseStateID = pgUUIDToUUIDPtr(settings.CloseStateID)
	}
	rows, err := h.store.ListGitAutoCloseErrors(ctx, projectID)
	if err != nil {
		return resp, echo.NewHTTPError(http.StatusInternalServerError, "failed to load auto-close errors")
	}
	for _, r := range rows {
		e := GitErrorResponse{ID: r.ID, Message: r.Message, CreatedAt: r.CreatedAt.Time}
		if r.TaskNumber.Valid && r.ProjectKey.Valid {
			e.ProjectKey = r.ProjectKey.String
			e.TaskNumber = int(r.TaskNumber.Int32)
			e.TaskID = r.ProjectKey.String + "-" + strconv.Itoa(int(r.TaskNumber.Int32))
			e.TaskTitle = r.TaskTitle.String
		}
		resp.Errors = append(resp.Errors, e)
	}
	return resp, nil
}

// GetProjectGitSettings returns the auto-close configuration and recent failures.
//
//	@Summary	Get project git settings
//	@Tags		Git
//	@Produce	json
//	@Param		projectKey	path		string	true	"Project key"
//	@Success	200			{object}	ProjectGitSettingsResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/git/settings [get]
func (h *TaskHandler) GetProjectGitSettings(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	resp, err := h.projectGitSettingsResponse(c, projectID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, resp)
}

// UpdateProjectGitSettings turns auto-close on or off and picks its target state.
//
//	@Summary	Update project git settings
//	@Tags		Git
//	@Accept		json
//	@Produce	json
//	@Param		projectKey	path		string							true	"Project key"
//	@Param		body		body		UpdateProjectGitSettingsRequest	true	"Settings"
//	@Success	200			{object}	ProjectGitSettingsResponse
//	@Security	BearerAuth
//	@Router		/projects/{projectKey}/git/settings [put]
func (h *TaskHandler) UpdateProjectGitSettings(c *echo.Context) error {
	projectID, err := uuid.Parse(c.Request().Header.Get(auth.HeaderProjectID))
	if err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "invalid project ID in context")
	}
	var req UpdateProjectGitSettingsRequest
	if err := c.Bind(&req); err != nil {
		return echo.NewHTTPError(http.StatusBadRequest, "invalid request body")
	}
	ctx := c.Request().Context()
	var stateID pgtype.UUID
	if req.CloseStateID != nil && *req.CloseStateID != "" {
		id, err := uuid.Parse(*req.CloseStateID)
		if err != nil {
			return echo.NewHTTPError(http.StatusBadRequest, "invalid close_state_id")
		}
		st, err := h.store.GetProjectStateByID(ctx, id)
		if err != nil || st.ProjectID != projectID {
			return echo.NewHTTPError(http.StatusBadRequest, "state does not belong to this project")
		}
		if st.StateType != "completed" {
			return echo.NewHTTPError(http.StatusBadRequest, "the target state must be a completed state")
		}
		stateID = pgtype.UUID{Bytes: id, Valid: true}
	}
	if req.AutoClose && !stateID.Valid {
		return echo.NewHTTPError(http.StatusBadRequest, "pick a target state to turn on auto-close")
	}
	if _, err := h.store.UpsertProjectGitSettings(ctx, store.UpsertProjectGitSettingsParams{
		ProjectID:    projectID,
		AutoClose:    req.AutoClose,
		CloseStateID: stateID,
	}); err != nil {
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to save git settings")
	}
	resp, err := h.projectGitSettingsResponse(c, projectID)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, resp)
}
