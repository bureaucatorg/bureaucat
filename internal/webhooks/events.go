package webhooks

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"bureaucat/internal/activity"
	"bureaucat/internal/store"
)

const (
	TaskCreated      = "task.created"
	TaskUpdated      = "task.updated"
	TaskStateChanged = "task.state_changed"
	TaskDeleted      = "task.deleted"
	TaskMoved        = "task.moved"
	CommentCreated   = "comment.created"
	CommentUpdated   = "comment.updated"
	CommentDeleted   = "comment.deleted"
	BlockerAdded     = "blocker.added"
	BlockerRemoved   = "blocker.removed"
	LinkAdded        = "link.added"
	LinkRemoved      = "link.removed"
	PRLinked         = "pull_request.linked"
	PRUnlinked       = "pull_request.unlinked"
	PRStateChanged   = "pull_request.state_changed"

	pingEvent = "ping"
)

// EventTypes are the events a webhook can subscribe to.
var EventTypes = []string{
	TaskCreated, TaskUpdated, TaskStateChanged, TaskDeleted, TaskMoved,
	CommentCreated, CommentUpdated, CommentDeleted,
	BlockerAdded, BlockerRemoved, LinkAdded, LinkRemoved,
	PRLinked, PRUnlinked, PRStateChanged,
}

type envelope struct {
	Type      string    `json:"type"`
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}

type eventData struct {
	// Nil for changes made by a forge webhook, which have no user behind them.
	Actor       *person        `json:"actor"`
	Via         string         `json:"via"`
	Project     projectRef     `json:"project"`
	Task        any            `json:"task"`
	Changes     map[string]any `json:"changes,omitempty"`
	Comment     *comment       `json:"comment,omitempty"`
	Blocker     *blocker       `json:"blocker,omitempty"`
	Link        *link          `json:"link,omitempty"`
	PullRequest *pullRequest   `json:"pull_request,omitempty"`
}

type person struct {
	ID       uuid.UUID `json:"id"`
	Username string    `json:"username"`
	Name     string    `json:"name"`
}

type projectRef struct {
	ID   uuid.UUID `json:"id"`
	Key  string    `json:"key"`
	Name string    `json:"name"`
}

// taskRef stands in for a task the webhook may not cover: one that left the workspace, or a linked one.
type taskRef struct {
	ID  uuid.UUID `json:"id"`
	Key string    `json:"key,omitempty"`
}

type task struct {
	ID          uuid.UUID  `json:"id"`
	Key         string     `json:"key"`
	Title       string     `json:"title"`
	Description *string    `json:"description"`
	State       state      `json:"state"`
	Priority    int32      `json:"priority"`
	Estimate    *int32     `json:"estimate"`
	StartDate   *time.Time `json:"start_date"`
	DueDate     *time.Time `json:"due_date"`
	ParentKey   *string    `json:"parent_key"`
	Assignees   []person   `json:"assignees"`
	Labels      []label    `json:"labels"`
	// Template is null for tasks created without one; Fields holds its answers by field key.
	Template  *templateRef   `json:"template"`
	Fields    map[string]any `json:"fields"`
	CreatedAt time.Time      `json:"created_at"`
	UpdatedAt time.Time      `json:"updated_at"`
}

type templateRef struct {
	// ID is null once the template is deleted.
	ID   *uuid.UUID `json:"id"`
	Name string     `json:"name"`
}

type state struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Type string `json:"type,omitempty"`
}

type label struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Color string `json:"color"`
}

