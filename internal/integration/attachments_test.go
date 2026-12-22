//go:build integration

package integration

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// mcpTool calls one MCP tool with a PAT and returns the raw response.
func mcpTool(t *testing.T, token, name string, args map[string]any) string {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": name, "arguments": args},
	})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, env.baseURL+"/mcp", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

func TestMCPReadsAttachments(t *testing.T) {
	t.Parallel()
	p1, p2 := newProject(t), newProject(t)
	alice := newUser(t)
	p1.addMember(t, alice, "member")
	p2.addMember(t, alice, "member")

	type attached struct {
		ID uuid.UUID `json:"id"`
	}
	attach := func(path, text string) string {
		t.Helper()
		var a attached
		id := alice.upload(t, "note.txt", []byte(text))
		alice.must(t, http.MethodPost, path, map[string]string{"upload_id": id.String()}, http.StatusCreated, &a)
		return a.ID.String()
	}
	t1 := alice.createTask(t, p1, map[string]any{})
	t2 := alice.createTask(t, p2, map[string]any{})
	commentID := alice.comment(t, p1, t1.TaskNumber, "see file")
	alice.comment(t, p1, t1.TaskNumber, "no file")

	onTask, onComment, elsewhere := "task-"+randomHex(8), "comment-"+randomHex(8), "other-"+randomHex(8)
	taskFile := attach(p1.path("/tasks/%d/attachments", t1.TaskNumber), onTask)
	commentFile := attach(p1.path("/tasks/%d/comments/%s/attachments", t1.TaskNumber, commentID), onComment)
	otherFile := attach(p2.path("/tasks/%d/attachments", t2.TaskNumber), elsewhere)

	var comments []struct {
		ID              uuid.UUID `json:"id"`
		AttachmentCount *int      `json:"attachment_count"`
	}
	alice.must(t, http.MethodGet, p1.path("/tasks/%d/comments", t1.TaskNumber), nil, http.StatusOK, &comments)
	if len(comments) != 2 {
		t.Fatalf("got %d comments, want 2", len(comments))
	}
	for _, c := range comments {
		want := 0
		if c.ID == commentID {
			want = 1
		}
		if c.AttachmentCount == nil || *c.AttachmentCount != want {
			t.Errorf("comment %s attachment_count = %v, want %d", c.ID, c.AttachmentCount, want)
		}
	}

	_, tok := alice.pat(t, selected(map[string]string{"tasks": "read", "uploads": "read"}, p1.ID))
	args := func(p project, num int, id string) map[string]any {
		return map[string]any{"project_key": p.Key, "task_number": num, "attachment_id": id}
	}
	withComment := args(p1, t1.TaskNumber, commentFile)
	withComment["comment_id"] = commentID.String()

	if out := mcpTool(t, tok.Token, "read_attachment", args(p1, t1.TaskNumber, taskFile)); !strings.Contains(out, onTask) {
		t.Errorf("task attachment was not read: %s", out)
	}
	if out := mcpTool(t, tok.Token, "read_attachment", withComment); !strings.Contains(out, onComment) {
		t.Errorf("comment attachment was not read: %s", out)
	}
	for _, a := range []map[string]any{args(p2, t2.TaskNumber, otherFile), args(p1, t1.TaskNumber, otherFile)} {
		if out := mcpTool(t, tok.Token, "read_attachment", a); strings.Contains(out, elsewhere) {
			t.Errorf("read a file outside the token's projects: %s", out)
		}
	}

	_, noUploads := alice.pat(t, selected(map[string]string{"tasks": "read"}, p1.ID))
	if out := mcpTool(t, noUploads.Token, "read_attachment", args(p1, t1.TaskNumber, taskFile)); strings.Contains(out, onTask) {
		t.Errorf("read a file without the Uploads permission: %s", out)
	}
}
