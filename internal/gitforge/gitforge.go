// Package gitforge verifies and parses pull/merge request webhooks from GitHub,
// GitLab, Gitea and Forgejo into one shape, and finds task keys in them.
package gitforge

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	GitHub  = "github"
	GitLab  = "gitlab"
	Gitea   = "gitea"
	Forgejo = "forgejo"
)

// Providers lists the supported forges.
var Providers = []string{GitHub, GitLab, Gitea, Forgejo}

// Normalized pull request states.
const (
	StateOpen   = "open"
	StateDraft  = "draft"
	StateMerged = "merged"
	StateClosed = "closed"
)

// ErrSignature means the request was not signed with the connection's secret.
var ErrSignature = errors.New("signature or token does not match the connection secret")

// Failures specific to GitLab signing tokens.
var (
	ErrUnsigned     = errors.New("delivery is not signed, but this connection requires GitLab's signing token")
	ErrTimestamp    = errors.New("webhook-timestamp is missing or more than 5 minutes off this server's clock")
	ErrSigningToken = errors.New("signing token must be the whsec_... value GitLab generated")
)

const (
	signingTokenPrefix = "whsec_"
	signatureTolerance = 5 * time.Minute
)

// PullRequest is a pull/merge request as the forge last described it.
type PullRequest struct {
	RepoID       string
	RepoName     string
	Number       int
	Title        string
	Body         string
	URL          string
	SourceBranch string
	TargetBranch string
	State        string
	Author       string
	UpdatedAt    time.Time
}

// Event kinds.
const (
	KindPing        = "ping"
	KindPullRequest = "pull_request"
	KindIgnored     = "ignored"
)

// Event is a parsed delivery; PR is set only for KindPullRequest.
type Event struct {
	Kind string
	Name string
	PR   *PullRequest
}

// IsDone reports whether a state is terminal (merged or closed).
func IsDone(state string) bool {
	return state == StateMerged || state == StateClosed
}

// EventName returns the forge's event header, for error reports.
func EventName(provider string, h http.Header) string {
	switch provider {
	case GitHub:
		return h.Get("X-GitHub-Event")
	case GitLab:
		return h.Get("X-Gitlab-Event")
	default:
		if v := h.Get("X-Forgejo-Event"); v != "" {
			return v
		}
		if v := h.Get("X-Gitea-Event"); v != "" {
			return v
		}
		return h.Get("X-GitHub-Event")
	}
}

// Verify checks that the delivery came from a forge holding secret. A GitLab connection
// with a signingToken accepts only signed deliveries and ignores secret.
func Verify(provider string, h http.Header, body []byte, secret, signingToken string) error {
	if provider == GitLab && signingToken != "" {
		return verifySigned(h, body, signingToken, time.Now())
	}
	if secret == "" {
		return ErrSignature
	}
	switch provider {
	case GitLab:
		token := h.Get("X-Gitlab-Token")
		if subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1 {
			return nil
		}
		return ErrSignature
	case GitHub:
		return checkHMAC(strings.TrimPrefix(h.Get("X-Hub-Signature-256"), "sha256="), body, secret)
	case Gitea, Forgejo:
		for _, name := range []string{"X-Forgejo-Signature", "X-Gitea-Signature"} {
			if sig := h.Get(name); sig != "" {
				return checkHMAC(sig, body, secret)
			}
		}
		return checkHMAC(strings.TrimPrefix(h.Get("X-Hub-Signature-256"), "sha256="), body, secret)
	}
	return fmt.Errorf("unknown provider %q", provider)
}

// DecodeSigningToken returns the HMAC key inside a "whsec_<base64>" token.
func DecodeSigningToken(token string) ([]byte, error) {
	encoded, ok := strings.CutPrefix(token, signingTokenPrefix)
	if !ok {
		return nil, ErrSigningToken
	}
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) == 0 {
		return nil, ErrSigningToken
	}
	return key, nil
}

