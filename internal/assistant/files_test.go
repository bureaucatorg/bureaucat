package assistant

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"bureaucat/internal/store"
)

func TestFileKind(t *testing.T) {
	tests := []struct{ mime, name, want string }{
		{"image/png", "a.png", "image"},
		{"application/pdf", "a.pdf", "pdf"},
		{"text/csv; charset=utf-8", "a.csv", "text"},
		{"application/json", "a", "text"},
		{"application/octet-stream", "notes.MD", "text"},
		{"application/zip", "a.zip", ""},
		{"image/svg+xml", "a.svg", ""},
	}
	for _, tt := range tests {
		if got := fileKind(tt.mime, tt.name); got != tt.want {
			t.Errorf("fileKind(%q, %q) = %q, want %q", tt.mime, tt.name, got, tt.want)
		}
	}
}

func TestSanitizeFiles(t *testing.T) {
	files := []ChatFile{{ID: "abc123", Name: " a.txt ", Size: -1}, {ID: "../etc", Name: "bad"}}
	for i := 0; i < 20; i++ {
		files = append(files, ChatFile{ID: "x", Name: "x"})
	}
	got := sanitizeFiles(files)
	if len(got) != maxChatFiles || got[0].Name != "a.txt" || got[0].Size != 0 || got[1].ID != "x" {
		t.Errorf("sanitizeFiles = %+v", got)
	}
}

func TestReadFileHistory(t *testing.T) {
	id := uuid.New()
	att, _ := json.Marshal([]Attachment{{UploadID: id, Filename: "shot.png", MimeType: "image/png"}})
	calls, _ := json.Marshal([]ToolCall{{ID: "c1", Name: readFileTool}})
	rows := []store.AssistantMessage{
		{Role: RoleUser, Content: "what is in it?", Attachments: att},
		{Role: RoleAssistant, ToolCalls: calls},
		{Role: RoleTool, ToolCallID: "c1", ToolName: readFileTool, Content: "Contents of shot.png follow.", Attachments: att},
	}
	msgs := buildHistory(rows)
	if len(msgs) != 3 || len(msgs[2].ToolResults) != 1 {
		t.Fatalf("buildHistory = %+v", msgs)
	}
	files := msgs[2].ToolResults[0].Files
	if len(files) != 1 || files[0].UploadID != id {
		t.Fatalf("read_file result files = %+v", files)
	}
	if !conversationAttachmentOK(rows, strings.ToUpper(id.String())) || conversationAttachmentOK(rows, uuid.NewString()) {
		t.Error("conversationAttachment should match attached uploads only")
	}
	if !stripFiles(msgs) || len(msgs[2].ToolResults[0].Files) != 0 || stripFiles(msgs) {
		t.Error("stripFiles should drop files once")
	}
}

func conversationAttachmentOK(rows []store.AssistantMessage, id string) bool {
	return conversationAttachment(rows, id) != nil
}
