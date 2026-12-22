package mattermostbot

import (
	"context"
	"fmt"
	"log"
	"regexp"
	"strings"
	"time"

	"bureaucat/internal/assistant"
)

const maxPostRunes = 16000

type replier struct {
	ctx       context.Context
	client    *client
	channelID string
	rootID    string
	appURL    string
}

func (r *replier) post(msg string) {
	if runes := []rune(msg); len(runes) > maxPostRunes {
		msg = string(runes[:maxPostRunes]) + "\n\n…(truncated)"
	}
	if err := r.client.createPost(r.ctx, r.channelID, r.rootID, msg); err != nil {
		log.Printf("mattermost assistant: post reply: %v", err)
	}
}

const (
	reactionWorking = "large_yellow_circle"
	reactionDone    = "large_green_circle"
)

func (r *replier) react(botID, postID, emoji string) {
	if err := r.client.addReaction(r.ctx, botID, postID, emoji); err != nil {
		log.Printf("mattermost assistant: add reaction: %v", err)
	}
}

func (r *replier) unreact(botID, postID, emoji string) {
	if err := r.client.removeReaction(r.ctx, botID, postID, emoji); err != nil {
		log.Printf("mattermost assistant: remove reaction: %v", err)
	}
}

// typing shows "bot is typing" in the thread until the returned func is called.
func (r *replier) typing(botID string) func() {
	ctx, cancel := context.WithCancel(r.ctx)
	go func() {
		t := time.NewTicker(4 * time.Second)
		defer t.Stop()
		for {
			_ = r.client.typing(ctx, botID, r.channelID, r.rootID)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
	return cancel
}

// emitter posts assistant replies as they arrive.
type emitter struct {
	r *replier
}

func (e *emitter) Emit(ev assistant.Event) {
	if ev.Type == "message" && strings.TrimSpace(ev.Text) != "" {
		e.r.post(sanitize(ev.Text, e.r.appURL))
	}
}

var (
	linkRe    = regexp.MustCompile(`(!?)\[([^\]]*)\]\(\s*<?([^)\s>]*)>?(?:\s+"[^"]*")?\s*\)`)
	bareURLRe = regexp.MustCompile(`(?i)\b(?:[a-z][a-z0-9+.-]*://|www\.)[^\s<>()\[\]` + "`" + `]+`)
	massRe    = regexp.MustCompile(`(?i)@(?:channel|all|here)\b`)
)

// sanitize keeps only links into Bureaucat, so Mattermost never previews or fetches other URLs
// a prompt injection could plant; images become their alt text and @channel-style pings are defused.
func sanitize(text, appURL string) string {
	base := strings.TrimRight(appURL, "/")
	inApp := func(u string) bool { return u == base || strings.HasPrefix(u, base+"/") }

	var links []string
	text = linkRe.ReplaceAllStringFunc(text, func(m string) string {
		g := linkRe.FindStringSubmatch(m)
		label, target := g[2], g[3]
		if strings.HasPrefix(target, "/") && !strings.HasPrefix(target, "//") {
			target = base + target
		}
		if g[1] != "" || !inApp(target) {
			return label
		}
		links = append(links, fmt.Sprintf("[%s](%s)", label, target))
		return fmt.Sprintf("\x00%d\x00", len(links)-1)
	})
	text = defuseURLs(text, inApp)
	for i := range links {
		links[i] = defuseMentions(links[i])
	}
	text = defuseMentions(text)
	for i, l := range links {
		text = strings.Replace(text, fmt.Sprintf("\x00%d\x00", i), l, 1)
	}
	return separateTables(text)
}

var tableDelimRe = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?\s*$`)

// separateTables adds the blank line Mattermost needs before a table that directly follows text.
func separateTables(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, 0, len(lines))
	for i, line := range lines {
		isHeader := i+1 < len(lines) && strings.Contains(line, "|") && tableDelimRe.MatchString(lines[i+1])
		if isHeader && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) != "" {
			out = append(out, "")
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

func defuseMentions(s string) string {
	return massRe.ReplaceAllStringFunc(s, func(m string) string { return "`" + m + "`" })
}

func defuseURLs(s string, inApp func(string) bool) string {
	return bareURLRe.ReplaceAllStringFunc(s, func(u string) string {
		if inApp(u) {
			return u
		}
		return "`" + u + "`"
	})
}
