//go:build integration

package integration

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type webhook struct {
	ID      uuid.UUID `json:"id"`
	Secret  string    `json:"secret"`
	Enabled bool      `json:"enabled"`
}

type hookEvent struct {
	ID   string `json:"-"`
	Type string `json:"type"`
	Data struct {
		Actor *struct {
			ID uuid.UUID `json:"id"`
		} `json:"actor"`
		Project struct {
			Key string `json:"key"`
		} `json:"project"`
		Task    map[string]any            `json:"task"`
		Changes map[string]map[string]any `json:"changes"`
		Comment *struct {
			Content string `json:"content"`
		} `json:"comment"`
		Blocker *struct {
			Relation string         `json:"relation"`
			Task     map[string]any `json:"task"`
		} `json:"blocker"`
		Link *struct {
			URL string `json:"url"`
		} `json:"link"`
		PullRequest *struct {
			Number int    `json:"number"`
			State  string `json:"state"`
		} `json:"pull_request"`
	} `json:"data"`
}

// receiver is an endpoint that checks every signature and records what it got.
type receiver struct {
	url string

	mu     sync.Mutex
	secret string
	events []hookEvent
	bad    []string
	status int
}

func newReceiver(t *testing.T) *receiver {
	t.Helper()
	r := &receiver{status: http.StatusOK}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		r.mu.Lock()
		defer r.mu.Unlock()
		id := req.Header.Get("webhook-id")
		key, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(r.secret, "whsec_"))
		mac := hmac.New(sha256.New, key)
		fmt.Fprintf(mac, "%s.%s.%s", id, req.Header.Get("webhook-timestamp"), body)
		want := "v1," + base64.StdEncoding.EncodeToString(mac.Sum(nil))
		if !slices.Contains(strings.Fields(req.Header.Get("webhook-signature")), want) {
			r.bad = append(r.bad, id)
		}
		ev := hookEvent{ID: id}
		_ = json.Unmarshal(body, &ev)
		r.events = append(r.events, ev)
		w.WriteHeader(r.status)
	}))
	t.Cleanup(srv.Close)
	r.url = srv.URL
	return r
}

func (r *receiver) set(secret string, status int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.secret, r.status = secret, status
}

