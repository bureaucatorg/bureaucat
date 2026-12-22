package assistant

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

func TestAttachmentListTarget(t *testing.T) {
	args := map[string]any{"project_key": "ENG", "task_number": float64(42)}
	if got, err := AttachmentListTarget(args); err != nil || got != "/api/v1/projects/ENG/tasks/42/attachments" {
		t.Errorf("task target = %q, %v", got, err)
	}
	args["comment_id"] = "c1"
	if got, err := AttachmentListTarget(args); err != nil || got != "/api/v1/projects/ENG/tasks/42/comments/c1/attachments" {
		t.Errorf("comment target = %q, %v", got, err)
	}
	if _, err := AttachmentListTarget(map[string]any{"project_key": "ENG"}); err == nil {
		t.Error("a missing task number should fail")
	}
}

func TestFindAttachment(t *testing.T) {
	id, upload := uuid.New(), uuid.New()
	list := []byte(`[{"id":"` + id.String() + `","upload_id":"` + upload.String() + `","filename":"a.txt","mime_type":"text/plain","size_bytes":3}]`)
	for _, key := range []uuid.UUID{id, upload} {
		a, err := FindAttachment(list, map[string]any{"attachment_id": key.String()})
		if err != nil || a.UploadID != upload || a.Filename != "a.txt" || a.SizeBytes != 3 {
			t.Errorf("FindAttachment(%s) = %+v, %v", key, a, err)
		}
	}
	for _, bad := range []string{uuid.NewString(), "nope", ""} {
		if _, err := FindAttachment(list, map[string]any{"attachment_id": bad}); err == nil {
			t.Errorf("FindAttachment(%q) should fail", bad)
		}
	}
}

func TestAttachmentToolAllowed(t *testing.T) {
	grant := func(perms auth.PATPermissions) *auth.PATGrant {
		return &auth.PATGrant{Permissions: perms, AllProjects: true}
	}
	if AttachmentToolAllowed(nil) ||
		AttachmentToolAllowed(grant(auth.PATPermissions{auth.PATTasks: auth.PATWrite})) ||
		AttachmentToolAllowed(grant(auth.PATPermissions{auth.PATUploads: auth.PATWrite})) {
		t.Error("read_attachment needs both Tasks and Uploads read")
	}
	if !AttachmentToolAllowed(grant(auth.PATPermissions{auth.PATTasks: auth.PATRead, auth.PATUploads: auth.PATRead})) {
		t.Error("Tasks and Uploads read should allow read_attachment")
	}
}

func TestReadAttachmentHistoryKeepsFiles(t *testing.T) {
	att, _ := json.Marshal([]Attachment{{UploadID: uuid.New(), Filename: "shot.png", MimeType: "image/png"}})
	calls, _ := json.Marshal([]ToolCall{{ID: "c1", Name: attachmentTool.Name}})
	msgs := buildHistory([]store.AssistantMessage{
		{Role: RoleUser, Content: "what is in it?"},
		{Role: RoleAssistant, ToolCalls: calls},
		{Role: RoleTool, ToolCallID: "c1", ToolName: attachmentTool.Name, Content: "Contents follow.", Attachments: att},
	})
	if len(msgs) != 3 || len(msgs[2].ToolResults) != 1 || len(msgs[2].ToolResults[0].Files) != 1 {
		t.Fatalf("buildHistory = %+v", msgs)
	}
}