type comment struct {
	ID        string    `json:"id"`
	Content   string    `json:"content"`
	Author    person    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

// blocker is a blocker link as seen from the event's task, which is "blocked_by" or "blocking" Task.
type blocker struct {
	Relation string  `json:"relation"`
	Task     taskRef `json:"task"`
}

type link struct {
	ID    string `json:"id"`
	URL   string `json:"url"`
	Title string `json:"title"`
}

type pullRequest struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Repo     string `json:"repo"`
	Number   int32  `json:"number"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	State    string `json:"state"`
}

type fromTo struct {
	From any `json:"from"`
	To   any `json:"to"`
}

type addedRemoved struct {
	Added   []any `json:"added"`
	Removed []any `json:"removed"`
}

// activityValue covers the keys the activity log stores in old_value/new_value for the types we read.
type activityValue struct {
	StateID    string `json:"state_id"`
	Name       string `json:"name"`
	StateName  string `json:"state_name"`
	ProjectKey string `json:"project_key"`
	TaskID     string `json:"task_id"`
	UserID     string `json:"user_id"`
	Username   string `json:"username"`
	FirstName  string `json:"first_name"`
	LastName   string `json:"last_name"`
	LabelID    string `json:"label_id"`
	Color      string `json:"color"`
	CommentID  string `json:"comment_id"`
	Content    string `json:"content"`
}

type outboxRow = store.ListReadyWebhookOutboxRow

// draft is an event before its task snapshot is loaded; row is the activity that started it.
type draft struct {
	typ     string
	row     outboxRow
	changes map[string]any
	comment *activityValue

	blocker     *blocker
	link        *link
	pullRequest *pullRequest
}

func parseValue(raw []byte) (activityValue, error) {
	var v activityValue
	if len(raw) == 0 {
		return v, nil
	}
	err := json.Unmarshal(raw, &v)
	return v, err
}

func fullName(first, last, username string) string {
	if name := strings.TrimSpace(first + " " + last); name != "" {
		return name
	}
	return username
}

// fold turns one request's activity on one task into events: a create swallows its own assignees and
// labels, a delete swallows everything, and field edits made through the same channel merge into one update.
func fold(rows []outboxRow) ([]*draft, error) {
	for _, r := range rows {
		if r.ActivityType == string(activity.TaskDeleted) {
			return []*draft{{typ: TaskDeleted, row: r}}, nil
		}
	}

	var out []*draft
	created := false
	updates := map[string]*draft{}
	update := func(r outboxRow) *draft {
		if updates[r.Via] == nil {
			updates[r.Via] = &draft{typ: TaskUpdated, row: r, changes: map[string]any{}}
			out = append(out, updates[r.Via])
		}
		return updates[r.Via]
	}

	for _, r := range rows {
		before, after := r.OldValue, r.NewValue
		switch activity.ActivityType(r.ActivityType) {
		case activity.TaskCreated:
			created = true
			out = append(out, &draft{typ: TaskCreated, row: r})

		case activity.TaskUpdated:
			if created {
				continue
			}
			changes := update(r).changes
			change := fromTo{From: rawOrNil(before), To: rawOrNil(after)}
			if prev, ok := changes[r.FieldName.String].(fromTo); ok {
				change.From = prev.From
			}
			changes[r.FieldName.String] = change

		case activity.AssigneeAdded, activity.AssigneeRemoved, activity.LabelAdded, activity.LabelRemoved:
			if created {
				continue
			}
			if err := foldMember(update(r).changes, r); err != nil {
				return nil, err
			}

		case activity.StateChanged:
			from, to, err := parseValues(before, after)
			if err != nil {
				return nil, err
			}
			out = append(out, &draft{typ: TaskStateChanged, row: r, changes: map[string]any{
				"state": fromTo{state{ID: from.StateID, Name: from.Name}, state{ID: to.StateID, Name: to.Name}},
			}})

		case activity.TaskMoved:
			from, to, err := parseValues(before, after)
			if err != nil {
				return nil, err
			}
			out = append(out, &draft{typ: TaskMoved, row: r, changes: map[string]any{
				"key":     fromTo{from.TaskID, to.TaskID},
				"project": fromTo{from.ProjectKey, to.ProjectKey},
				"state":   fromTo{state{ID: from.StateID, Name: from.StateName}, state{ID: to.StateID, Name: to.StateName}},
			}})

		case activity.CommentCreated, activity.CommentUpdated, activity.CommentDeleted:
			d, err := commentDraft(r)
			if err != nil {
				return nil, err
			}
			out = append(out, d)

		case activity.BlockerAdded, activity.BlockerRemoved, activity.LinkAdded, activity.LinkRemoved,
			activity.PRLinked, activity.PRUnlinked, activity.PRStateChanged:
			d, err := linkDraft(r)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
	}
	return out, nil
}

func parseValues(before, after []byte) (from, to activityValue, err error) {
	if from, err = parseValue(before); err != nil {
		return from, to, err
	}
	to, err = parseValue(after)
	return from, to, err
}

func rawOrNil(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	return json.RawMessage(raw)
}

func foldMember(changes map[string]any, r outboxRow) error {
	from, to, err := parseValues(r.OldValue, r.NewValue)
	if err != nil {
		return err
	}
	typ := activity.ActivityType(r.ActivityType)
	added := typ == activity.AssigneeAdded || typ == activity.LabelAdded
	v := from
	if added {
		v = to
	}

	key, item := "assignees", any(nil)
	if typ == activity.LabelAdded || typ == activity.LabelRemoved {
		key, item = "labels", label{ID: v.LabelID, Name: v.Name, Color: v.Color}
	} else {
		id, err := uuid.Parse(v.UserID)
		if err != nil {
			return err
		}
		item = person{ID: id, Username: v.Username, Name: fullName(v.FirstName, v.LastName, v.Username)}
	}

	c, ok := changes[key].(addedRemoved)
	if !ok {
		c = addedRemoved{Added: []any{}, Removed: []any{}}
	}
	if added {
		c.Added = append(c.Added, item)
	} else {
		c.Removed = append(c.Removed, item)
	}
	changes[key] = c
	return nil
}

func commentDraft(r outboxRow) (*draft, error) {
	from, to, err := parseValues(r.OldValue, r.NewValue)
	if err != nil {
		return nil, err
	}
	switch activity.ActivityType(r.ActivityType) {
	case activity.CommentCreated:
		return &draft{typ: CommentCreated, row: r, comment: &to}, nil
	case activity.CommentDeleted:
		return &draft{typ: CommentDeleted, row: r, comment: &from}, nil
	}
	return &draft{typ: CommentUpdated, row: r, comment: &to, changes: map[string]any{
		"content": fromTo{from.Content, to.Content},
	}}, nil
}

// linkDraft covers blockers, manual links and pull requests. Removals store what was removed in old_value.
func linkDraft(r outboxRow) (*draft, error) {
	raw := r.NewValue
	if len(raw) == 0 {
		raw = r.OldValue
	}
	d := &draft{row: r}
	typ := activity.ActivityType(r.ActivityType)
	switch typ {
	case activity.BlockerAdded, activity.BlockerRemoved:
		var v struct {
			ID  uuid.UUID `json:"id"`
			Key string    `json:"task_id"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		d.typ = BlockerAdded
		if typ == activity.BlockerRemoved {
			d.typ = BlockerRemoved
		}
		d.blocker = &blocker{Relation: r.FieldName.String, Task: taskRef{ID: v.ID, Key: v.Key}}

	case activity.LinkAdded, activity.LinkRemoved:
		var v struct {
			ID    string `json:"link_id"`
			URL   string `json:"url"`
			Title string `json:"title"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		d.typ = LinkAdded
		if typ == activity.LinkRemoved {
			d.typ = LinkRemoved
		}
		d.link = &link{ID: v.ID, URL: v.URL, Title: v.Title}

	default:
		var v struct {
			pullRequest
			ID string `json:"pull_request_id"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		pr := v.pullRequest
		pr.ID = v.ID
		d.pullRequest = &pr
		switch typ {
		case activity.PRLinked:
			d.typ = PRLinked
		case activity.PRUnlinked:
			d.typ = PRUnlinked
		default:
			d.typ = PRStateChanged
			var before struct {
				State string `json:"state"`
			}
			if err := json.Unmarshal(r.OldValue, &before); err != nil {
				return nil, err
			}
			d.changes = map[string]any{"state": fromTo{before.State, pr.State}}
		}
	}
	return d, nil
}

