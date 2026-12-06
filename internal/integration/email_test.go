//go:build integration

package integration

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

// The digest runs every 500ms with a 2s window (see TestMain), so mail lands within a few seconds.
const mailTimeout = 15 * time.Second

func TestEmailDigestOnlyForOptedInUsers(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, bob, carol := newUser(t), newUser(t), newUser(t)
	for _, c := range []*client{alice, bob, carol} {
		p.addMember(t, c, "member")
	}
	bob.setEmailNotifications(t, true)

	tk := alice.createTask(t, p, map[string]any{
		"title":     "Rotate the staging deploy key",
		"assignees": []string{bob.User.ID.String(), carol.User.ID.String()},
	})
	alice.comment(t, p, tk.TaskNumber, "<p>Done on my side, over to you.</p>")

	msg := waitForMail(t, bob.User.Email, mailTimeout)
	if want := "[" + tk.TaskID + "] " + tk.Title; msg.Subject != want {
		t.Errorf("subject = %q, want %q", msg.Subject, want)
	}
	if !strings.Contains(msg.HTML, tk.Title) {
		t.Errorf("email body does not include the task title %q", tk.Title)
	}

	// Carol's notification closed in the same digest pass as bob's, so a miss here is final.
	if got := inbox(t, carol.User.Email); len(got) != 0 {
		t.Errorf("opted-out user received %d emails", len(got))
	}
	if got := inbox(t, alice.User.Email); len(got) != 0 {
		t.Errorf("actor received %d emails about their own activity", len(got))
	}
}

func TestEmailFlagsMentions(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, carol := newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, carol, "member")
	carol.setEmailNotifications(t, true)

	tk := alice.createTask(t, p, map[string]any{})
	alice.comment(t, p, tk.TaskNumber, "Approval needed from "+mention(carol))

	msg := waitForMail(t, carol.User.Email, mailTimeout)
	if !strings.Contains(msg.HTML, "You were mentioned") {
		t.Errorf("mention email lacks the mentioned heading; subject %q", msg.Subject)
	}
}

func TestReadNotificationIsNotEmailed(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, bob, dave := newUser(t), newUser(t), newUser(t)
	for _, c := range []*client{alice, bob, dave} {
		p.addMember(t, c, "member")
	}
	bob.setEmailNotifications(t, true)
	dave.setEmailNotifications(t, true)

	tk := alice.createTask(t, p, map[string]any{})
	bob.follow(t, p, tk.TaskNumber)
	dave.follow(t, p, tk.TaskNumber)
	alice.comment(t, p, tk.TaskNumber, "<p>FYI</p>")

	eventually(t, notifyTimeout, "bob's notification", func() bool {
		return len(bob.notificationsFor(t, tk.ID)) > 0
	})
	bob.must(t, http.MethodPost, "/me/notifications/read_all", nil, http.StatusNoContent, nil)

	// Dave's window closes with bob's; two more digest ticks rule out bob's mail trailing behind.
	waitForMail(t, dave.User.Email, mailTimeout)
	time.Sleep(time.Second)
	if got := inbox(t, bob.User.Email); len(got) != 0 {
		t.Errorf("notification read before its window closed was still emailed (%d emails)", len(got))
	}
}
