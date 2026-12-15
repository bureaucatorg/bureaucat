package gitforge

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"reflect"
	"testing"
)

func sign(body []byte, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return hex.EncodeToString(mac.Sum(nil))
}

func TestVerify(t *testing.T) {
	body := []byte(`{"a":1}`)
	good := sign(body, "s3cret")
	cases := []struct {
		name     string
		provider string
		header   http.Header
		ok       bool
	}{
		{"github ok", GitHub, http.Header{"X-Hub-Signature-256": {"sha256=" + good}}, true},
		{"github wrong", GitHub, http.Header{"X-Hub-Signature-256": {"sha256=" + sign(body, "other")}}, false},
		{"github missing", GitHub, http.Header{}, false},
		{"gitea ok", Gitea, http.Header{"X-Gitea-Signature": {good}}, true},
		{"forgejo ok", Forgejo, http.Header{"X-Forgejo-Signature": {good}}, true},
		{"forgejo hub header", Forgejo, http.Header{"X-Hub-Signature-256": {"sha256=" + good}}, true},
		{"gitea garbage", Gitea, http.Header{"X-Gitea-Signature": {"zz"}}, false},
		{"gitlab ok", GitLab, http.Header{"X-Gitlab-Token": {"s3cret"}}, true},
		{"gitlab wrong", GitLab, http.Header{"X-Gitlab-Token": {"s3cre"}}, false},
	}
	for _, c := range cases {
		err := Verify(c.provider, c.header, body, "s3cret")
		if c.ok && err != nil {
			t.Errorf("%s: unexpected error %v", c.name, err)
		}
		if !c.ok && !errors.Is(err, ErrSignature) {
			t.Errorf("%s: want ErrSignature, got %v", c.name, err)
		}
	}
}

const githubPR = `{
  "action": "closed",
  "pull_request": {
    "number": 42, "title": "DEVOP-129 fix login", "body": "Also OPS-7", "html_url": "https://github.com/acme/api/pull/42",
    "state": "closed", "draft": false, "merged": true, "updated_at": "2026-12-01T10:00:00Z",
    "user": {"login": "octo"}, "head": {"ref": "devop-129-login"}, "base": {"ref": "main"}
  },
  "repository": {"id": 1296269, "full_name": "acme/api"}
}`

func TestParseGitHub(t *testing.T) {
	ev, err := Parse(GitHub, http.Header{"X-Github-Event": {"pull_request"}}, []byte(githubPR))
	if err != nil {
		t.Fatal(err)
	}
	if ev.Kind != KindPullRequest || ev.PR == nil {
		t.Fatalf("kind = %s", ev.Kind)
	}
	pr := ev.PR
	if pr.State != StateMerged || pr.RepoID != "1296269" || pr.Number != 42 || pr.SourceBranch != "devop-129-login" || pr.Author != "octo" {
		t.Errorf("unexpected PR %+v", pr)
	}

	ping, err := Parse(GitHub, http.Header{"X-Github-Event": {"ping"}}, []byte(`{}`))
	if err != nil || ping.Kind != KindPing {
		t.Errorf("ping: %v %s", err, ping.Kind)
	}
	push, err := Parse(GitHub, http.Header{"X-Github-Event": {"push"}}, []byte(`{}`))
	if err != nil || push.Kind != KindIgnored {
		t.Errorf("push: %v %s", err, push.Kind)
	}
}

func TestParseGiteaWIPDraft(t *testing.T) {
	body := `{"pull_request": {"number": 3, "title": "WIP: OPS-1", "html_url": "https://git.example/o/r/pulls/3", "state": "open",
	  "merged": false, "updated_at": "2026-12-01T10:00:00+05:30", "user": {"login": "u"}, "head": {"ref": "x"}, "base": {"ref": "main"}},
	  "repository": {"id": 9, "full_name": "o/r"}}`
	ev, err := Parse(Gitea, http.Header{"X-Gitea-Event": {"pull_request"}}, []byte(body))
	if err != nil || ev.PR == nil {
		t.Fatalf("%v %+v", err, ev)
	}
	if ev.PR.State != StateDraft {
		t.Errorf("state = %s, want draft", ev.PR.State)
	}
}

func TestParseGitLab(t *testing.T) {
	body := `{"object_kind": "merge_request", "user": {"username": "alice"},
	  "project": {"id": 15, "path_with_namespace": "grp/svc"},
	  "object_attributes": {"iid": 8, "title": "Draft: DEVOP-1", "description": "", "url": "https://gitlab.example/grp/svc/-/merge_requests/8",
	    "state": "opened", "action": "update", "draft": true, "source_branch": "feat", "target_branch": "main", "updated_at": "2026-12-01 10:00:00 UTC"}}`
	ev, err := Parse(GitLab, http.Header{"X-Gitlab-Event": {"Merge Request Hook"}}, []byte(body))
	if err != nil || ev.PR == nil {
		t.Fatalf("%v %+v", err, ev)
	}
	pr := ev.PR
	if pr.State != StateDraft || pr.RepoID != "15" || pr.Number != 8 || pr.Author != "" || pr.UpdatedAt.Hour() != 10 {
		t.Errorf("unexpected PR %+v", pr)
	}

	push, err := Parse(GitLab, http.Header{"X-Gitlab-Event": {"System Hook"}}, []byte(`{"object_kind":"push"}`))
	if err != nil || push.Kind != KindIgnored {
		t.Errorf("push: %v %s", err, push.Kind)
	}
}

func TestExtractRefs(t *testing.T) {
	cases := []struct {
		pr   PullRequest
		want []string
	}{
		{PullRequest{SourceBranch: "feature/devop-129-login"}, []string{"DEVOP-129"}},
		{PullRequest{SourceBranch: "DEVOP-12_fix"}, []string{"DEVOP-12"}},
		{PullRequest{Title: "DEVOP-1 and OPS-22, DEVOP-1 again"}, []string{"DEVOP-1", "OPS-22"}},
		{PullRequest{Title: "bump utf-8 handling"}, nil},
		{PullRequest{Body: "Fixes #12, see xDEVOP-3 and DEVOP-3x"}, nil},
		{PullRequest{Title: "DEVOP-007"}, []string{"DEVOP-7"}},
		{PullRequest{SourceBranch: "fix-devop-5", Title: "DEVOP-5"}, []string{"DEVOP-5"}},
	}
	for _, c := range cases {
		got := ExtractRefs(c.pr)
		if !reflect.DeepEqual(got, c.want) {
			t.Errorf("ExtractRefs(%+v) = %v, want %v", c.pr, got, c.want)
		}
	}
}