// emit stores a draft as an event with one delivery per subscribed webhook.
func emit(ctx context.Context, q store.Querier, d *draft) error {
	project, err := q.GetWebhookProject(ctx, d.row.ProjectID)
	if err != nil {
		return err
	}
	matchProjects := []uuid.UUID{d.row.ProjectID}

	if d.typ == TaskMoved && d.row.FromProjectID.Valid {
		source, err := q.GetWebhookProject(ctx, d.row.FromProjectID.Bytes)
		if err != nil {
			return err
		}
		if source.WorkspaceID == project.WorkspaceID {
			matchProjects = append(matchProjects, source.ID)
		} else if err := emitDeparture(ctx, q, d, source); err != nil {
			return err
		}
	}

	webhookIDs, err := q.ListMatchingWebhookIDs(ctx, store.ListMatchingWebhookIDsParams{ProjectIds: matchProjects, EventType: d.typ})
	if err != nil || len(webhookIDs) == 0 {
		return err
	}
	snapshot, err := taskSnapshot(ctx, q, d.row.TaskID, project)
	if err != nil {
		return err
	}
	data := eventData{
		Actor:   actor(d.row),
		Via:     d.row.Via,
		Project: projectRef{ID: project.ID, Key: project.ProjectKey, Name: project.Name},
		Task:    snapshot,
		Changes: d.changes,

		Blocker:     d.blocker,
		Link:        d.link,
		PullRequest: d.pullRequest,
	}
	if d.comment != nil {
		if data.Comment, err = commentSnapshot(ctx, q, *d.comment); err != nil {
			return err
		}
	}
	return save(ctx, q, d, project.ID, webhookIDs, data)
}

