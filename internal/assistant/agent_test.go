package assistant

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"

	"bureaucat/internal/store"
)

type memoryStore struct {
	store.Querier
	rows []store.AssistantMessage
}

func (m *memoryStore) ListAssistantMessages(context.Context, uuid.UUID) ([]store.AssistantMessage, error) {
	return m.rows, nil
}

func (m *memoryStore) CreateAssistantMessage(_ context.Context, p store.CreateAssistantMessageParams) (store.AssistantMessage, error) {
	row := store.AssistantMessage{
		Role: p.Role, Content: p.Content, ToolCalls: p.ToolCalls, ToolCallID: p.ToolCallID,
		ToolName: p.ToolName, Attachments: p.Attachments, Meta: p.Meta,
	}
	m.rows = append(m.rows, row)
	return row, nil
}

type events []Event

func (e *events) Emit(ev Event) { *e = append(*e, ev) }

func TestTruncatedToolCall(t *testing.T) {
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body json.RawMessage
		_ = json.NewDecoder(r.Body).Decode(&body)
		requests = append(requests, string(body))
		if len(requests) == 1 {
			_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"length","message":{"tool_calls":[{"id":"c1","type":"function","function":{"name":"edit_canvas","arguments":"{\"project_key\":\"ENG\",\"ops\":[{"}}]}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"finish_reason":"stop","message":{"content":"Too long for one card."}}]}`))
	}))
	defer srv.Close()

	db := &memoryStore{rows: []store.AssistantMessage{{Role: RoleUser, Content: "copy the PDF"}}}
	run := &runState{provider: &openAIProvider{baseURL: srv.URL}, noFiles: true}
	var got events
	// The service has no executor, so running the cut-off call would panic.
	if err := (&Service{store: db}).loop(t.Context(), run, &got); err != nil {
		t.Fatal(err)
	}

	if len(requests) != 2 || len(db.rows) != 4 {
		t.Fatalf("requests = %d, rows = %+v", len(requests), db.rows)
	}
	if r := db.rows[2]; r.Role != RoleTool || r.ToolCallID != "c1" || r.Content != truncatedCall {
		t.Errorf("tool result = %+v", r)
	}
	if len(got) != 2 || got[0].Status != "error" || got[1].Text != "Too long for one card." {
		t.Errorf("events = %+v", got)
	}
}

func TestToolErrorRe(t *testing.T) {
	for out, want := range map[string]bool{
		`HTTP 422: {}`:                    true,
		`missing required argument "ops"`: true,
		truncatedCall:                     true,
		`HTTP 204: ok`:                    false,
		`{"ok":true}`:                     false,
	} {
		if got := toolErrorRe.MatchString(out); got != want {
			t.Errorf("toolErrorRe(%q) = %v, want %v", out, got, want)
		}
	}
}

func TestCanvasOpsParam(t *testing.T) {
	tool := toolByName("edit_canvas")
	raw, err := json.Marshal(tool.InputSchema())
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"const":"appendText"`, `"const":"highlight"`, `"occurrence"`, "Highlighting:"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("edit_canvas schema has no %s", want)
		}
	}
	for _, refused := range []string{"createPage", `"const":"comment"`} {
		if strings.Contains(string(raw), refused) {
			t.Errorf("edit_canvas offers %s, which is refused", refused)
		}
	}
}
