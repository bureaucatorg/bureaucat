package handlers

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/labstack/echo/v5"

	"bureaucat/internal/activity"
	"bureaucat/internal/auth"
	"bureaucat/internal/gitforge"
	"bureaucat/internal/store"
	"bureaucat/internal/workflow"
)

const maxGitWebhookBody = 5 << 20

// gitActivity is a git-driven activity entry.
type gitActivity struct {
	taskID       uuid.UUID
	activityType activity.ActivityType
	oldValue     any
	newValue     any
}

// GitWebhook receives pull/merge request events from a forge. It is public and
// authenticated by the connection's secret or GitLab signing token.
//
//	@Summary		Git webhook
//	@Description	Receives GitHub, GitLab, Gitea and Forgejo pull/merge request events for a workspace connection.
//	@Tags			Git
//	@Accept			json
//	@Produce		json
//	@Param			connectionId	path		string	true	"Connection ID"
//	@Success		200				{object}	MessageResponse
//	@Failure		401				{object}	ErrorResponse
//	@Failure		404				{object}	ErrorResponse
//	@Router			/webhooks/git/{connectionId} [post]
func (h *TaskHandler) GitWebhook(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("connectionId"))
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "connection not found")
	}
	ctx := c.Request().Context()
	conn, err := h.store.GetGitConnection(ctx, id)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "connection not found")
	}

	headers := c.Request().Header
	event := gitforge.EventName(conn.Provider, headers)
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, maxGitWebhookBody+1))
	if err != nil {
		h.recordGitConnectionError(ctx, conn.ID, event, "could not read the request body")
		return echo.NewHTTPError(http.StatusBadRequest, "could not read body")
	}
	if len(body) > maxGitWebhookBody {
		h.recordGitConnectionError(ctx, conn.ID, event, "payload is larger than 5 MB")
		return echo.NewHTTPError(http.StatusRequestEntityTooLarge, "payload too large")
	}
	if err := gitforge.Verify(conn.Provider, headers, body, conn.Secret, conn.SigningToken); err != nil {
		h.recordGitConnectionError(ctx, conn.ID, event, err.Error())
		return echo.NewHTTPError(http.StatusUnauthorized, "invalid signature")
	}
	ev, err := gitforge.Parse(conn.Provider, headers, body)
	if err != nil {
		h.recordGitConnectionError(ctx, conn.ID, event, err.Error())
		return echo.NewHTTPError(http.StatusBadRequest, err.Error())
	}
	if err := h.store.TouchGitConnectionDelivery(ctx, conn.ID); err != nil {
		log.Printf("git: failed to record delivery for connection %s: %v", conn.ID, err)
	}
	if ev.Kind != gitforge.KindPullRequest {
		return c.JSON(http.StatusOK, map[string]string{"message": "ignored " + ev.Kind + " event"})
	}
	if err := h.syncPullRequest(ctx, conn, *ev.PR, requestBaseURL(c)); err != nil {
		log.Printf("git: failed to sync %s#%d for connection %s: %v", ev.PR.RepoName, ev.PR.Number, conn.ID, err)
		h.recordGitConnectionError(ctx, conn.ID, event, fmt.Sprintf("failed to process %s#%d", ev.PR.RepoName, ev.PR.Number))
		return echo.NewHTTPError(http.StatusInternalServerError, "failed to process event")
	}
	return c.JSON(http.StatusOK, map[string]string{"message": "ok"})
}

func (h *TaskHandler) recordGitConnectionError(ctx context.Context, connID uuid.UUID, event, message string) {
	if len(event) > 64 {
		event = event[:64]
	}
	if err := h.store.AddGitConnectionError(ctx, store.AddGitConnectionErrorParams{ConnectionID: connID, Event: event, Message: message}); err != nil {
		log.Printf("git: failed to record error for connection %s: %v", connID, err)
		return
	}
	_ = h.store.TrimGitConnectionErrors(ctx, connID)
}

func pullRequestValue(pr store.GitPullRequest, ref string) map[string]any {
	v := map[string]any{
		"pull_request_id": pr.ID.String(),
		"provider":        pr.Provider,
		"repo":            pr.RepoName,
		"number":          pr.Number,
		"title":           pr.Title,
		"url":             pr.Url,
		"state":           pr.State,
	}
	if ref != "" {
		v["ref"] = ref
	}
	return v
}