// emitDeparture tells the old workspace a task left, without showing it the task's contents.
func emitDeparture(ctx context.Context, q store.Querier, d *draft, source store.GetWebhookProjectRow) error {
	webhookIDs, err := q.ListMatchingWebhookIDs(ctx, store.ListMatchingWebhookIDsParams{ProjectIds: []uuid.UUID{source.ID}, EventType: d.typ})
	if err != nil || len(webhookIDs) == 0 {
		return err
	}
	from, err := parseValue(d.row.OldValue)
	if err != nil {
		return err
	}
	return save(ctx, q, d, source.ID, webhookIDs, eventData{
		Actor:   actor(d.row),
		Via:     d.row.Via,
		Project: projectRef{ID: source.ID, Key: source.ProjectKey, Name: source.Name},
		Task:    taskRef{ID: d.row.TaskID, Key: from.TaskID},
		Changes: map[string]any{"key": d.changes["key"]},
	})
}

func save(ctx context.Context, q store.Querier, d *draft, projectID uuid.UUID, webhookIDs []uuid.UUID, data eventData) error {
	body, err := json.Marshal(envelope{Type: d.typ, Timestamp: d.row.CreatedAt.Time.UTC(), Data: data})
	if err != nil {
		return err
	}
	eventID, err := q.CreateWebhookEvent(ctx, store.CreateWebhookEventParams{ProjectID: projectID, Type: d.typ, Payload: string(body)})
	if err != nil {
		return err
	}
	return q.CreateWebhookDeliveries(ctx, store.CreateWebhookDeliveriesParams{WebhookIds: webhookIDs, EventID: eventID})
}

func actor(r outboxRow) *person {
	if !r.ActorID.Valid {
		return nil
	}
	return &person{ID: r.ActorID.Bytes, Username: r.ActorUsername, Name: fullName(r.ActorFirstName, r.ActorLastName, r.ActorUsername)}
}

// TemplateValues returns template answers by field key as payloads show them, with user IDs expanded.
func TemplateValues(ctx context.Context, q store.Querier, fields []byte, values map[string]any) map[string]any {
	var defs []struct {
		Key  string `json:"key"`
		Type string `json:"type"`
	}
	_ = json.Unmarshal(fields, &defs)

	expand := func(v any) any {
		s, _ := v.(string)
		id, err := uuid.Parse(s)
		if err != nil {
			return v
		}
		u, err := q.GetUserByID(ctx, id)
		if err != nil {
			return person{ID: id}
		}
		return person{ID: id, Username: u.Username, Name: fullName(u.FirstName, u.LastName, u.Username)}
	}
	out := make(map[string]any, len(values))
	for k, v := range values {
		out[k] = v
	}
	for _, d := range defs {
		v, ok := out[d.Key]
		if !ok || d.Type != "user" {
			continue
		}
		picks, isList := v.([]any)
		if !isList {
			out[d.Key] = expand(v)
			continue
		}
		people := make([]any, len(picks))
		for i, p := range picks {
			people[i] = expand(p)
		}
		out[d.Key] = people
	}
	return out
}

