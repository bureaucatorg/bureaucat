//go:build integration

package integration

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"testing"
	"time"
)

type mail struct {
	ID      string `json:"ID"`
	Subject string `json:"Subject"`
	Text    string `json:"Text"`
	HTML    string `json:"HTML"`
}

func mailpitGet(t *testing.T, path string, out any) {
	t.Helper()
	res, err := http.Get(env.mailpit + path)
	if err != nil {
		t.Fatalf("mailpit %s: %v", path, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("mailpit %s: status %d", path, res.StatusCode)
	}
	if err := json.NewDecoder(res.Body).Decode(out); err != nil {
		t.Fatalf("mailpit %s: decode: %v", path, err)
	}
}

// inbox returns the full messages delivered to addr, newest first.
func inbox(t *testing.T, addr string) []mail {
	t.Helper()
	var res struct {
		Messages []mail `json:"messages"`
	}
	mailpitGet(t, "/api/v1/search?query="+url.QueryEscape(fmt.Sprintf("to:%q", addr)), &res)
	out := make([]mail, 0, len(res.Messages))
	for _, m := range res.Messages {
		var full mail
		mailpitGet(t, "/api/v1/message/"+m.ID, &full)
		out = append(out, full)
	}
	return out
}

func waitForMail(t *testing.T, addr string, timeout time.Duration) mail {
	t.Helper()
	var msgs []mail
	eventually(t, timeout, "email to "+addr, func() bool {
		msgs = inbox(t, addr)
		return len(msgs) > 0
	})
	return msgs[0]
}
