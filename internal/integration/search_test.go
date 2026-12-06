//go:build integration

package integration

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type snippetPart struct {
	Text  string `json:"text"`
	Match bool   `json:"match"`
}

type searchMatch struct {
	Source    string        `json:"source"`
	Fuzzy     bool          `json:"fuzzy"`
	Title     []snippetPart `json:"title"`
	Snippet   []snippetPart `json:"snippet"`
	CommentID *uuid.UUID    `json:"comment_id"`
	Filename  *string       `json:"filename"`
}

type taskHit struct {
	TaskNumber int          `json:"task_number"`
	StateType  string       `json:"state_type"`
	Match      *searchMatch `json:"match"`
	Parent     *struct {
		TaskNumber int `json:"task_number"`
	} `json:"parent"`
}

type searchResult struct {
	Tasks []taskHit `json:"tasks"`
	Pages []struct {
		PageNumber int           `json:"page_number"`
		Snippet    []snippetPart `json:"snippet"`
	} `json:"pages"`
	Total int `json:"total"`
}

func (c *client) search(t *testing.T, q, kind string) searchResult {
	t.Helper()
	var res searchResult
	c.must(t, http.MethodGet, "/search/advanced?type="+kind+"&q="+url.QueryEscape(q), nil, http.StatusOK, &res)
	return res
}

func numbers(hits []taskHit) []int {
	out := make([]int, len(hits))
	for i, h := range hits {
		out[i] = h.TaskNumber
	}
	return out
}

func snippetText(parts []snippetPart) (all, matched string) {
	var a, m strings.Builder
	for _, p := range parts {
		a.WriteString(p.Text)
		if p.Match {
			m.WriteString(p.Text + " ")
		}
	}
	return a.String(), m.String()
}

