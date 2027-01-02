package webhooks

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"bureaucat/internal/activity"
)

func TestCheckAddr(t *testing.T) {
	closed := Settings{}
	open := Settings{AllowedInternalCIDRs: []string{"10.20.0.0/16", "fd00:1::/32"}}
	cases := []struct {
		addr                  string
		closedOK, openOK bool
	}{
		{"8.8.8.8", true, true},
		{"2606:4700::1111", true, true},
		{"10.20.3.4", false, true},
		{"::ffff:10.20.3.4", false, true},
		{"fd00:1::5", false, true},
		{"10.21.0.1", false, false},
		{"127.0.0.1", false, false},
		{"::1", false, false},
		{"0.0.0.0", false, false},
		{"169.254.169.254", false, false},
		{"fe80::1%eth0", false, false},
		{"100.64.0.1", false, false},
		{"192.168.1.1", false, false},
		{"64:ff9b::a00:1", false, false},
		{"2002:a00:1::", false, false},
	}
	for _, c := range cases {
		addr := netip.MustParseAddr(c.addr)
		if got := closed.checkAddr(addr) == nil; got != c.closedOK {
			t.Errorf("default policy, %s: allowed=%v, want %v", c.addr, got, c.closedOK)
		}
		if got := open.checkAddr(addr) == nil; got != c.openOK {
			t.Errorf("with CIDRs, %s: allowed=%v, want %v", c.addr, got, c.openOK)
		}
	}
}

func TestNormalizeSettings(t *testing.T) {
	got, err := Settings{AllowHTTP: true, AllowedInternalCIDRs: []string{" 10.20.3.4/16 ", "10.20.0.0/16", "192.168.1.5", ""}}.Normalize()
	if err != nil {
		t.Fatal(err)
	}
	want := Settings{AllowHTTP: true, AllowedInternalCIDRs: []string{"10.20.0.0/16", "192.168.1.5/32"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	if _, err := (Settings{AllowedInternalCIDRs: []string{"internal"}}).Normalize(); err == nil {
		t.Fatal("an invalid CIDR was accepted")
	}
}

func TestCheckURL(t *testing.T) {
	ctx := context.Background()
	loopback := Settings{AllowHTTP: true, AllowedInternalCIDRs: []string{"127.0.0.0/8"}}
	if err := loopback.CheckURL(ctx, "http://127.0.0.1:9000/hook"); err != nil {
		t.Errorf("allowed address refused: %v", err)
	}
	for _, raw := range []string{"", "example.com", "ftp://127.0.0.1", "https://", "http://user:pass@127.0.0.1", "http://10.0.0.1"} {
		if loopback.CheckURL(ctx, raw) == nil {
			t.Errorf("%q was accepted", raw)
		}
	}
	if err := (Settings{}).CheckURL(ctx, "http://127.0.0.1"); !errors.Is(err, errHTTPNotAllowed) {
		t.Errorf("got %v, want http refused by default", err)
	}
	if err := (Settings{}).CheckURL(ctx, "https://127.0.0.1"); !errors.Is(err, errInternalAddress) {
		t.Errorf("got %v, want internal address refused by default", err)
	}
}

func TestPostEnforcesPolicyWhenConnecting(t *testing.T) {
	hits := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits++
		w.Header().Set("Location", "http://127.0.0.1/elsewhere")
		w.WriteHeader(http.StatusFound)
	}))
	defer srv.Close()
	secret, err := NewSecret()
	if err != nil {
		t.Fatal(err)
	}
	to := target{url: srv.URL, secrets: []string{secret}}

	blocked := Settings{AllowHTTP: true}
	if res := post(context.Background(), blocked.client(), blocked, to, "id", "{}"); res.Error != errInternalAddress.Error() || hits != 0 {
		t.Fatalf("got %+v after %d requests, want the address blocked", res, hits)
	}
	allowed := Settings{AllowHTTP: true, AllowedInternalCIDRs: []string{"127.0.0.0/8", "::1"}}
	if res := post(context.Background(), allowed.client(), allowed, to, "id", "{}"); res.StatusCode != http.StatusFound || res.Error == "" || hits != 1 {
		t.Fatalf("got %+v after %d requests, want the redirect reported and not followed", res, hits)
	}
}

