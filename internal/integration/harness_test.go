//go:build integration

package integration

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
)

const testPassword = "Str0ng!Passw0rd"

var seq atomic.Int64

func next() int64 { return seq.Add(1) }

type user struct {
	ID        uuid.UUID `json:"id"`
	Username  string    `json:"username"`
	Email     string    `json:"email"`
	FirstName string    `json:"first_name"`
	LastName  string    `json:"last_name"`
	UserType  string    `json:"user_type"`
}

// client is one signed-in user talking to the API over real HTTP.
type client struct {
	User  user
	token string
}

func (c *client) setAuth(body []byte) error {
	var res struct {
		User        user   `json:"user"`
		AccessToken string `json:"access_token"`
	}
	if err := json.Unmarshal(body, &res); err != nil {
		return err
	}
	c.User, c.token = res.User, res.AccessToken
	return nil
}

func (c *client) send(method, path, contentType string, body io.Reader) (int, []byte) {
	req, err := http.NewRequest(method, env.baseURL+"/api/v1"+path, body)
	if err != nil {
		panic(err)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	if c.token != "" {
		req.Header.Set("Authorization", "Bearer "+c.token)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		panic(err)
	}
	defer res.Body.Close()
	out, _ := io.ReadAll(res.Body)
	return res.StatusCode, out
}

// call sends body as JSON (nil for none) and returns the status and raw response.
func (c *client) call(method, path string, body any) (int, []byte) {
	if body == nil {
		return c.send(method, path, "", nil)
	}
	b, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return c.send(method, path, "application/json", bytes.NewReader(b))
}

// must fails the test unless the call returns want, then decodes into out when non-nil.
func (c *client) must(t *testing.T, method, path string, body any, want int, out any) {
	t.Helper()
	status, res := c.call(method, path, body)
	if status != want {
		t.Fatalf("%s %s as %s: got %d, want %d: %s", method, path, c.User.Username, status, want, res)
	}
	if out != nil {
		if err := json.Unmarshal(res, out); err != nil {
			t.Fatalf("%s %s: decode: %v: %s", method, path, err, res)
		}
	}
}

// expect asserts only the status, for calls that should be refused.
func (c *client) expect(t *testing.T, method, path string, body any, want int) {
	t.Helper()
	c.must(t, method, path, body, want, nil)
}

func (c *client) upload(t *testing.T, filename string, data []byte) uuid.UUID {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	fw.Write(data)
	mw.Close()
	status, res := c.send(http.MethodPost, "/uploads", mw.FormDataContentType(), &buf)
	if status != http.StatusCreated {
		t.Fatalf("upload: got %d: %s", status, res)
	}
	var out struct {
		ID uuid.UUID `json:"id"`
	}
	if err := json.Unmarshal(res, &out); err != nil {
		t.Fatal(err)
	}
	return out.ID
}

// newUser creates a regular user through the admin API and signs them in.
func newUser(t *testing.T) *client {
	t.Helper()
	n := next()
	username := fmt.Sprintf("user%d", n)
	email := username + "@example.test"
	env.admin.must(t, http.MethodPost, "/admin/users", map[string]string{
		"username":   username,
		"email":      email,
		"password":   testPassword,
		"first_name": "User",
		"last_name":  fmt.Sprint(n),
		"user_type":  "user",
	}, http.StatusCreated, nil)
	return signin(t, username)
}

func signin(t *testing.T, identifier string) *client {
	t.Helper()
	c := &client{}
	status, body := c.call(http.MethodPost, "/signin", map[string]string{"identifier": identifier, "password": testPassword})
	if status != http.StatusOK {
		t.Fatalf("signin %s: %d %s", identifier, status, body)
	}
	if err := c.setAuth(body); err != nil {
		t.Fatal(err)
	}
	return c
}

type project struct {
	ID           uuid.UUID `json:"id"`
	Key          string    `json:"project_key"`
	WorkspaceID  uuid.UUID `json:"workspace_id"`
	WorkspaceKey string    `json:"-"`
}

// newProject creates a workspace and project owned by the global admin.
func newProject(t *testing.T) project {
	t.Helper()
	n := next()
	var ws struct {
		ID  uuid.UUID `json:"id"`
		Key string    `json:"workspace_key"`
	}
	env.admin.must(t, http.MethodPost, "/workspaces", map[string]string{
		"workspace_key": fmt.Sprintf("W%d", n),
		"name":          "Workspace " + t.Name(),
	}, http.StatusCreated, &ws)
	return newProjectIn(t, ws.Key, ws.ID)
}

// newProjectIn creates a project owned by the global admin in an existing workspace.
func newProjectIn(t *testing.T, workspaceKey string, workspaceID uuid.UUID) project {
	t.Helper()
	var p project
	env.admin.must(t, http.MethodPost, "/projects", map[string]string{
		"project_key":  fmt.Sprintf("P%d", next()),
		"name":         "Project " + t.Name(),
		"workspace_id": workspaceID.String(),
	}, http.StatusCreated, &p)
	p.WorkspaceKey = workspaceKey
	return p
}

// joinWorkspace adds c to the workspace with the given role, if not already in it.
func joinWorkspace(t *testing.T, workspaceKey string, c *client, role string) {
	t.Helper()
	status, body := env.admin.call(http.MethodPost, "/workspaces/"+workspaceKey+"/members", map[string]string{
		"user_id": c.User.ID.String(),
		"role":    role,
	})
	if status != http.StatusCreated && status != http.StatusConflict {
		t.Fatalf("join workspace %s: %d %s", workspaceKey, status, body)
	}
}

// addMember gives c the role ("guest", "member" or "admin") on p, joining its
// workspace first.
func (p project) addMember(t *testing.T, c *client, role string) {
	t.Helper()
	joinWorkspace(t, p.WorkspaceKey, c, "member")
	env.admin.must(t, http.MethodPost, "/projects/"+p.Key+"/members", map[string]string{
		"user_id": c.User.ID.String(),
		"role":    role,
	}, http.StatusCreated, nil)
}

func (p project) path(format string, args ...any) string {
	return "/projects/" + p.Key + fmt.Sprintf(format, args...)
}

type task struct {
	ID         uuid.UUID `json:"id"`
	TaskNumber int       `json:"task_number"`
	TaskID     string    `json:"task_id"`
	Title      string    `json:"title"`
	StateID    uuid.UUID `json:"state_id"`
	StateName  string    `json:"state_name"`
	CreatedBy  uuid.UUID `json:"created_by"`
	Assignees  []struct {
		UserID uuid.UUID `json:"user_id"`
	} `json:"assignees"`
	Followers []struct {
		UserID uuid.UUID `json:"user_id"`
	} `json:"followers"`
}

func (tk task) hasFollower(id uuid.UUID) bool {
	for _, f := range tk.Followers {
		if f.UserID == id {
			return true
		}
	}
	return false
}

func (c *client) createTask(t *testing.T, p project, body map[string]any) task {
	t.Helper()
	if _, ok := body["title"]; !ok {
		body["title"] = "Task " + t.Name()
	}
	var tk task
	c.must(t, http.MethodPost, p.path("/tasks"), body, http.StatusCreated, &tk)
	return tk
}

func (c *client) getTask(t *testing.T, p project, num int) task {
	t.Helper()
	var tk task
	c.must(t, http.MethodGet, p.path("/tasks/%d", num), nil, http.StatusOK, &tk)
	return tk
}

func (c *client) comment(t *testing.T, p project, num int, content string) uuid.UUID {
	t.Helper()
	var res struct {
		ID uuid.UUID `json:"id"`
	}
	c.must(t, http.MethodPost, p.path("/tasks/%d/comments", num), map[string]string{"content": content}, http.StatusCreated, &res)
	return res.ID
}

func (c *client) follow(t *testing.T, p project, num int) {
	t.Helper()
	c.must(t, http.MethodPost, p.path("/tasks/%d/follow", num), nil, http.StatusOK, nil)
}

// mention renders the markdown mention syntax the server parses.
func mention(c *client) string {
	return fmt.Sprintf("[@%s %s](/profile/%s)", c.User.FirstName, c.User.LastName, c.User.ID)
}

type notification struct {
	ID           uuid.UUID `json:"id"`
	TaskID       uuid.UUID `json:"task_id"`
	ActivityType string    `json:"activity_type"`
	ActorID      uuid.UUID `json:"actor_id"`
	EventCount   int       `json:"event_count"`
	Mentioned    bool      `json:"mentioned"`
}

func (c *client) notifications(t *testing.T) []notification {
	t.Helper()
	var res struct {
		Activities []notification `json:"activities"`
	}
	c.must(t, http.MethodGet, "/me/notifications?per_page=100", nil, http.StatusOK, &res)
	return res.Activities
}

func (c *client) notificationsFor(t *testing.T, taskID uuid.UUID) []notification {
	t.Helper()
	var out []notification
	for _, n := range c.notifications(t) {
		if n.TaskID == taskID {
			out = append(out, n)
		}
	}
	return out
}

func (c *client) setEmailNotifications(t *testing.T, enabled bool) {
	t.Helper()
	c.must(t, http.MethodPut, "/me/notification_settings", map[string]bool{"email_enabled": enabled}, http.StatusNoContent, nil)
}

// eventually polls cond until it holds, for work the server does in the background.
func eventually(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %s", timeout, what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}
