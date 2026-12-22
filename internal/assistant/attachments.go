package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"bureaucat/internal/auth"
	"bureaucat/internal/store"
)

// Largest files returned to a tool client outside the agent loop, such as an MCP client.
const (
	maxClientImage = 5 * mb
	maxClientPDF   = 10 * mb
)

// attachmentTool spans two routes (list, then download), so it is not part of the catalog.
var attachmentTool = Tool{
	Name:  "read_attachment",
	Title: "Read attachment",
	Description: "Read the contents of a file attached to a task or to one of its comments (text, images, PDFs). " +
		"Find it with list_task_attachments or list_comment_attachments first. Only use it when the user asks about what is inside a file.",
	Method: http.MethodGet,
	Params: []Param{
		pProject, pTask,
		{Name: "attachment_id", Type: "string", Required: true, Description: "Attachment UUID (the id field)"},
		{Name: "comment_id", Type: "string", Description: "Comment UUID, when the file is attached to a comment"},
	},
}

// AttachmentTool describes read_attachment for adapters such as the MCP server and the CLI.
func AttachmentTool() Tool { return attachmentTool }

// AttachmentToolAllowed reports whether a grant may both list a task's files and download them.
func AttachmentToolAllowed(grant *auth.PATGrant) bool {
	return grant != nil &&
		grant.AllowsRoute(http.MethodGet, "/api/v1"+ppt+"/attachments") &&
		grant.AllowsRoute(http.MethodGet, "/api/v1/uploads/{upload_id}")
}

// AttachmentListTarget returns the route listing the files the read_attachment args point into.
func AttachmentListTarget(args map[string]any) (string, error) {
	name := "list_task_attachments"
	if id, _ := args["comment_id"].(string); strings.TrimSpace(id) != "" {
		name = "list_comment_attachments"
	}
	target, _, err := toolByName(name).BuildRequest(args)
	return target, err
}

// FindAttachment picks the read_attachment target out of a list response; an upload_id works too.
func FindAttachment(list []byte, args map[string]any) (Attachment, error) {
	raw, _ := args["attachment_id"].(string)
	id, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return Attachment{}, errors.New("attachment_id must be a UUID")
	}
	var items []struct {
		ID uuid.UUID `json:"id"`
		Attachment
	}
	if err := json.Unmarshal(list, &items); err != nil {
		return Attachment{}, fmt.Errorf("decode attachments: %w", err)
	}
	for _, it := range items {
		if it.ID == id || it.UploadID == id {
			return it.Attachment, nil
		}
	}
	return Attachment{}, errors.New("no such file here; files on comments need their comment_id")
}

// readAttachment finds the file through the project's own list route, so the user's access applies.
func (s *Service) readAttachment(ctx context.Context, user store.GetUserByIDRow, args map[string]any, via string, imageMax, pdfMax int64) (string, *Attachment, bool) {
	if grant, ok := auth.PATGrantFromContext(ctx); ok && !AttachmentToolAllowed(grant) {
		return "HTTP 403: the token cannot read attachments", nil, false
	}
	target, err := AttachmentListTarget(args)
	if err != nil {
		return err.Error(), nil, false
	}
	rec, err := s.exec.do(ctx, user, http.MethodGet, target, nil, via)
	if err != nil {
		return err.Error(), nil, false
	}
	if rec.Code >= 400 {
		return fmt.Sprintf("HTTP %d: %s", rec.Code, truncate(rec.Body.String(), maxToolOutput)), nil, false
	}
	a, err := FindAttachment(rec.Body.Bytes(), args)
	if err != nil {
		return err.Error(), nil, false
	}
	return s.readContents(ctx, a, imageMax, pdfMax)
}

// ReadAttachment runs read_attachment outside the agent loop. Images and PDFs come back as file.
func (s *Service) ReadAttachment(ctx context.Context, user store.GetUserByIDRow, rawArgs json.RawMessage, via string) (text string, file *FileData, isErr bool) {
	text, a, ok := s.readAttachment(ctx, user, argsObject(rawArgs), via, maxClientImage, maxClientPDF)
	if !ok || a == nil {
		return text, nil, !ok
	}
	data, err := s.uploadBytes(ctx, a.UploadID, maxClientPDF)
	if err != nil {
		log.Printf("assistant: read upload %s: %v", a.UploadID, err)
		return "Could not read " + a.Filename + ".", nil, true
	}
	return text, &FileData{UploadID: a.UploadID, Name: a.Filename, MimeType: a.MimeType, Data: data}, false
}