// The vector published in the Standard Webhooks reference libraries.
func TestSignMatchesStandardWebhooks(t *testing.T) {
	got, err := sign([]string{"whsec_MfKQ9r8GKYqrTwjUPD8ILPZIo2LaLaSw"}, "msg_p5jXN8AQM9LWM0D4loKWxJek", 1614265330, `{"test": 2432232314}`)
	if err != nil {
		t.Fatal(err)
	}
	if want := "v1,g0hM9SsE+OTPJTGt/tmIKtSyZlE3uFJELVlNIOLJ1OE="; got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestSignWithTwoSecrets(t *testing.T) {
	a, _ := NewSecret()
	b, _ := NewSecret()
	got, err := sign([]string{a, b}, "id", 1, "{}")
	if err != nil {
		t.Fatal(err)
	}
	if sigs := strings.Split(got, " "); len(sigs) != 2 || sigs[0] == sigs[1] {
		t.Fatalf("got %q, want one signature per secret", got)
	}
}

func TestRetryDelay(t *testing.T) {
	for i, base := range retryDelays {
		d, ok := retryDelay(i + 1)
		if !ok || d < base || d > base+base/10 {
			t.Errorf("attempt %d: got %s, want %s plus up to 10%%", i+1, d, base)
		}
	}
	if _, ok := retryDelay(len(retryDelays) + 1); ok {
		t.Error("retried after the last attempt")
	}
}

func row(typ activity.ActivityType, via, field string, before, after any) outboxRow {
	r := outboxRow{ActivityID: uuid.New(), ActivityType: string(typ), Via: via, FieldName: pgtype.Text{String: field, Valid: field != ""}}
	if before != nil {
		r.OldValue, _ = json.Marshal(before)
	}
	if after != nil {
		r.NewValue, _ = json.Marshal(after)
	}
	return r
}

func userValue() map[string]any {
	return map[string]any{"user_id": uuid.NewString(), "username": "ada", "first_name": "Ada", "last_name": "L"}
}

func foldTypes(t *testing.T, rows ...outboxRow) ([]string, []*draft) {
	t.Helper()
	drafts, err := fold(rows)
	if err != nil {
		t.Fatal(err)
	}
	types := make([]string, len(drafts))
	for i, d := range drafts {
		types[i] = d.typ
	}
	return types, drafts
}

func TestFoldCreateAbsorbsAssigneesAndLabels(t *testing.T) {
	types, _ := foldTypes(t,
		row(activity.TaskCreated, "web", "", nil, map[string]any{"title": "x"}),
		row(activity.AssigneeAdded, "web", "", nil, userValue()),
		row(activity.LabelAdded, "web", "", nil, map[string]any{"label_id": uuid.NewString(), "name": "bug", "color": nil}),
		row(activity.AssigneeAdded, "workflow", "", nil, userValue()),
	)
	if !reflect.DeepEqual(types, []string{TaskCreated}) {
		t.Fatalf("got %v", types)
	}
}

func TestFoldSplitsUpdateAndStateChange(t *testing.T) {
	types, drafts := foldTypes(t,
		row(activity.TaskUpdated, "web", "title", "old", "new"),
		row(activity.TaskUpdated, "web", "priority", 1, 2),
		row(activity.StateChanged, "web", "", map[string]any{"state_id": "a", "name": "Todo"}, map[string]any{"state_id": "b", "name": "Done"}),
		row(activity.AssigneeAdded, "workflow", "", nil, userValue()),
	)
	if !reflect.DeepEqual(types, []string{TaskUpdated, TaskStateChanged, TaskUpdated}) {
		t.Fatalf("got %v", types)
	}
	if len(drafts[0].changes) != 2 || drafts[0].changes["state"] != nil {
		t.Fatalf("got changes %v, want title and priority only", drafts[0].changes)
	}
	change := drafts[1].changes["state"].(fromTo)
	if change.From.(state).Name != "Todo" || change.To.(state).Name != "Done" {
		t.Fatalf("got %+v", change)
	}
	if drafts[2].row.Via != "workflow" || len(drafts[2].changes["assignees"].(addedRemoved).Added) != 1 {
		t.Fatalf("got %+v, want the workflow's assignee on its own", drafts[2])
	}
}

func TestFoldDeleteWins(t *testing.T) {
	types, _ := foldTypes(t,
		row(activity.TaskUpdated, "web", "title", "old", "new"),
		row(activity.TaskDeleted, "web", "", map[string]any{"title": "new"}, nil),
	)
	if !reflect.DeepEqual(types, []string{TaskDeleted}) {
		t.Fatalf("got %v", types)
	}
}

func TestFoldLinks(t *testing.T) {
	other := uuid.New()
	blockerRow := row(activity.BlockerRemoved, "web", "blocked_by", map[string]any{"id": other, "task_id": "OPS-7", "title": "Secret"}, nil)
	pr := map[string]any{"pull_request_id": "pr-1", "provider": "github", "repo": "acme/api", "number": 4, "title": "Login", "url": "https://x/4", "state": "merged"}
	types, drafts := foldTypes(t,
		blockerRow,
		row(activity.LinkAdded, "web", "", nil, map[string]any{"link_id": "l-1", "url": "https://x", "title": "Spec"}),
		row(activity.PRUnlinked, "git", "", pr, nil),
		row(activity.PRStateChanged, "git", "", map[string]any{"state": "open"}, pr),
	)
	if !reflect.DeepEqual(types, []string{BlockerRemoved, LinkAdded, PRUnlinked, PRStateChanged}) {
		t.Fatalf("got %v", types)
	}
	if want := (blocker{Relation: "blocked_by", Task: taskRef{ID: other, Key: "OPS-7"}}); *drafts[0].blocker != want {
		t.Errorf("blocker: got %+v, want %+v", *drafts[0].blocker, want)
	}
	if want := (link{ID: "l-1", URL: "https://x", Title: "Spec"}); *drafts[1].link != want {
		t.Errorf("link: got %+v, want %+v", *drafts[1].link, want)
	}
	want := pullRequest{ID: "pr-1", Provider: "github", Repo: "acme/api", Number: 4, Title: "Login", URL: "https://x/4", State: "merged"}
	if *drafts[2].pullRequest != want || *drafts[3].pullRequest != want {
		t.Errorf("pull request: got %+v and %+v, want %+v", *drafts[2].pullRequest, *drafts[3].pullRequest, want)
	}
	if got := drafts[3].changes["state"]; got != (fromTo{"open", "merged"}) {
		t.Errorf("state change: got %+v", got)
	}
}

func TestActiveSecrets(t *testing.T) {
	prev := pgtype.Text{String: "old", Valid: true}
	at := func(d time.Duration) pgtype.Timestamptz { return pgtype.Timestamptz{Time: time.Now().Add(d), Valid: true} }
	if got := activeSecrets("new", prev, at(time.Hour)); !reflect.DeepEqual(got, []string{"new", "old"}) {
		t.Errorf("during rotation: got %v", got)
	}
	if got := activeSecrets("new", prev, at(-time.Hour)); !reflect.DeepEqual(got, []string{"new"}) {
		t.Errorf("after rotation: got %v", got)
	}
}
