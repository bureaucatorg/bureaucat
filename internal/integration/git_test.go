//go:build integration

package integration

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
)

type gitConnection struct {
	ID     uuid.UUID `json:"id"`
	Secret string    `json:"secret"`
}

type gitPRList struct {
	Connected    bool    `json:"connected"`
	PullRequests []gitPR `json:"pull_requests"`
	Unlinked     []gitPR `json:"unlinked_pull_requests"`
}

type gitPR struct {
	ID     uuid.UUID `json:"id"`
	Repo   string    `json:"repo"`
	Number int       `json:"number"`
	State  string    `json:"state"`
}

func newGitHubConnection(t *testing.T, p project) gitConnection {
	t.Helper()
	var conn gitConnection
	env.admin.must(t, http.MethodPost, "/workspaces/"+p.WorkspaceKey+"/git/connections", map[string]any{
		"provider": "github",
		"name":     "GitHub " + t.Name(),
	}, http.StatusCreated, &conn)
	return conn
}

// githubEvent is the minimal pull_request payload the parser reads.
type githubEvent struct {
	Number int
	Title  string
	Body   string
	Branch string
	State  string
	Merged bool
	At     time.Time
}

func sendGitHubPR(t *testing.T, conn gitConnection, ev githubEvent) int {
	t.Helper()
	payload := map[string]any{
		"action": "synchronize",
		"pull_request": map[string]any{
			"number": ev.Number, "title": ev.Title, "body": ev.Body,
			"html_url": fmt.Sprintf("https://github.example/acme/api/pull/%d", ev.Number),
			"state":    ev.State, "merged": ev.Merged, "draft": false,
			"updated_at": ev.At.UTC().Format(time.RFC3339),
			"user":       map[string]any{"login": "octo"},
			"head":       map[string]any{"ref": ev.Branch},
			"base":       map[string]any{"ref": "main"},
		},
		"repository": map[string]any{"id": 4242, "full_name": "acme/api"},
	}
	body, _ := json.Marshal(payload)
	mac := hmac.New(sha256.New, []byte(conn.Secret))
	mac.Write(body)
	req, _ := http.NewRequest(http.MethodPost, env.baseURL+"/api/v1/webhooks/git/"+conn.ID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-GitHub-Event", "pull_request")
	req.Header.Set("X-Hub-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, res.Body)
	return res.StatusCode
}

func completedState(t *testing.T, p project) uuid.UUID {
	t.Helper()
	var states []struct {
		ID        uuid.UUID `json:"id"`
		StateType string    `json:"state_type"`
	}
	env.admin.must(t, http.MethodGet, p.path("/states"), nil, http.StatusOK, &states)
	for _, s := range states {
		if s.StateType == "completed" {
			return s.ID
		}
	}
	t.Fatal("project has no completed state")
	return uuid.Nil
}

func TestGitWebhookLinksAndAutoCloses(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	conn := newGitHubConnection(t, p)
	done := completedState(t, p)
	env.admin.must(t, http.MethodPut, p.path("/git/settings"), map[string]any{"auto_close": true, "close_state_id": done}, http.StatusOK, nil)

	tk := env.admin.createTask(t, p, map[string]any{})
	other := env.admin.createTask(t, p, map[string]any{})
	t0 := time.Now().Add(-time.Hour)
	branch := fmt.Sprintf("feature/%s-%d-login", p.Key, tk.TaskNumber)

	if s := sendGitHubPR(t, conn, githubEvent{Number: 1, Title: "Login", Branch: branch, State: "open", At: t0}); s != http.StatusOK {
		t.Fatalf("webhook: %d", s)
	}
	if s := sendGitHubPR(t, conn, githubEvent{Number: 2, Title: fmt.Sprintf("%s-%d tests", p.Key, tk.TaskNumber), Branch: "tests", State: "open", At: t0}); s != http.StatusOK {
		t.Fatalf("webhook: %d", s)
	}
	var list gitPRList
	env.admin.must(t, http.MethodGet, p.path("/tasks/%d/pull_requests", tk.TaskNumber), nil, http.StatusOK, &list)
	if !list.Connected || len(list.PullRequests) != 2 {
		t.Fatalf("got %+v, want connected with 2 PRs", list)
	}

	// One PR merged, one still open: nothing closes.
	sendGitHubPR(t, conn, githubEvent{Number: 1, Title: "Login", Branch: branch, State: "closed", Merged: true, At: t0.Add(time.Minute)})
	if got := env.admin.getTask(t, p, tk.TaskNumber); got.StateID == done {
		t.Fatal("task closed while a linked PR is still open")
	}

	// A stale delivery must not reopen the merged PR.
	sendGitHubPR(t, conn, githubEvent{Number: 1, Title: "Login", Branch: branch, State: "open", At: t0})

	// Retitling PR 2 to another task moves the link and leaves only merged PR 1, so the task closes.
	sendGitHubPR(t, conn, githubEvent{Number: 2, Title: fmt.Sprintf("%s-%d tests", p.Key, other.TaskNumber), Branch: "tests", State: "open", At: t0.Add(2 * time.Minute)})
	if got := env.admin.getTask(t, p, tk.TaskNumber); got.StateID != done {
		t.Fatalf("task in %s, want auto-closed to %s", got.StateID, done)
	}
	env.admin.must(t, http.MethodGet, p.path("/tasks/%d/pull_requests", other.TaskNumber), nil, http.StatusOK, &list)
	if len(list.PullRequests) != 1 || list.PullRequests[0].Number != 2 {
		t.Fatalf("other task PRs = %+v, want PR 2", list.PullRequests)
	}

	var activity []struct {
		ActivityType string    `json:"activity_type"`
		ActorID      uuid.UUID `json:"actor_id"`
		Via          string    `json:"via"`
	}
	env.admin.must(t, http.MethodGet, p.path("/tasks/%d/activity", tk.TaskNumber), nil, http.StatusOK, &activity)
	seen := map[string]bool{}
	for _, a := range activity {
		if a.Via == "git" {
			if a.ActorID != uuid.Nil {
				t.Errorf("git activity %s has actor %s", a.ActivityType, a.ActorID)
			}
			seen[a.ActivityType] = true
		}
	}
	for _, want := range []string{"pr_linked", "pr_unlinked", "state_changed"} {
		if !seen[want] {
			t.Errorf("missing git activity %s in %v", want, seen)
		}
	}

	var verify struct {
		Valid bool `json:"valid"`
	}
	env.admin.must(t, http.MethodGet, p.path("/tasks/%d/activity/verify", tk.TaskNumber), nil, http.StatusOK, &verify)
	if !verify.Valid {
		t.Error("activity chain with actor-less rows does not verify")
	}
}

func TestGitWebhookRejectsBadSignature(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	conn := newGitHubConnection(t, p)
	bad := gitConnection{ID: conn.ID, Secret: "wrong"}
	if s := sendGitHubPR(t, bad, githubEvent{Number: 1, Title: "x", Branch: "x", State: "open", At: time.Now()}); s != http.StatusUnauthorized {
		t.Fatalf("bad signature: got %d, want 401", s)
	}
	var conns []struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	env.admin.must(t, http.MethodGet, "/workspaces/"+p.WorkspaceKey+"/git/connections", nil, http.StatusOK, &conns)
	if len(conns) != 1 || len(conns[0].Errors) != 1 {
		t.Fatalf("want one recorded delivery error, got %+v", conns)
	}
}

func TestGitAutoCloseRespectsWorkflow(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	conn := newGitHubConnection(t, p)
	done := completedState(t, p)

	tk := env.admin.createTask(t, p, map[string]any{})
	env.admin.must(t, http.MethodPut, p.path("/workflow"), map[string]any{
		"states":      []map[string]any{{"state_id": tk.StateID, "is_entry": true}, {"state_id": done}},
		"transitions": []map[string]any{},
	}, http.StatusOK, nil)
	env.admin.must(t, http.MethodPut, p.path("/workflow/enabled"), map[string]bool{"enabled": true}, http.StatusOK, nil)
	env.admin.must(t, http.MethodPut, p.path("/git/settings"), map[string]any{"auto_close": true, "close_state_id": done}, http.StatusOK, nil)

	sendGitHubPR(t, conn, githubEvent{Number: 7, Title: fmt.Sprintf("%s-%d", p.Key, tk.TaskNumber), Branch: "b", State: "closed", Merged: true, At: time.Now()})
	if got := env.admin.getTask(t, p, tk.TaskNumber); got.StateID == done {
		t.Fatal("auto-close bypassed the workflow")
	}
	var settings struct {
		Errors []struct {
			TaskID string `json:"task_id"`
		} `json:"errors"`
	}
	env.admin.must(t, http.MethodGet, p.path("/git/settings"), nil, http.StatusOK, &settings)
	if len(settings.Errors) != 1 || settings.Errors[0].TaskID != tk.TaskID {
		t.Fatalf("want one auto-close error for %s, got %+v", tk.TaskID, settings.Errors)
	}
}

func TestTaskLinks(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	viewer := newUser(t)
	p.addMember(t, viewer, "guest")
	tk := env.admin.createTask(t, p, map[string]any{})

	var link struct {
		ID uuid.UUID `json:"id"`
	}
	env.admin.must(t, http.MethodPost, p.path("/tasks/%d/links", tk.TaskNumber), map[string]string{"url": "https://example.com/spec", "title": "Spec"}, http.StatusCreated, &link)
	env.admin.expect(t, http.MethodPost, p.path("/tasks/%d/links", tk.TaskNumber), map[string]string{"url": "https://example.com/spec"}, http.StatusConflict)
	env.admin.expect(t, http.MethodPost, p.path("/tasks/%d/links", tk.TaskNumber), map[string]string{"url": "javascript:alert(1)"}, http.StatusBadRequest)
	viewer.expect(t, http.MethodPost, p.path("/tasks/%d/links", tk.TaskNumber), map[string]string{"url": "https://example.com/other"}, http.StatusForbidden)

	var links []struct {
		ID uuid.UUID `json:"id"`
	}
	var prList gitPRList
	viewer.must(t, http.MethodGet, p.path("/tasks/%d/pull_requests", tk.TaskNumber), nil, http.StatusOK, &prList)
	if prList.Connected {
		t.Error("a workspace without connections reports connected")
	}
	viewer.must(t, http.MethodGet, p.path("/tasks/%d/links", tk.TaskNumber), nil, http.StatusOK, &links)
	if len(links) != 1 {
		t.Fatalf("got %d links, want 1", len(links))
	}
	env.admin.expect(t, http.MethodDelete, p.path("/tasks/%d/links/%s", tk.TaskNumber, link.ID), nil, http.StatusNoContent)
}

func TestDeletingConnectionKeepsLinkedPRs(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	conn := newGitHubConnection(t, p)
	tk := env.admin.createTask(t, p, map[string]any{})
	title := fmt.Sprintf("%s-%d", p.Key, tk.TaskNumber)
	t0 := time.Now().Add(-time.Hour)
	sendGitHubPR(t, conn, githubEvent{Number: 3, Title: title, Branch: "b", State: "open", At: t0})

	env.admin.expect(t, http.MethodDelete, "/workspaces/"+p.WorkspaceKey+"/git/connections/"+conn.ID.String(), nil, http.StatusNoContent)
	var list gitPRList
	env.admin.must(t, http.MethodGet, p.path("/tasks/%d/pull_requests", tk.TaskNumber), nil, http.StatusOK, &list)
	if list.Connected || len(list.PullRequests) != 1 {
		t.Fatalf("after delete got %+v, want the PR kept and connected=false", list)
	}

	// A new connection delivering the same PR adopts the kept row instead of duplicating it.
	next := newGitHubConnection(t, p)
	sendGitHubPR(t, next, githubEvent{Number: 3, Title: title, Branch: "b", State: "closed", Merged: true, At: t0.Add(time.Minute)})
	env.admin.must(t, http.MethodGet, p.path("/tasks/%d/pull_requests", tk.TaskNumber), nil, http.StatusOK, &list)
	if len(list.PullRequests) != 1 || list.PullRequests[0].State != "merged" {
		t.Fatalf("after re-delivery got %+v, want one merged PR", list.PullRequests)
	}
}

func TestUnlinkAndRestorePullRequest(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	conn := newGitHubConnection(t, p)
	done := completedState(t, p)
	env.admin.must(t, http.MethodPut, p.path("/git/settings"), map[string]any{"auto_close": true, "close_state_id": done}, http.StatusOK, nil)
	viewer := newUser(t)
	p.addMember(t, viewer, "guest")

	tk := env.admin.createTask(t, p, map[string]any{})
	title := fmt.Sprintf("%s-%d", p.Key, tk.TaskNumber)
	t0 := time.Now().Add(-time.Hour)
	sendGitHubPR(t, conn, githubEvent{Number: 1, Title: title, Branch: "a", State: "open", At: t0})
	sendGitHubPR(t, conn, githubEvent{Number: 2, Title: title, Branch: "b", State: "open", At: t0})
	sendGitHubPR(t, conn, githubEvent{Number: 1, Title: title, Branch: "a", State: "closed", Merged: true, At: t0.Add(time.Minute)})

	list := func() gitPRList {
		t.Helper()
		var l gitPRList
		env.admin.must(t, http.MethodGet, p.path("/tasks/%d/pull_requests", tk.TaskNumber), nil, http.StatusOK, &l)
		return l
	}
	check := func(when string, linked, unlinked int) {
		t.Helper()
		if l := list(); len(l.PullRequests) != linked || len(l.Unlinked) != unlinked {
			t.Fatalf("%s: got %+v, want %d linked and %d unlinked", when, l, linked, unlinked)
		}
		if got := env.admin.getTask(t, p, tk.TaskNumber); got.StateID == done {
			t.Fatalf("%s: task was auto-closed", when)
		}
	}

	var open gitPR
	for _, pr := range list().PullRequests {
		if pr.Number == 2 {
			open = pr
		}
	}
	prPath := p.path("/tasks/%d/pull_requests/%s", tk.TaskNumber, open.ID)
	viewer.expect(t, http.MethodDelete, prPath, nil, http.StatusForbidden)
	env.admin.expect(t, http.MethodDelete, p.path("/tasks/%d/pull_requests/%s", tk.TaskNumber, uuid.New()), nil, http.StatusNotFound)

	// Only merged PR 1 is left, but unlinking by hand must not close the task.
	env.admin.expect(t, http.MethodDelete, prPath, nil, http.StatusNoContent)
	check("after unlink", 1, 1)

	sendGitHubPR(t, conn, githubEvent{Number: 2, Title: title + " again", Branch: "b", State: "open", At: t0.Add(2 * time.Minute)})
	check("after redelivery", 1, 1)

	// A second connection delivering the same PR must not bring it back either.
	second := newGitHubConnection(t, p)
	sendGitHubPR(t, second, githubEvent{Number: 2, Title: title, Branch: "b", State: "open", At: t0.Add(3 * time.Minute)})
	check("after delivery by another connection", 1, 1)

	env.admin.expect(t, http.MethodPost, prPath+"/restore", nil, http.StatusNoContent)
	check("after restore", 2, 0)

	env.admin.expect(t, http.MethodDelete, prPath, nil, http.StatusNoContent)
	sendGitHubPR(t, conn, githubEvent{Number: 2, Title: title, Branch: "b", State: "closed", Merged: true, At: t0.Add(4 * time.Minute)})
	check("after merging an unlinked PR", 1, 1)
}