// syncPullRequest stores the PR, re-links it to the tasks it names and runs auto-close
// on every task whose links or linked PR state changed.
func (h *TaskHandler) syncPullRequest(ctx context.Context, conn store.GitConnection, in gitforge.PullRequest, baseURL string) error {
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)

	number := int32(in.Number)
	if err := q.LockGitPullRequestSlot(ctx, store.LockGitPullRequestSlotParams{ConnectionID: conn.ID, RepoID: in.RepoID, Number: number}); err != nil {
		return err
	}
	if err := q.AdoptOrphanPullRequest(ctx, store.AdoptOrphanPullRequestParams{
		ConnectionID: conn.ID, WorkspaceID: conn.WorkspaceID, Url: in.URL, RepoID: in.RepoID, Number: number,
	}); err != nil {
		return err
	}
	prev, err := q.GetGitPullRequest(ctx, store.GetGitPullRequestParams{ConnectionID: conn.ID, RepoID: in.RepoID, Number: number})
	hadPrev := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	pr, err := q.UpsertGitPullRequest(ctx, store.UpsertGitPullRequestParams{
		ConnectionID:   conn.ID,
		WorkspaceID:    conn.WorkspaceID,
		Provider:       conn.Provider,
		RepoID:         in.RepoID,
		RepoName:       in.RepoName,
		Number:         number,
		Title:          in.Title,
		Url:            in.URL,
		SourceBranch:   in.SourceBranch,
		TargetBranch:   in.TargetBranch,
		State:          in.State,
		Author:         in.Author,
		ForgeUpdatedAt: pgtype.Timestamptz{Time: in.UpdatedAt, Valid: true},
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	refs := gitforge.ExtractRefs(in)
	matched := map[uuid.UUID]string{}
	if len(refs) > 0 {
		keys := make([]string, 0, len(refs))
		numbers := make([]int32, 0, len(refs))
		for _, ref := range refs {
			key, num, ok := gitforge.SplitRef(ref)
			if !ok {
				continue
			}
			keys = append(keys, key)
			numbers = append(numbers, int32(num))
		}
		rows, err := q.ResolveGitTaskRefs(ctx, store.ResolveGitTaskRefsParams{ConnectionID: conn.ID, Keys: keys, Numbers: numbers, Refs: refs})
		if err != nil {
			return err
		}
		for _, r := range rows {
			matched[r.ID] = fmt.Sprintf("%s-%d", r.ProjectKey, r.TaskNumber)
		}
	}
	refSet := map[string]bool{}
	for _, ref := range refs {
		refSet[ref] = true
	}

	existing, err := q.ListPullRequestTaskLinks(ctx, pr.ID)
	if err != nil {
		return err
	}
	var logs []gitActivity
	touched := map[uuid.UUID]bool{}
	// linked holds active links only; a link removed by hand keeps its row but never counts.
	linked := map[uuid.UUID]bool{}
	known := map[uuid.UUID]bool{}
	for _, l := range existing {
		known[l.TaskID] = true
		active := !l.UnlinkedAt.Valid
		if ref, ok := matched[l.TaskID]; ok {
			if active {
				linked[l.TaskID] = true
			}
			if ref != l.RefKey {
				if _, err := q.UpsertTaskPullRequest(ctx, store.UpsertTaskPullRequestParams{TaskID: l.TaskID, PullRequestID: pr.ID, RefKey: ref}); err != nil {
					return err
				}
			}
			continue
		}
		// A moved task no longer resolves by its old key; it stays linked while the PR still names that key.
		if refSet[l.RefKey] {
			if active {
				linked[l.TaskID] = true
			}
			continue
		}
		if err := q.RemoveTaskPullRequest(ctx, store.RemoveTaskPullRequestParams{TaskID: l.TaskID, PullRequestID: pr.ID}); err != nil {
			return err
		}
		if !active {
			continue
		}
		logs = append(logs, gitActivity{taskID: l.TaskID, activityType: activity.PRUnlinked, oldValue: pullRequestValue(pr, l.RefKey)})
		touched[l.TaskID] = true
	}
	for taskID, ref := range matched {
		if known[taskID] {
			continue
		}
		active, err := q.UpsertTaskPullRequest(ctx, store.UpsertTaskPullRequestParams{TaskID: taskID, PullRequestID: pr.ID, RefKey: ref})
		if err != nil {
			return err
		}
		if !active {
			continue
		}
		logs = append(logs, gitActivity{taskID: taskID, activityType: activity.PRLinked, newValue: pullRequestValue(pr, ref)})
		linked[taskID] = true
		touched[taskID] = true
	}

	// open <-> draft flips aren't worth a feed entry; merges, closes and reopens are.
	stateChanged := hadPrev && prev.State != pr.State && (gitforge.IsDone(prev.State) || gitforge.IsDone(pr.State))
	if stateChanged {
		for taskID := range linked {
			touched[taskID] = true
			logs = append(logs, gitActivity{
				taskID:       taskID,
				activityType: activity.PRStateChanged,
				oldValue:     map[string]any{"state": prev.State},
				newValue:     pullRequestValue(pr, ""),
			})
		}
	}

	gitCtx := auth.WithVia(ctx, auth.ViaGit)
	feed := h.activityService.Feed(q)
	for _, l := range logs {
		// Links outlive a deleted task, which has nothing left to report.
		if _, err := q.GetTaskByID(ctx, l.taskID); errors.Is(err, pgx.ErrNoRows) {
			continue
		} else if err != nil {
			return err
		}
		feed.Log(activity.WithoutNotifications(gitCtx), l.params())
	}
	if err := feed.Err(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	feed.Notify()

	for taskID := range touched {
		h.gitAutoClose(gitCtx, taskID, baseURL)
	}
	return nil
}

func (a gitActivity) params() activity.LogActivityParams {
	return activity.LogActivityParams{
		TaskID:       a.taskID,
		ActivityType: a.activityType,
		ActorID:      uuid.Nil,
		OldValue:     a.oldValue,
		NewValue:     a.newValue,
	}
}

func (h *TaskHandler) logGitActivity(ctx context.Context, a gitActivity) {
	if err := h.activityService.LogActivity(ctx, a.params()); err != nil {
		log.Printf("git: failed to log %s on task %s: %v", a.activityType, a.taskID, err)
	}
}

func isClosedStateType(stateType string) bool {
	return stateType == "completed" || stateType == "cancelled"
}

// gitAutoClose moves the task to its project's close state once every linked PR is
// merged or closed and at least one was merged. ctx carries via=git.
func (h *TaskHandler) gitAutoClose(ctx context.Context, taskID uuid.UUID, baseURL string) {
	task, err := h.store.GetTaskByID(ctx, taskID)
	if err != nil || isClosedStateType(task.StateType) {
		return
	}
	settings, err := h.store.GetProjectGitSettings(ctx, task.ProjectID)
	if err != nil || !settings.AutoClose {
		return
	}
	states, err := h.store.ListTaskPullRequestStates(ctx, taskID)
	if err != nil || len(states) == 0 {
		return
	}
	merged := false
	for _, s := range states {
		if !gitforge.IsDone(s) {
			return
		}
		merged = merged || s == gitforge.StateMerged
	}
	if !merged {
		return
	}

	fail := func(message string) {
		h.recordAutoCloseError(ctx, task.ProjectID, taskID, message)
	}
	if !settings.CloseStateID.Valid {
		fail("auto-close is on but no target state is set")
		return
	}
	target := uuid.UUID(settings.CloseStateID.Bytes)
	project, err := h.store.GetProjectByID(ctx, task.ProjectID)
	if err != nil {
		return
	}
	if project.Disabled {
		fail("the project is disabled (read-only)")
		return
	}
	targetState, err := h.store.GetProjectStateByID(ctx, target)
	if err != nil || targetState.ProjectID != task.ProjectID {
		fail("the target state no longer exists in this project")
		return
	}

	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	locked, err := lockTaskByNumber(ctx, q, task.ProjectID, task.TaskNumber)
	if err != nil || locked.ID != taskID || isClosedStateType(locked.StateType) {
		return
	}
	if err := workflow.CheckTransition(ctx, q, task.ProjectID, taskID, locked.CreatedBy, locked.StateID, target, uuid.Nil); err != nil {
		// Release the task's row lock first: recording the failure writes rows that reference it.
		tx.Rollback(ctx)
		fail(autoCloseWorkflowMessage(err, locked.StateName, targetState.Name))
		return
	}
	if _, err := q.UpdateTask(ctx, store.UpdateTaskParams{ID: taskID, ProjectID: task.ProjectID, StateID: pgtype.UUID{Bytes: target, Valid: true}}); err != nil {
		return
	}
	feed := h.activityService.Feed(q)
	feed.Log(ctx, activity.LogActivityParams{
		TaskID:       taskID,
		ActivityType: activity.StateChanged,
		ActorID:      uuid.Nil,
		OldValue:     map[string]any{"state_id": locked.StateID.String(), "name": locked.StateName},
		NewValue:     map[string]any{"state_id": target.String(), "name": targetState.Name},
	})
	if err := feed.Err(); err != nil {
		log.Printf("git: failed to log auto-close on task %s: %v", taskID, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		return
	}
	feed.Notify()
	h.applyWorkflowOnEnter(ctx, baseURL, task.ProjectID, project.ProjectKey, taskID, int(task.TaskNumber), task.Title, target, uuid.Nil)
	h.applyWorkflowAutoAdvance(ctx, baseURL, task.ProjectID, project.ProjectKey, taskID, int(task.TaskNumber), task.Title, target, uuid.Nil)
}

func autoCloseWorkflowMessage(err error, from, to string) string {
	var wfErr *workflow.Error
	if !errors.As(err, &wfErr) {
		return "failed to check workflow rules"
	}
	if wfErr.Status == http.StatusForbidden {
		return fmt.Sprintf("the workflow only lets specific people move tasks from %q to %q", from, to)
	}
	return wfErr.Message
}

// recordAutoCloseError keeps the failure for project settings and notes it on the task.
func (h *TaskHandler) recordAutoCloseError(ctx context.Context, projectID, taskID uuid.UUID, message string) {
	if err := h.store.AddGitAutoCloseError(ctx, store.AddGitAutoCloseErrorParams{
		ProjectID: projectID,
		TaskID:    pgtype.UUID{Bytes: taskID, Valid: true},
		Message:   message,
	}); err != nil {
		log.Printf("git: failed to record auto-close error for task %s: %v", taskID, err)
	} else {
		_ = h.store.TrimGitAutoCloseErrors(ctx, projectID)
	}
	h.logGitActivity(activity.WithoutNotifications(ctx), gitActivity{
		taskID:       taskID,
		activityType: activity.AutoCloseBlocked,
		newValue:     map[string]any{"message": strings.TrimSpace(message)},
	})
}