func TestAdvancedSearchMatching(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, outsider := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	scope := "project:" + p.Key + " "

	stemmed := alice.createTask(t, p, map[string]any{"title": "Release prep", "description": "<p>We are <strong>deploying</strong> the new build tonight.</p>"})
	typo := alice.createTask(t, p, map[string]any{"title": "Kubernetes upgrade"})
	markup := alice.createTask(t, p, map[string]any{"title": "Styled", "description": `<p class="zqmarkupclass">plain words</p>`})
	phrase := alice.createTask(t, p, map[string]any{"title": "Blue green switch", "description": "<p>blue green rollout</p>"})
	canary := alice.createTask(t, p, map[string]any{"title": "Blue green canary", "description": "<p>blue green with canary</p>"})
	commented := alice.createTask(t, p, map[string]any{"title": "Quiet task"})
	commentID := alice.comment(t, p, commented.TaskNumber, "<p>The <em>flamingo</em> dashboard shows <script>alert(1)</script> errors.</p>")
	sub := alice.createTask(t, p, map[string]any{"title": "Child walrus step", "parent_task_number": stemmed.TaskNumber})

	if got := numbers(alice.search(t, scope+"deploy", "tasks").Tasks); len(got) != 1 || got[0] != stemmed.TaskNumber {
		t.Errorf("stemming: deploy = %v, want [%d]", got, stemmed.TaskNumber)
	}
	res := alice.search(t, scope+"deploy", "tasks")
	if m := res.Tasks[0].Match; m == nil || m.Source != "description" {
		t.Errorf("deploy match = %+v, want description", m)
	} else if _, matched := snippetText(m.Snippet); !strings.Contains(matched, "deploying") {
		t.Errorf("description snippet %+v does not mark deploying", m.Snippet)
	}

	res = alice.search(t, scope+"kubrenetes", "tasks")
	if got := numbers(res.Tasks); len(got) != 1 || got[0] != typo.TaskNumber {
		t.Errorf("typo: kubrenetes = %v, want [%d]", got, typo.TaskNumber)
	} else if m := res.Tasks[0].Match; m == nil || m.Source != "title" || !m.Fuzzy {
		t.Errorf("typo match = %+v, want fuzzy title", m)
	} else if _, matched := snippetText(m.Title); !strings.Contains(matched, "Kubernetes") {
		t.Errorf("typo title highlight %+v does not mark Kubernetes", m.Title)
	}
	if got := numbers(alice.search(t, scope+"kuber", "tasks").Tasks); len(got) != 1 || got[0] != typo.TaskNumber {
		t.Errorf("partial: kuber = %v, want [%d]", got, typo.TaskNumber)
	}
	if got := alice.search(t, scope+"zqmarkupclass", "tasks").Tasks; len(got) != 0 {
		t.Errorf("HTML attributes must not match, got %v", numbers(got))
	}
	if got := numbers(alice.search(t, scope+"plain words", "tasks").Tasks); len(got) != 1 || got[0] != markup.TaskNumber {
		t.Errorf("text inside markup: plain words = %v, want [%d]", got, markup.TaskNumber)
	}
	if got := numbers(alice.search(t, scope+`"blue green" -canary`, "tasks").Tasks); len(got) != 1 || got[0] != phrase.TaskNumber {
		t.Errorf(`"blue green" -canary = %v, want [%d] (not %d)`, got, phrase.TaskNumber, canary.TaskNumber)
	}

	res = alice.search(t, scope+"flamingo", "tasks")
	if len(res.Tasks) != 1 || res.Tasks[0].TaskNumber != commented.TaskNumber {
		t.Fatalf("comment hit = %v, want [%d]", numbers(res.Tasks), commented.TaskNumber)
	}
	m := res.Tasks[0].Match
	if m == nil || m.Source != "comment" || m.CommentID == nil || *m.CommentID != commentID {
		t.Fatalf("comment match = %+v, want comment %s", m, commentID)
	}
	all, matched := snippetText(m.Snippet)
	if !strings.Contains(matched, "flamingo") || strings.Contains(all, "<em>") {
		t.Errorf("comment snippet %q should mark flamingo and carry no tags", all)
	}

	if got := outsider.search(t, "flamingo "+scope, "tasks").Tasks; len(got) != 0 {
		t.Errorf("outsider sees %v", numbers(got))
	}

	res = alice.search(t, scope+"walrus is:subtask", "tasks")
	if len(res.Tasks) != 1 || res.Tasks[0].TaskNumber != sub.TaskNumber || res.Tasks[0].Parent == nil || res.Tasks[0].Parent.TaskNumber != stemmed.TaskNumber {
		t.Errorf("subtask hit = %+v, want %d under %d", res.Tasks, sub.TaskNumber, stemmed.TaskNumber)
	}

	alice.must(t, http.MethodDelete, p.path("/tasks/%d/comments/%s", commented.TaskNumber, commentID), nil, http.StatusOK, nil)
	if got := alice.search(t, scope+"flamingo", "tasks").Tasks; len(got) != 0 {
		t.Errorf("deleted comment still matches: %v", numbers(got))
	}

	key := alice.search(t, p.Key+"-"+strconv.Itoa(typo.TaskNumber), "tasks")
	if len(key.Tasks) == 0 || key.Tasks[0].TaskNumber != typo.TaskNumber || key.Tasks[0].Match == nil || key.Tasks[0].Match.Source != "key" {
		t.Errorf("key search = %+v, want %d first", key.Tasks, typo.TaskNumber)
	}
}

