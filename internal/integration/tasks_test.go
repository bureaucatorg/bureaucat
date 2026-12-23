//go:build integration

package integration

import (
	"bytes"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestTaskAndCommentLifecycle(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, guest, outsider := newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, guest, "guest")

	tk := alice.createTask(t, p, map[string]any{"title": "Request staging DB access"})
	if want := fmt.Sprintf("%s-%d", p.Key, tk.TaskNumber); tk.TaskID != want {
		t.Errorf("task_id = %q, want %q", tk.TaskID, want)
	}
	if tk.CreatedBy != alice.User.ID {
		t.Errorf("created_by = %s, want alice", tk.CreatedBy)
	}

	if got := guest.getTask(t, p, tk.TaskNumber); got.Title != tk.Title {
		t.Errorf("guest read title %q, want %q", got.Title, tk.Title)
	}
	guest.expect(t, http.MethodPost, p.path("/tasks"), map[string]any{"title": "guest task"}, http.StatusForbidden)
	outsider.expect(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusForbidden)

	commentID := alice.comment(t, p, tk.TaskNumber, "<p>Needed for the migration dry run.</p>")
	var comments []struct {
		ID uuid.UUID `json:"id"`
	}
	guest.must(t, http.MethodGet, p.path("/tasks/%d/comments", tk.TaskNumber), nil, http.StatusOK, &comments)
	if len(comments) != 1 || comments[0].ID != commentID {
		t.Errorf("comments = %+v, want only %s", comments, commentID)
	}
	guest.expect(t, http.MethodPost, p.path("/tasks/%d/comments", tk.TaskNumber), map[string]string{"content": "hi"}, http.StatusForbidden)
}

func TestAttachmentRoundTripsThroughS3(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	tk := alice.createTask(t, p, map[string]any{})

	data := []byte("integration payload " + randomHex(8))
	uploadID := alice.upload(t, "note.txt", data)
	alice.must(t, http.MethodPost, p.path("/tasks/%d/attachments", tk.TaskNumber), map[string]string{"upload_id": uploadID.String()}, http.StatusCreated, nil)

	var attachments []struct {
		UploadID uuid.UUID `json:"upload_id"`
	}
	alice.must(t, http.MethodGet, p.path("/tasks/%d/attachments", tk.TaskNumber), nil, http.StatusOK, &attachments)
	if len(attachments) != 1 || attachments[0].UploadID != uploadID {
		t.Fatalf("attachments = %+v, want upload %s", attachments, uploadID)
	}

	status, body := alice.send(http.MethodGet, "/uploads/"+uploadID.String(), "", nil)
	if status != http.StatusOK || !bytes.Equal(body, data) {
		t.Fatalf("download: status %d, body %q, want %q", status, body, data)
	}
}

func TestLabelsStayWithinTheirProject(t *testing.T) {
	t.Parallel()
	p, other := newProject(t), newProject(t)
	alice, guest := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, guest, "guest")
	other.addMember(t, alice, "member")

	type label struct {
		ID uuid.UUID `json:"id"`
	}
	var own, foreign label
	alice.must(t, http.MethodPost, p.path("/labels"), map[string]string{"name": "bug"}, http.StatusCreated, &own)
	alice.must(t, http.MethodPost, other.path("/labels"), map[string]string{"name": "secret"}, http.StatusCreated, &foreign)
	guest.expect(t, http.MethodPost, p.path("/labels"), map[string]string{"name": "guest"}, http.StatusForbidden)

	tk := alice.createTask(t, p, map[string]any{"labels": []uuid.UUID{foreign.ID}})
	path := p.path("/tasks/%d/labels", tk.TaskNumber)
	alice.expect(t, http.MethodPost, path, map[string]any{"label_id": foreign.ID}, http.StatusNotFound)
	alice.expect(t, http.MethodPost, path, map[string]any{"label_id": own.ID}, http.StatusCreated)

	var got struct {
		Labels []label `json:"labels"`
	}
	alice.must(t, http.MethodGet, p.path("/tasks/%d", tk.TaskNumber), nil, http.StatusOK, &got)
	if len(got.Labels) != 1 || got.Labels[0].ID != own.ID {
		t.Errorf("labels = %+v, want only %s", got.Labels, own.ID)
	}
}

func TestTaskPickersSearchByTaskID(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")

	current := alice.createTask(t, p, map[string]any{"title": "Current task"})
	target := alice.createTask(t, p, map[string]any{"title": "Rotate certificates"})
	for range 20 {
		alice.createTask(t, p, map[string]any{"title": "Filler"})
	}

	for _, picker := range []string{"subtasks", "blockers"} {
		for _, search := range []string{target.TaskID, strings.ToLower(target.TaskID), fmt.Sprint(target.TaskNumber), "certificates"} {
			var got []struct {
				ID uuid.UUID `json:"id"`
			}
			path := p.path("/tasks/%d/%s/candidates?limit=1&search=%s", current.TaskNumber, picker, url.QueryEscape(search))
			alice.must(t, http.MethodGet, path, nil, http.StatusOK, &got)
			if len(got) != 1 || got[0].ID != target.ID {
				t.Errorf("%s search %q = %+v, want %s first", picker, search, got, target.TaskID)
			}
		}
		var got []struct{}
		alice.must(t, http.MethodGet, p.path("/tasks/%d/%s/candidates?search=%s-9999", current.TaskNumber, picker, p.Key), nil, http.StatusOK, &got)
		if len(got) != 0 {
			t.Errorf("%s search for an unknown task ID returned %d tasks", picker, len(got))
		}
	}
}
