//go:build integration

package integration

import (
	"net/http"
	"testing"
	"time"
)

const notifyTimeout = 10 * time.Second

func TestCommentNotifiesParticipantsButNotActor(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, bob, carol := newUser(t), newUser(t), newUser(t)
	for _, c := range []*client{alice, bob, carol} {
		p.addMember(t, c, "member")
	}

	// Bob is a participant as the creator; creating logs nothing that notifies anyone else.
	tk := bob.createTask(t, p, map[string]any{})
	alice.comment(t, p, tk.TaskNumber, "<p>Please take a look.</p>")

	eventually(t, notifyTimeout, "bob's comment notification", func() bool {
		for _, n := range bob.notificationsFor(t, tk.ID) {
			if n.ActorID == alice.User.ID && n.ActivityType == "comment_created" {
				return true
			}
		}
		return false
	})
	if n := alice.notificationsFor(t, tk.ID); len(n) != 0 {
		t.Errorf("actor got %d notifications for their own activity", len(n))
	}
	if n := carol.notificationsFor(t, tk.ID); len(n) != 0 {
		t.Errorf("uninvolved member got %d notifications", len(n))
	}
}

func TestFollowAddsAndUnfollowRemovesRecipient(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, carol, dave := newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, carol, "guest")
	p.addMember(t, dave, "member")

	tk := alice.createTask(t, p, map[string]any{})
	carol.follow(t, p, tk.TaskNumber)
	dave.follow(t, p, tk.TaskNumber)
	if got := alice.getTask(t, p, tk.TaskNumber); !got.hasFollower(carol.User.ID) {
		t.Fatal("guest follower missing from task followers")
	}

	alice.comment(t, p, tk.TaskNumber, "<p>first</p>")
	eventually(t, notifyTimeout, "follower notification", func() bool {
		return len(carol.notificationsFor(t, tk.ID)) > 0
	})

	carol.must(t, http.MethodDelete, p.path("/tasks/%d/follow", tk.TaskNumber), nil, http.StatusOK, nil)
	before := totalEvents(carol.notificationsFor(t, tk.ID))
	daveBefore := totalEvents(dave.notificationsFor(t, tk.ID))

	alice.comment(t, p, tk.TaskNumber, "<p>second</p>")
	// Dave is fanned out from the same participant snapshot, so once he sees it carol has been skipped.
	eventually(t, notifyTimeout, "dave's second notification", func() bool {
		return totalEvents(dave.notificationsFor(t, tk.ID)) > daveBefore
	})
	if after := totalEvents(carol.notificationsFor(t, tk.ID)); after != before {
		t.Errorf("unfollowed user's events went from %d to %d", before, after)
	}
}

func TestMentionNotifiesAndAutoFollows(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	alice, carol, outsider := newUser(t), newUser(t), newUser(t)
	p.addMember(t, alice, "member")
	p.addMember(t, carol, "member")

	tk := alice.createTask(t, p, map[string]any{})
	alice.comment(t, p, tk.TaskNumber, "Can you approve, "+mention(carol)+" and "+mention(outsider)+"?")

	eventually(t, notifyTimeout, "mention notification", func() bool {
		for _, n := range carol.notificationsFor(t, tk.ID) {
			if n.Mentioned {
				return true
			}
		}
		return false
	})

	got := alice.getTask(t, p, tk.TaskNumber)
	if !got.hasFollower(carol.User.ID) {
		t.Error("mentioned member was not made a follower")
	}
	if got.hasFollower(outsider.User.ID) {
		t.Error("mentioned non-member was made a follower")
	}
	if n := outsider.notificationsFor(t, tk.ID); len(n) != 0 {
		t.Errorf("non-member got %d notifications for a project they cannot open", len(n))
	}
}

func totalEvents(ns []notification) int {
	total := 0
	for _, n := range ns {
		total += n.EventCount
	}
	return total
}
