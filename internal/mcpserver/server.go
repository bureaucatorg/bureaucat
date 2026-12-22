// Package mcpserver exposes the assistant's tool catalog over the Model Context Protocol.
package mcpserver

import (
	"context"
	"net/http"
	"strings"

	"github.com/google/uuid"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bureaucat/internal/assistant"
	"bureaucat/internal/auth"
	"bureaucat/internal/buildinfo"
	"bureaucat/internal/store"
)

type userKey struct{}

// Handler serves stateless Streamable HTTP. It must run behind auth.Middleware and only
// accepts PATs; a PAT sees only the tools its permissions cover.
func Handler(s store.Querier, svc *assistant.Service) http.Handler {
	mcpHandler := mcp.NewStreamableHTTPHandler(func(r *http.Request) *mcp.Server {
		user, _ := r.Context().Value(userKey{}).(store.GetUserByIDRow)
		grant, _ := auth.PATGrantFromContext(r.Context())
		return newServer(svc, user, grant)
	}, &mcp.StreamableHTTPOptions{Stateless: true})

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := auth.PATGrantFromContext(r.Context()); !ok || r.Header.Get(auth.HeaderAuthMethod) != auth.AuthMethodPAT {
			http.Error(w, "a personal access token is required", http.StatusUnauthorized)
			return
		}
		userID, err := uuid.Parse(r.Header.Get(auth.HeaderUserID))
		if err != nil {
			http.Error(w, "invalid user", http.StatusUnauthorized)
			return
		}
		user, err := s.GetUserByID(r.Context(), userID)
		if err != nil {
			http.Error(w, "invalid user", http.StatusUnauthorized)
			return
		}
		mcpHandler.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userKey{}, user)))
	})
}

func newServer(svc *assistant.Service, user store.GetUserByIDRow, grant *auth.PATGrant) *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "bureaucat", Title: "Bureaucat", Version: buildinfo.Version}, nil)
	for _, t := range allowedTools(grant) {
		name := t.Name
		server.AddTool(toMCPTool(t), func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			out, isErr := svc.RunTool(auth.WithPATGrant(ctx, grant), user, name, req.Params.Arguments, auth.ViaMCP)
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: out}}, IsError: isErr}, nil
		})
	}
	if assistant.AttachmentToolAllowed(grant) {
		server.AddTool(toMCPTool(assistant.AttachmentTool()), func(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			text, file, isErr := svc.ReadAttachment(auth.WithPATGrant(ctx, grant), user, req.Params.Arguments, auth.ViaMCP)
			return &mcp.CallToolResult{Content: fileContent(text, file), IsError: isErr}, nil
		})
	}
	return server
}

func fileContent(text string, file *assistant.FileData) []mcp.Content {
	content := []mcp.Content{&mcp.TextContent{Text: text}}
	if file == nil {
		return content
	}
	if strings.HasPrefix(file.MimeType, "image/") {
		return append(content, &mcp.ImageContent{Data: file.Data, MIMEType: file.MimeType})
	}
	return append(content, &mcp.EmbeddedResource{Resource: &mcp.ResourceContents{
		URI:      "bureaucat://uploads/" + file.UploadID.String(),
		MIMEType: file.MimeType,
		Blob:     file.Data,
	}})
}

// allowedTools drops tools that need a chat upload or a permission the grant lacks.
// Calls also carry the grant in their context, so the in-process router enforces it again.
func allowedTools(grant *auth.PATGrant) []assistant.Tool {
	var out []assistant.Tool
	for _, t := range assistant.Catalog() {
		if t.UsesUpload() || grant == nil || !grant.AllowsRoute(t.Method, "/api/v1"+t.Path) {
			continue
		}
		out = append(out, t)
	}
	return out
}

func toMCPTool(t assistant.Tool) *mcp.Tool {
	readOnly := t.Method == http.MethodGet
	destructive := t.Confirm
	openWorld := false
	return &mcp.Tool{
		Name:        t.Name,
		Title:       t.Title,
		Description: t.Description,
		InputSchema: t.InputSchema(),
		Annotations: &mcp.ToolAnnotations{
			Title:           t.Title,
			ReadOnlyHint:    readOnly,
			DestructiveHint: &destructive,
			IdempotentHint:  readOnly,
			OpenWorldHint:   &openWorld,
		},
	}
}
