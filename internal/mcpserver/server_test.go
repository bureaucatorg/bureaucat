package mcpserver

import (
	"net/http"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"bureaucat/internal/assistant"
	"bureaucat/internal/auth"
)

func grantAll(level auth.PATLevel) *auth.PATGrant {
	perms := auth.PATPermissions{}
	for _, cat := range auth.PATCategories {
		perms[cat] = level
	}
	return &auth.PATGrant{Permissions: perms, AllProjects: true}
}

func TestAllowedTools(t *testing.T) {
	names := func(tools []assistant.Tool) map[string]assistant.Tool {
		m := map[string]assistant.Tool{}
		for _, tool := range tools {
			m[tool.Name] = tool
		}
		return m
	}
	rw := names(allowedTools(grantAll(auth.PATWrite)))
	ro := names(allowedTools(grantAll(auth.PATRead)))
	pagesOnly := names(allowedTools(&auth.PATGrant{Permissions: auth.PATPermissions{auth.PATPages: auth.PATWrite}, AllProjects: true}))

	if len(allowedTools(nil)) != 0 {
		t.Error("a request without a grant must see no tools")
	}
	if _, ok := pagesOnly["create_page"]; !ok {
		t.Error("pages:write is missing create_page")
	}
	for _, denied := range []string{"list_tasks", "create_task", "list_projects"} {
		if _, ok := pagesOnly[denied]; ok {
			t.Errorf("pages-only grant exposes %s", denied)
		}
	}

	for _, upload := range []string{"attach_file_to_task", "attach_file_to_comment"} {
		if _, ok := rw[upload]; ok {
			t.Errorf("%s needs a chat upload and must not be exposed", upload)
		}
	}
	for _, want := range []string{"list_tasks", "create_task", "delete_task"} {
		if _, ok := rw[want]; !ok {
			t.Errorf("read_write is missing %s", want)
		}
	}
	if _, ok := ro["list_tasks"]; !ok {
		t.Error("read_only is missing list_tasks")
	}
	for name, tool := range ro {
		if tool.Method != http.MethodGet {
			t.Errorf("read_only exposes write tool %s", name)
		}
	}
	if len(rw)+2 != len(assistant.Catalog()) {
		t.Errorf("read_write should expose every catalog tool except the 2 upload tools, got %d of %d", len(rw), len(assistant.Catalog()))
	}
}

func TestFileContent(t *testing.T) {
	if got := fileContent("hi", nil); len(got) != 1 {
		t.Errorf("text only = %d parts, want 1", len(got))
	}
	img := fileContent("hi", &assistant.FileData{MimeType: "image/png", Data: []byte("x")})
	if c, ok := img[len(img)-1].(*mcp.ImageContent); !ok || c.MIMEType != "image/png" || string(c.Data) != "x" {
		t.Errorf("image content = %+v", img)
	}
	pdf := fileContent("hi", &assistant.FileData{MimeType: "application/pdf", Data: []byte("x")})
	if c, ok := pdf[len(pdf)-1].(*mcp.EmbeddedResource); !ok || c.Resource.MIMEType != "application/pdf" || string(c.Resource.Blob) != "x" {
		t.Errorf("pdf content = %+v", pdf)
	}
}

func TestToMCPToolAnnotations(t *testing.T) {
	for _, tool := range allowedTools(grantAll(auth.PATWrite)) {
		a := toMCPTool(tool).Annotations
		if a.ReadOnlyHint != (tool.Method == http.MethodGet) {
			t.Errorf("%s: readOnlyHint = %v", tool.Name, a.ReadOnlyHint)
		}
		if *a.DestructiveHint != tool.Confirm {
			t.Errorf("%s: destructiveHint = %v, want %v", tool.Name, *a.DestructiveHint, tool.Confirm)
		}
	}
}