func TestAdvancedSearchOperatorsAndRanking(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, bob := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, bob, "member")
	scope := "project:" + p.Key + " "

	var states []struct {
		ID        uuid.UUID `json:"id"`
		StateType string    `json:"state_type"`
	}
	alice.must(t, http.MethodGet, p.path("/states"), nil, http.StatusOK, &states)
	var done uuid.UUID
	for _, s := range states {
		if s.StateType == "completed" {
			done = s.ID
		}
	}
	if done == uuid.Nil {
		t.Fatal("project has no completed state")
	}

	open := alice.createTask(t, p, map[string]any{"title": "Pelican migration", "priority": 4, "assignees": []string{bob.User.ID.String()}})
	closed := alice.createTask(t, p, map[string]any{"title": "Pelican migration"})
	alice.must(t, http.MethodPatch, p.path("/tasks/%d", closed.TaskNumber), map[string]any{"state_id": done}, http.StatusOK, nil)

	if got := numbers(alice.search(t, scope+"pelican", "tasks").Tasks); len(got) != 2 || got[0] != open.TaskNumber {
		t.Errorf("ranking = %v, want open %d before closed %d", got, open.TaskNumber, closed.TaskNumber)
	}
	if got := numbers(alice.search(t, scope+"pelican state:open", "tasks").Tasks); len(got) != 1 || got[0] != open.TaskNumber {
		t.Errorf("state:open = %v", got)
	}
	if got := numbers(alice.search(t, scope+"pelican -is:open", "tasks").Tasks); len(got) != 1 || got[0] != closed.TaskNumber {
		t.Errorf("-is:open = %v", got)
	}
	if got := numbers(bob.search(t, scope+"assignee:me", "tasks").Tasks); len(got) != 1 || got[0] != open.TaskNumber {
		t.Errorf("assignee:me = %v", got)
	}
	if got := numbers(alice.search(t, scope+"priority:urgent creator:@"+alice.User.Username, "tasks").Tasks); len(got) != 1 || got[0] != open.TaskNumber {
		t.Errorf("priority:urgent creator = %v", got)
	}
	bob.comment(t, p, closed.TaskNumber, "<p>closing note</p>")
	if got := numbers(alice.search(t, scope+"commenter:"+bob.User.Username, "tasks").Tasks); len(got) != 1 || got[0] != closed.TaskNumber {
		t.Errorf("commenter = %v", got)
	}
	alice.expect(t, http.MethodGet, "/search/advanced?q="+url.QueryEscape("priority:extreme"), nil, http.StatusBadRequest)
	alice.expect(t, http.MethodGet, "/search/advanced?type=cycles&q=x", nil, http.StatusBadRequest)
}

func TestAdvancedSearchPagesAndAttachments(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, outsider := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	scope := "project:" + p.Key + " "

	var page struct {
		PageNumber int `json:"page_number"`
	}
	alice.must(t, http.MethodPost, p.path("/pages"), map[string]string{"title": "Oncall handbook", "content": "<h2>Escalation</h2><p>Page the <b>albatross</b> rotation first.</p>"}, http.StatusCreated, &page)
	res := alice.search(t, scope+"albatross", "pages")
	if len(res.Pages) != 1 || res.Pages[0].PageNumber != page.PageNumber {
		t.Fatalf("pages = %+v, want page %d", res.Pages, page.PageNumber)
	}
	if _, matched := snippetText(res.Pages[0].Snippet); !strings.Contains(matched, "albatross") {
		t.Errorf("page snippet %+v does not mark albatross", res.Pages[0].Snippet)
	}
	if got := alice.search(t, scope+"albatross state:open", "pages").Pages; len(got) != 0 {
		t.Errorf("task-only operator should match no pages, got %+v", got)
	}
	if got := outsider.search(t, "albatross", "pages").Pages; len(got) != 0 {
		t.Errorf("outsider sees pages %+v", got)
	}

	tk := alice.createTask(t, p, map[string]any{"title": "Has a file"})
	name := "runbook-" + randomHex(4) + ".txt"
	uploadID := alice.upload(t, name, []byte("x"))
	alice.must(t, http.MethodPost, p.path("/tasks/%d/attachments", tk.TaskNumber), map[string]string{"upload_id": uploadID.String()}, http.StatusCreated, nil)
	res = alice.search(t, scope+strings.TrimSuffix(name, ".txt"), "tasks")
	if len(res.Tasks) != 1 || res.Tasks[0].Match == nil || res.Tasks[0].Match.Source != "attachment" {
		t.Fatalf("attachment hit = %+v", res.Tasks)
	}
	if got := numbers(alice.search(t, scope+"has:attachment", "tasks").Tasks); len(got) != 1 || got[0] != tk.TaskNumber {
		t.Errorf("has:attachment = %v", got)
	}
}