// verifySigned checks a Standard Webhooks signature: HMAC-SHA256 over "id.timestamp.body".
func verifySigned(h http.Header, body []byte, token string, now time.Time) error {
	key, err := DecodeSigningToken(token)
	if err != nil {
		return err
	}
	id, timestamp, signatures := h.Get("webhook-id"), h.Get("webhook-timestamp"), h.Get("webhook-signature")
	if id == "" || signatures == "" {
		return ErrUnsigned
	}
	seconds, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return ErrTimestamp
	}
	sent := time.Unix(seconds, 0)
	if sent.Before(now.Add(-signatureTolerance)) || sent.After(now.Add(signatureTolerance)) {
		return ErrTimestamp
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(id + "." + timestamp + "."))
	mac.Write(body)
	want := mac.Sum(nil)
	for _, entry := range strings.Fields(signatures) {
		encoded, ok := strings.CutPrefix(entry, "v1,")
		if !ok {
			continue
		}
		if got, err := base64.StdEncoding.DecodeString(encoded); err == nil && hmac.Equal(got, want) {
			return nil
		}
	}
	return ErrSignature
}

func checkHMAC(sigHex string, body []byte, secret string) error {
	sig, err := hex.DecodeString(strings.TrimSpace(sigHex))
	if err != nil || len(sig) == 0 {
		return ErrSignature
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return ErrSignature
	}
	return nil
}

// Parse turns a verified delivery into an Event. Events other than pull/merge
// requests come back as KindIgnored.
func Parse(provider string, h http.Header, body []byte) (Event, error) {
	name := EventName(provider, h)
	ev := Event{Kind: KindIgnored, Name: name}
	switch provider {
	case GitHub:
		switch name {
		case "ping":
			ev.Kind = KindPing
			return ev, nil
		case "pull_request":
			return parseGitHubLike(ev, body, false)
		}
		return ev, nil
	case Gitea, Forgejo:
		if !strings.HasPrefix(name, "pull_request") {
			return ev, nil
		}
		return parseGitHubLike(ev, body, true)
	case GitLab:
		var kind struct {
			ObjectKind string `json:"object_kind"`
		}
		if err := json.Unmarshal(body, &kind); err != nil {
			return ev, fmt.Errorf("invalid JSON payload: %w", err)
		}
		if kind.ObjectKind != "merge_request" {
			return ev, nil
		}
		return parseGitLab(ev, body)
	}
	return ev, fmt.Errorf("unknown provider %q", provider)
}

type ghPayload struct {
	PullRequest *struct {
		Number    int       `json:"number"`
		Title     string    `json:"title"`
		Body      string    `json:"body"`
		HTMLURL   string    `json:"html_url"`
		State     string    `json:"state"`
		Draft     bool      `json:"draft"`
		Merged    bool      `json:"merged"`
		UpdatedAt time.Time `json:"updated_at"`
		User      struct {
			Login string `json:"login"`
		} `json:"user"`
		Head struct {
			Ref string `json:"ref"`
		} `json:"head"`
		Base struct {
			Ref string `json:"ref"`
		} `json:"base"`
	} `json:"pull_request"`
	Repository struct {
		ID       json.Number `json:"id"`
		FullName string      `json:"full_name"`
	} `json:"repository"`
}

// parseGitHubLike reads GitHub's pull_request payload, which Gitea and Forgejo mirror.
func parseGitHubLike(ev Event, body []byte, wipTitles bool) (Event, error) {
	var p ghPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return ev, fmt.Errorf("invalid JSON payload: %w", err)
	}
	pr := p.PullRequest
	if pr == nil || pr.Number <= 0 {
		return ev, nil
	}
	if p.Repository.ID == "" || pr.HTMLURL == "" {
		return ev, errors.New("payload is missing the repository id or pull request URL")
	}
	draft := pr.Draft || (wipTitles && isWIPTitle(pr.Title))
	state := StateOpen
	switch {
	case pr.Merged:
		state = StateMerged
	case pr.State == "closed":
		state = StateClosed
	case draft:
		state = StateDraft
	}
	ev.Kind = KindPullRequest
	ev.PR = &PullRequest{
		RepoID:       p.Repository.ID.String(),
		RepoName:     p.Repository.FullName,
		Number:       pr.Number,
		Title:        pr.Title,
		Body:         pr.Body,
		URL:          pr.HTMLURL,
		SourceBranch: pr.Head.Ref,
		TargetBranch: pr.Base.Ref,
		State:        state,
		Author:       pr.User.Login,
		UpdatedAt:    orNow(pr.UpdatedAt),
	}
	return ev, nil
}

func isWIPTitle(title string) bool {
	t := strings.ToUpper(strings.TrimSpace(title))
	return strings.HasPrefix(t, "WIP:") || strings.HasPrefix(t, "[WIP]")
}