// taskSnapshot returns the task as it is now, or just its ID if it has since moved to another workspace.
func taskSnapshot(ctx context.Context, q store.Querier, taskID uuid.UUID, eventProject store.GetWebhookProjectRow) (any, error) {
	t, err := q.GetWebhookTask(ctx, taskID)
	if err != nil {
		return nil, err
	}
	project := eventProject
	if t.ProjectID != eventProject.ID {
		if project, err = q.GetWebhookProject(ctx, t.ProjectID); err != nil {
			return nil, err
		}
		if project.WorkspaceID != eventProject.WorkspaceID {
			return taskRef{ID: t.ID}, nil
		}
	}
	assignees, err := q.ListTaskAssignees(ctx, taskID)
	if err != nil {
		return nil, err
	}
	labels, err := q.ListTaskLabels(ctx, taskID)
	if err != nil {
		return nil, err
	}

	taskKey := func(num int32) string { return fmt.Sprintf("%s-%d", project.ProjectKey, num) }
	out := task{
		ID:        t.ID,
		Key:       taskKey(t.TaskNumber),
		Title:     t.Title,
		State:     state{ID: t.StateID.String(), Name: t.StateName, Type: t.StateType},
		Priority:  t.Priority,
		StartDate: timePtr(t.StartDate),
		DueDate:   timePtr(t.DueDate),
		Assignees: make([]person, 0, len(assignees)),
		Labels:    make([]label, 0, len(labels)),
		Fields:    map[string]any{},
		CreatedAt: t.CreatedAt.Time.UTC(),
		UpdatedAt: t.UpdatedAt.Time.UTC(),
	}
	if t.Description.Valid {
		out.Description = &t.Description.String
	}
	if t.Estimate.Valid {
		out.Estimate = &t.Estimate.Int32
	}
	if t.ParentTaskNumber.Valid {
		key := fmt.Sprintf("%s-%d", t.ParentProjectKey.String, t.ParentTaskNumber.Int32)
		out.ParentKey = &key
	}
	tmpl, err := q.GetTaskTemplateData(ctx, taskID)
	if err != nil {
		return nil, err
	}
	if tmpl.TemplateName.Valid {
		out.Template = &templateRef{Name: tmpl.TemplateName.String}
		if tmpl.CurrentName.Valid {
			out.Template.Name = tmpl.CurrentName.String
		}
		if tmpl.TemplateID.Valid {
			id := uuid.UUID(tmpl.TemplateID.Bytes)
			out.Template.ID = &id
		}
		var values map[string]any
		if err := json.Unmarshal(tmpl.TemplateValues, &values); err != nil {
			return nil, err
		}
		out.Fields = TemplateValues(ctx, q, tmpl.TemplateFields, values)
	}
	for _, a := range assignees {
		out.Assignees = append(out.Assignees, person{ID: a.UserID, Username: a.Username, Name: fullName(a.FirstName, a.LastName, a.Username)})
	}
	for _, l := range labels {
		out.Labels = append(out.Labels, label{ID: l.LabelID.String(), Name: l.Name, Color: l.Color.String})
	}
	return out, nil
}

func commentSnapshot(ctx context.Context, q store.Querier, v activityValue) (*comment, error) {
	id, err := uuid.Parse(v.CommentID)
	if err != nil {
		return nil, err
	}
	author, err := q.GetWebhookCommentAuthor(ctx, id)
	if err != nil {
		return nil, err
	}
	return &comment{
		ID:        v.CommentID,
		Content:   v.Content,
		Author:    person{ID: author.ID, Username: author.Username, Name: fullName(author.FirstName, author.LastName, author.Username)},
		CreatedAt: author.CreatedAt.Time.UTC(),
	}, nil
}

func timePtr(t pgtype.Timestamptz) *time.Time {
	if !t.Valid {
		return nil
	}
	v := t.Time.UTC()
	return &v
}
