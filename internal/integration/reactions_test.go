//go:build integration

package integration

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/google/uuid"
)

type reactionSummary struct {
	Emoji   string `json:"emoji"`
	Count   int    `json:"count"`
	Reacted bool   `json:"reacted"`
	Users   []struct {
		ID uuid.UUID `json:"id"`
	} `json:"users"`
}

type taskReactions struct {
	Task     []reactionSummary            `json:"task"`
	Comments map[string][]reactionSummary `json:"comments"`
}

func TestReactions(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, guest := newUser(t), newUser(t)
	p.addMember(t, alice, "admin")
	p.addMember(t, guest, "guest")

	tk := alice.createTask(t, p, map[string]any{})
	other := alice.createTask(t, p, map[string]any{})
	commentID := alice.comment(t, p, tk.TaskNumber, "hello")
	taskPath := p.path("/tasks/%d/reactions", tk.TaskNumber)
	commentPath := p.path("/tasks/%d/comments/%s/reactions", tk.TaskNumber, commentID)

	var got []reactionSummary
	guest.must(t, http.MethodPost, taskPath, map[string]string{"emoji": "👍"}, http.StatusOK, &got)
	alice.must(t, http.MethodPost, taskPath, map[string]string{"emoji": "👍"}, http.StatusOK, &got)
	alice.must(t, http.MethodPost, taskPath, map[string]string{"emoji": "👍"}, http.StatusOK, &got)
	if len(got) != 1 || got[0].Count != 2 || !got[0].Reacted {
		t.Fatalf("task reactions = %+v, want one 👍 x2 reacted by alice", got)
	}

	for _, e := range []string{"🇮🇳", "1️⃣", "👩‍💻", "👋🏽", "❤️"} {
		guest.must(t, http.MethodPost, commentPath, map[string]string{"emoji": e}, http.StatusOK, &got)
	}
	for _, e := range []string{"", "a", "👍 ", "👍x", "1", "<b>", "‮👍"} {
		guest.expect(t, http.MethodPost, commentPath, map[string]string{"emoji": e}, http.StatusBadRequest)
	}

	var all taskReactions
	alice.must(t, http.MethodGet, taskPath, nil, http.StatusOK, &all)
	if cr := all.Comments[commentID.String()]; len(cr) != 5 || cr[0].Emoji != "🇮🇳" || cr[0].Reacted {
		t.Fatalf("comment reactions for alice = %+v, want 5 in order, none by alice", cr)
	}

	guest.must(t, http.MethodDelete, taskPath+"?emoji="+url.QueryEscape("👍"), nil, http.StatusOK, &got)
	if len(got) != 1 || got[0].Count != 1 || got[0].Reacted {
		t.Fatalf("after guest removal = %+v, want 👍 x1 not reacted by guest", got)
	}

	guest.expect(t, http.MethodPost, p.path("/tasks/%d/comments/%s/reactions", other.TaskNumber, commentID), map[string]string{"emoji": "👍"}, http.StatusNotFound)

	for i := range 20 {
		alice.must(t, http.MethodPost, p.path("/tasks/%d/reactions", other.TaskNumber), map[string]string{"emoji": string(rune(0x1F600 + i))}, http.StatusOK, nil)
	}
	alice.expect(t, http.MethodPost, p.path("/tasks/%d/reactions", other.TaskNumber), map[string]string{"emoji": "🚀"}, http.StatusBadRequest)
	guest.must(t, http.MethodPost, p.path("/tasks/%d/reactions", other.TaskNumber), map[string]string{"emoji": "😀"}, http.StatusOK, nil)

	alice.must(t, http.MethodDelete, p.path("/tasks/%d/comments/%s", tk.TaskNumber, commentID), nil, http.StatusOK, nil)
	guest.expect(t, http.MethodPost, commentPath, map[string]string{"emoji": "👍"}, http.StatusNotFound)
	var afterDelete taskReactions
	alice.must(t, http.MethodGet, taskPath, nil, http.StatusOK, &afterDelete)
	if _, ok := afterDelete.Comments[commentID.String()]; ok {
		t.Fatalf("deleted comment still has reactions listed: %+v", afterDelete.Comments)
	}

	outsider := newUser(t)
	if code, _ := outsider.call(http.MethodPost, taskPath, map[string]string{"emoji": "👍"}); code == http.StatusOK {
		t.Fatalf("non-member reacted with status %d", code)
	}
}