func (r *receiver) ofType(typ string) []hookEvent {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []hookEvent
	for _, e := range r.events {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func (r *receiver) wait(t *testing.T, typ string, n int) {
	t.Helper()
	eventually(t, 20*time.Second, fmt.Sprintf("%d %s", n, typ), func() bool { return len(r.ofType(typ)) >= n })
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.bad) > 0 {
		t.Fatalf("deliveries with a bad signature: %v", r.bad)
	}
}

var allWebhookEvents = []string{
	"task.created", "task.updated", "task.state_changed", "task.deleted", "task.moved",
	"comment.created", "comment.updated", "comment.deleted",
	"blocker.added", "blocker.removed", "link.added", "link.removed",
	"pull_request.linked", "pull_request.unlinked", "pull_request.state_changed",
}

func newWebhook(t *testing.T, p project, r *receiver, extra map[string]any) webhook {
	t.Helper()
	body := map[string]any{"name": t.Name(), "url": r.url, "events": allWebhookEvents}
	for k, v := range extra {
		body[k] = v
	}
	var w webhook
	env.admin.must(t, http.MethodPost, "/workspaces/"+p.WorkspaceKey+"/webhooks", body, http.StatusCreated, &w)
	r.set(w.Secret, http.StatusOK)
	return w
}

func (p project) webhookPath(w webhook, suffix string) string {
	return "/workspaces/" + p.WorkspaceKey + "/webhooks/" + w.ID.String() + suffix
}

func TestWebhookTaskLifecycle(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	r := newReceiver(t)
	newWebhook(t, p, r, nil)

	tk := env.admin.createTask(t, p, map[string]any{"title": "First", "assignees": []uuid.UUID{env.admin.User.ID}})
	r.wait(t, "task.created", 1)
	created := r.ofType("task.created")[0].Data
	if created.Task["key"] != tk.TaskID || len(created.Task["assignees"].([]any)) != 1 || created.Actor.ID != env.admin.User.ID {
		t.Fatalf("task.created: got %+v", created)
	}

	// One request changing the title and the state gives one event each, with no overlap.
	env.admin.must(t, http.MethodPatch, p.path("/tasks/%d", tk.TaskNumber), map[string]any{
		"title": "Second", "state_id": completedState(t, p),
	}, http.StatusOK, nil)
	r.wait(t, "task.updated", 1)
	r.wait(t, "task.state_changed", 1)
	if c := r.ofType("task.updated")[0].Data.Changes; c["title"]["from"] != "First" || c["title"]["to"] != "Second" || c["state"] != nil {
		t.Fatalf("task.updated: got changes %v", c)
	}
	if c := r.ofType("task.state_changed")[0].Data.Changes; c["state"] == nil || c["title"] != nil {
		t.Fatalf("task.state_changed: got changes %v", c)
	}

	id := env.admin.comment(t, p, tk.TaskNumber, "hello")
	env.admin.must(t, http.MethodPatch, p.path("/tasks/%d/comments/%s", tk.TaskNumber, id), map[string]string{"content": "edited"}, http.StatusOK, nil)
	env.admin.must(t, http.MethodDelete, p.path("/tasks/%d/comments/%s", tk.TaskNumber, id), nil, http.StatusOK, nil)
	r.wait(t, "comment.created", 1)
	r.wait(t, "comment.updated", 1)
	r.wait(t, "comment.deleted", 1)
	if c := r.ofType("comment.created")[0].Data.Comment; c == nil || c.Content != "hello" {
		t.Fatalf("comment.created: got %+v", c)
	}

	env.admin.createTask(t, p, map[string]any{"title": "Child", "parent_task_number": tk.TaskNumber})
	env.admin.must(t, http.MethodDelete, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusOK, nil)
	r.wait(t, "task.deleted", 2)

	if n := len(r.ofType("task.updated")); n != 1 {
		t.Fatalf("got %d task.updated events, want 1", n)
	}
}

func TestWebhookBlockersAndLinks(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	other := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	r, scoped := newReceiver(t), newReceiver(t)
	newWebhook(t, p, r, nil)
	newWebhook(t, p, scoped, map[string]any{"project_scope": "only", "project_ids": []uuid.UUID{p.ID}})

	tk := env.admin.createTask(t, p, map[string]any{"title": "Ship"})
	dep := env.admin.createTask(t, other, map[string]any{"title": "Dependency"})
	blockers := p.path("/tasks/%d/blockers", tk.TaskNumber)
	env.admin.must(t, http.MethodPost, blockers, blockedBy(dep.ID), http.StatusOK, nil)
	env.admin.must(t, http.MethodPost, blockers, blockedBy(dep.ID), http.StatusOK, nil)
	env.admin.must(t, http.MethodDelete, blockers+"/"+dep.ID.String(), nil, http.StatusOK, nil)
	links := p.path("/tasks/%d/links", tk.TaskNumber)
	var link struct {
		ID uuid.UUID `json:"id"`
	}
	env.admin.must(t, http.MethodPost, links, map[string]string{"url": "https://example.com/spec"}, http.StatusCreated, &link)
	env.admin.expect(t, http.MethodPost, links, map[string]string{"url": "https://example.com/spec"}, http.StatusConflict)
	env.admin.expect(t, http.MethodDelete, links+"/"+link.ID.String(), nil, http.StatusNoContent)

	r.wait(t, "blocker.added", 2)
	r.wait(t, "blocker.removed", 2)
	scoped.wait(t, "blocker.added", 1)
	scoped.wait(t, "blocker.removed", 1)
	scoped.wait(t, "link.added", 1)
	scoped.wait(t, "link.removed", 1)

	relations := map[any]string{}
	for _, e := range r.ofType("blocker.added") {
		relations[e.Data.Task["key"]] = e.Data.Blocker.Relation
	}
	if len(relations) != 2 || relations[tk.TaskID] != "blocked_by" || relations[dep.TaskID] != "blocking" {
		t.Fatalf("blocker.added: got relations %v", relations)
	}
	added := scoped.ofType("blocker.added")
	if len(added) != 1 || added[0].Data.Task["key"] != tk.TaskID {
		t.Fatalf("scoped webhook got %+v, want only its own project's task", added)
	}
	if b := added[0].Data.Blocker.Task; b["key"] != dep.TaskID || b["title"] != nil {
		t.Fatalf("blocker: got %v, want the other task's key and no title", b)
	}
	if got := scoped.ofType("link.added"); len(got) != 1 || got[0].Data.Link.URL != "https://example.com/spec" {
		t.Fatalf("link.added: got %+v", got)
	}
}

func TestWebhookPullRequests(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	conn := newGitHubConnection(t, p)
	r := newReceiver(t)
	newWebhook(t, p, r, nil)
	tk := env.admin.createTask(t, p, map[string]any{})
	t0 := time.Now().Add(-time.Hour)
	send := func(title, state string, merged bool, at time.Time) {
		t.Helper()
		if s := sendGitHubPR(t, conn, githubEvent{Number: 5, Title: title, Branch: "b", State: state, Merged: merged, At: at}); s != http.StatusOK {
			t.Fatalf("git webhook: %d", s)
		}
	}
	send(tk.TaskID, "open", false, t0)
	send(tk.TaskID, "closed", true, t0.Add(time.Minute))
	send("No key", "closed", true, t0.Add(2*time.Minute))
	r.wait(t, "pull_request.linked", 1)
	r.wait(t, "pull_request.state_changed", 1)
	r.wait(t, "pull_request.unlinked", 1)

	// The task is still open and auto-close is off, so only the event tells receivers about the merge.
	got := r.ofType("pull_request.state_changed")[0].Data
	if got.Actor != nil || got.Task["key"] != tk.TaskID || got.PullRequest.Number != 5 || got.PullRequest.State != "merged" {
		t.Fatalf("pull_request.state_changed: got %+v", got)
	}
	if c := got.Changes["state"]; c["from"] != "open" || c["to"] != "merged" {
		t.Fatalf("pull_request.state_changed: got changes %v", c)
	}
}

func TestWebhookMoveToAnotherWorkspaceHidesContents(t *testing.T) {
	t.Parallel()
	from, to := newProject(t), newProject(t)
	old, dest := newReceiver(t), newReceiver(t)
	newWebhook(t, from, old, nil)
	newWebhook(t, to, dest, nil)

	tk := env.admin.createTask(t, from, map[string]any{"title": "Secret plan"})
	env.admin.must(t, http.MethodPost, from.path("/tasks/%d/move", tk.TaskNumber), map[string]string{"target_project_key": to.Key}, http.StatusOK, nil)
	old.wait(t, "task.moved", 1)
	dest.wait(t, "task.moved", 1)

	left := old.ofType("task.moved")[0].Data
	if left.Task["key"] != tk.TaskID || left.Task["title"] != nil || left.Project.Key != from.Key {
		t.Fatalf("old workspace got %+v, want only the keys", left)
	}
	if arrived := dest.ofType("task.moved")[0].Data; arrived.Task["title"] != "Secret plan" || arrived.Project.Key != to.Key {
		t.Fatalf("new workspace got %+v", arrived)
	}
}

func TestWebhookProjectScopeAndEvents(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	other := newProjectIn(t, p.WorkspaceKey, p.WorkspaceID)
	r := newReceiver(t)
	newWebhook(t, p, r, map[string]any{"events": []string{"task.created"}, "project_scope": "only", "project_ids": []uuid.UUID{p.ID}})

	env.admin.createTask(t, other, map[string]any{"title": "Elsewhere"})
	tk := env.admin.createTask(t, p, map[string]any{"title": "Here"})
	env.admin.comment(t, p, tk.TaskNumber, "not subscribed")
	last := env.admin.createTask(t, p, map[string]any{"title": "Last"})
	r.wait(t, "task.created", 2)

	for _, e := range r.ofType("task.created") {
		if e.Data.Project.Key != p.Key {
			t.Fatalf("got an event from %s", e.Data.Project.Key)
		}
	}
	if n := len(r.ofType("comment.created")); n != 0 {
		t.Fatalf("got %d comment events without a subscription (last task %s)", n, last.TaskID)
	}
}

func TestWebhookRetriesWithTheSameID(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	r := newReceiver(t)
	w := newWebhook(t, p, r, nil)
	r.set(w.Secret, http.StatusInternalServerError)

	env.admin.createTask(t, p, map[string]any{"title": "Flaky"})
	r.wait(t, "task.created", 1)
	r.set(w.Secret, http.StatusOK)
	r.wait(t, "task.created", 2)
	if got := r.ofType("task.created"); got[0].ID == "" || got[0].ID != got[1].ID {
		t.Fatalf("got webhook-ids %q and %q, want the same one", got[0].ID, got[1].ID)
	}

	var page struct {
		Deliveries []struct {
			ID       uuid.UUID `json:"id"`
			Status   string    `json:"status"`
			Attempts int       `json:"attempts"`
		} `json:"deliveries"`
	}
	eventually(t, 10*time.Second, "the delivery to be recorded", func() bool {
		env.admin.must(t, http.MethodGet, p.webhookPath(w, "/deliveries"), nil, http.StatusOK, &page)
		return len(page.Deliveries) == 1 && page.Deliveries[0].Status == "succeeded" && page.Deliveries[0].Attempts == 2
	})
	env.admin.must(t, http.MethodPost, p.webhookPath(w, "/deliveries/"+page.Deliveries[0].ID.String()+"/redeliver"), nil, http.StatusNoContent, nil)
	r.wait(t, "task.created", 3)
}

// A process killed mid-send leaves a claimed delivery behind; whoever runs next must send it.
func TestWebhookDeliveryOutlivesItsProcess(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	r := newReceiver(t)
	w := newWebhook(t, p, r, nil)

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, env.dbURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	_, err = pool.Exec(ctx, `
		WITH e AS (
			INSERT INTO webhook_events (project_id, type, payload) VALUES ($1, 'task.created', '{"type":"task.created","data":{}}') RETURNING id
		)
		INSERT INTO webhook_deliveries (webhook_id, event_id, attempts, next_attempt_at)
		SELECT $2, e.id, 1, NOW() + INTERVAL '1 second' FROM e`, p.ID, w.ID)
	if err != nil {
		t.Fatal(err)
	}
	r.wait(t, "task.created", 1)
}

func TestWebhookSecretRotationAndDisable(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	r := newReceiver(t)
	w := newWebhook(t, p, r, nil)

	// The receiver keeps checking with the old secret.
	env.admin.must(t, http.MethodPost, p.webhookPath(w, "/rotate_secret"), nil, http.StatusOK, nil)
	var res struct {
		StatusCode int    `json:"status_code"`
		Error      string `json:"error"`
	}
	env.admin.must(t, http.MethodPost, p.webhookPath(w, "/test"), nil, http.StatusOK, &res)
	if res.StatusCode != http.StatusOK || res.Error != "" {
		t.Fatalf("test event: got %+v", res)
	}
	r.wait(t, "ping", 1)

	env.admin.must(t, http.MethodPatch, p.webhookPath(w, ""), map[string]any{"enabled": false}, http.StatusOK, nil)
	env.admin.createTask(t, p, map[string]any{"title": "While off"})
	env.admin.must(t, http.MethodPatch, p.webhookPath(w, ""), map[string]any{"enabled": true}, http.StatusOK, nil)
	env.admin.createTask(t, p, map[string]any{"title": "While on"})
	r.wait(t, "task.created", 1)
	if got := r.ofType("task.created"); len(got) != 1 || got[0].Data.Task["title"] != "While on" {
		t.Fatalf("got %+v, want only the task created while enabled", got)
	}
}

func TestWebhookAccess(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	path := "/workspaces/" + p.WorkspaceKey + "/webhooks"
	body := func(url string) map[string]any {
		return map[string]any{"name": "Hook", "url": url, "events": []string{"task.created"}}
	}

	// main_test allows loopback only, so every other internal address stays blocked.
	for _, url := range []string{"https://10.0.0.1/hook", "http://169.254.169.254/latest", "https://[fd00::1]/", "ftp://127.0.0.1"} {
		env.admin.expect(t, http.MethodPost, path, body(url), http.StatusBadRequest)
	}

	member, wsAdmin := newUser(t), newUser(t)
	joinWorkspace(t, p.WorkspaceKey, member, "member")
	joinWorkspace(t, p.WorkspaceKey, wsAdmin, "admin")
	member.expect(t, http.MethodGet, path, nil, http.StatusForbidden)
	wsAdmin.expect(t, http.MethodPost, path, body("http://127.0.0.1:9/hook"), http.StatusCreated)
	wsAdmin.expect(t, http.MethodGet, "/admin/settings/webhooks", nil, http.StatusForbidden)

	var listed []map[string]any
	wsAdmin.must(t, http.MethodGet, path, nil, http.StatusOK, &listed)
	if len(listed) != 1 || listed[0]["secret"] != nil {
		t.Fatalf("got %v, want one webhook without its secret", listed)
	}
}