func TestBoardSearchUsesFullText(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	tk := alice.createTask(t, p, map[string]any{"title": "Quiet task"})
	alice.comment(t, p, tk.TaskNumber, "<p>the heron alert fired twice</p>")
	alice.createTask(t, p, map[string]any{"title": "Unrelated"})

	tree, _ := json.Marshal(map[string]any{"children": []any{map[string]any{"predicate": map[string]any{"field": "search", "op": "contains", "value": "herons"}}}})
	var res struct {
		Tasks []struct {
			TaskNumber  int          `json:"task_number"`
			SearchMatch *searchMatch `json:"search_match"`
		} `json:"tasks"`
		Total int `json:"total"`
	}
	alice.must(t, http.MethodGet, p.path("/tasks?f=%s", base64.RawURLEncoding.EncodeToString(tree)), nil, http.StatusOK, &res)
	if res.Total != 1 || len(res.Tasks) != 1 || res.Tasks[0].TaskNumber != tk.TaskNumber {
		t.Fatalf("board search = %+v, want only %d", res, tk.TaskNumber)
	}
	m := res.Tasks[0].SearchMatch
	if m == nil || m.Source != "comment" {
		t.Fatalf("search_match = %+v, want comment", m)
	}
	if _, matched := snippetText(m.Snippet); !strings.Contains(matched, "heron") {
		t.Errorf("board snippet %+v does not mark heron", m.Snippet)
	}

	mentioned := alice.createTask(t, p, map[string]any{"title": "Access request"})
	alice.comment(t, p, mentioned.TaskNumber, mention(alice)+" can you give **bucket** accesses for the yak nodes")
	hit := alice.search(t, "project:"+p.Key+" yak", "tasks")
	if len(hit.Tasks) != 1 || hit.Tasks[0].Match == nil {
		t.Fatalf("mention comment hit = %+v", hit.Tasks)
	}
	all, _ := snippetText(hit.Tasks[0].Match.Snippet)
	if !strings.Contains(all, "@"+alice.User.FirstName) || strings.Contains(all, "/profile/") || strings.Contains(all, "**") || strings.Contains(all, "](") {
		t.Errorf("markdown leaked into snippet: %q", all)
	}
}

// Not parallel: the threshold is global and would change other tests' results.
func TestSearchTypoThresholdSetting(t *testing.T) {
	p := newProject(t)
	alice := newUser(t)
	p.addMember(t, alice, "member")
	alice.createTask(t, p, map[string]any{"title": "Kubernetes upgrade"})
	q := "project:" + p.Key + " kubrenetes"

	var s struct {
		TypoThreshold float64 `json:"typo_threshold"`
	}
	env.admin.must(t, http.MethodGet, "/admin/settings/search", nil, http.StatusOK, &s)
	if s.TypoThreshold != 0.5 {
		t.Fatalf("default threshold = %v, want 0.5", s.TypoThreshold)
	}
	alice.expect(t, http.MethodPut, "/admin/settings/search", map[string]float64{"typo_threshold": 0.5}, http.StatusForbidden)
	env.admin.expect(t, http.MethodPut, "/admin/settings/search", map[string]float64{"typo_threshold": 0.95}, http.StatusBadRequest)

	env.admin.must(t, http.MethodPut, "/admin/settings/search", map[string]float64{"typo_threshold": 0.9}, http.StatusOK, nil)
	t.Cleanup(func() {
		env.admin.must(t, http.MethodPut, "/admin/settings/search", map[string]float64{"typo_threshold": 0.5}, http.StatusOK, nil)
	})
	if got := alice.search(t, q, "tasks").Tasks; len(got) != 0 {
		t.Errorf("strict threshold still matched typo: %v", numbers(got))
	}
	env.admin.must(t, http.MethodPut, "/admin/settings/search", map[string]float64{"typo_threshold": 0.5}, http.StatusOK, nil)
	if got := alice.search(t, q, "tasks").Tasks; len(got) != 1 {
		t.Errorf("default threshold missed typo: %v", numbers(got))
	}
}