type glPayload struct {
	User struct {
		Username string `json:"username"`
	} `json:"user"`
	Project struct {
		ID                json.Number `json:"id"`
		PathWithNamespace string      `json:"path_with_namespace"`
	} `json:"project"`
	Attrs struct {
		IID            int    `json:"iid"`
		Title          string `json:"title"`
		Description    string `json:"description"`
		URL            string `json:"url"`
		State          string `json:"state"`
		Action         string `json:"action"`
		Draft          bool   `json:"draft"`
		WorkInProgress bool   `json:"work_in_progress"`
		SourceBranch   string `json:"source_branch"`
		TargetBranch   string `json:"target_branch"`
		UpdatedAt      string `json:"updated_at"`
	} `json:"object_attributes"`
}

func parseGitLab(ev Event, body []byte) (Event, error) {
	var p glPayload
	if err := json.Unmarshal(body, &p); err != nil {
		return ev, fmt.Errorf("invalid JSON payload: %w", err)
	}
	a := p.Attrs
	if a.IID <= 0 {
		return ev, nil
	}
	if p.Project.ID == "" || a.URL == "" {
		return ev, errors.New("payload is missing the project id or merge request URL")
	}
	state := StateOpen
	switch a.State {
	case "merged":
		state = StateMerged
	case "closed":
		state = StateClosed
	default:
		if a.Draft || a.WorkInProgress {
			state = StateDraft
		}
	}
	// "user" is whoever triggered the event, which is the author only when the MR is opened.
	author := ""
	if a.Action == "open" {
		author = p.User.Username
	}
	ev.Kind = KindPullRequest
	ev.PR = &PullRequest{
		RepoID:       p.Project.ID.String(),
		RepoName:     p.Project.PathWithNamespace,
		Number:       a.IID,
		Title:        a.Title,
		Body:         a.Description,
		URL:          a.URL,
		SourceBranch: a.SourceBranch,
		TargetBranch: a.TargetBranch,
		State:        state,
		Author:       author,
		UpdatedAt:    orNow(parseGitLabTime(a.UpdatedAt)),
	}
	return ev, nil
}

var gitLabTimeLayouts = []string{time.RFC3339, "2006-01-02 15:04:05 MST", "2006-01-02 15:04:05 -0700"}

func parseGitLabTime(v string) time.Time {
	for _, layout := range gitLabTimeLayouts {
		if t, err := time.Parse(layout, v); err == nil {
			return t
		}
	}
	return time.Time{}
}

func orNow(t time.Time) time.Time {
	if t.IsZero() {
		return time.Now().UTC()
	}
	return t.UTC()
}

var refPattern = regexp.MustCompile(`[A-Za-z0-9]{2,10}-[0-9]{1,9}`)

// maxRefs caps how many task keys one pull request can link.
const maxRefs = 50

// ExtractRefs returns the uppercased, deduplicated "KEY-NUM" keys a PR names. Branches match in
// any case; title and description only in uppercase, so prose like "utf-8" doesn't link.
func ExtractRefs(pr PullRequest) []string {
	seen := map[string]bool{}
	var refs []string
	add := func(text string, anyCase bool) {
		for _, loc := range refPattern.FindAllStringIndex(text, -1) {
			if len(refs) >= maxRefs {
				return
			}
			start, end := loc[0], loc[1]
			if start > 0 && isAlnum(text[start-1]) {
				continue
			}
			if end < len(text) && isAlnum(text[end]) {
				continue
			}
			raw := text[start:end]
			dash := strings.LastIndexByte(raw, '-')
			key, numStr := raw[:dash], raw[dash+1:]
			if !anyCase && key != strings.ToUpper(key) {
				continue
			}
			num, err := strconv.Atoi(numStr)
			if err != nil || num <= 0 {
				continue
			}
			ref := strings.ToUpper(key) + "-" + strconv.Itoa(num)
			if !seen[ref] {
				seen[ref] = true
				refs = append(refs, ref)
			}
		}
	}
	add(pr.SourceBranch, true)
	add(pr.Title, false)
	add(pr.Body, false)
	return refs
}

// SplitRef splits "KEY-NUM" into its parts.
func SplitRef(ref string) (string, int, bool) {
	dash := strings.LastIndexByte(ref, '-')
	if dash <= 0 {
		return "", 0, false
	}
	num, err := strconv.Atoi(ref[dash+1:])
	if err != nil {
		return "", 0, false
	}
	return ref[:dash], num, true
}

func isAlnum(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}
