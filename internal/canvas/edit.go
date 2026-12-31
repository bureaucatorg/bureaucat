package canvas

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	inkspace "github.com/codingcoffee/inkspace/go"
	"github.com/codingcoffee/inkspace/go/engine"
	"github.com/google/uuid"

	"bureaucat/internal/store"
)

const indexInterval = time.Minute

// Bureaucat shows one board per canvas, so shapes on another page would be out of reach.
var editRules = engine.ApplyOptions{DenyOps: []string{"createPage"}}

// OpsGuide and OpsSchema tell an AI model which operations Apply takes.
func OpsGuide() string           { return engine.OpsGuide(editRules) }
func OpsSchema() json.RawMessage { return engine.OpsSchema(editRules) }

var viaLabels = map[string]string{"assistant": "via assistant", "mcp": "via MCP", "pat": "via API"}

// AuthorName is how someone is shown on a canvas, e.g. "Ada Lovelace (via assistant)".
func AuthorName(name, via string) string {
	if label := viaLabels[via]; label != "" {
		return name + " (" + label + ")"
	}
	return name
}

// Read describes a canvas. It needs no lock: edits are stored before anyone else sees them.
func (s *Service) Read(ctx context.Context, pageID uuid.UUID, opts engine.ReadOptions) (string, error) {
	updates, err := s.store.ListCanvasUpdates(ctx, pageID)
	if err != nil {
		return "", err
	}
	return s.engine.Read(ctx, updates, opts)
}

// Apply runs a batch of Inkspace operations, live for everyone on the canvas. If one is invalid,
// nothing changes and the result says why.
func (s *Service) Apply(ctx context.Context, pageID, userID uuid.UUID, via string, ops []byte) (engine.Result, error) {
	return s.edit(ctx, pageID, userID, via, func(boards engine.Boards, opts engine.ApplyOptions) (engine.Result, error) {
		return boards.Apply(ctx, pageID.String(), ops, opts)
	})
}

// ImportMermaid adds a Mermaid flowchart, beside what is on the canvas already.
func (s *Service) ImportMermaid(ctx context.Context, pageID, userID uuid.UUID, via, source string) (engine.Result, error) {
	return s.edit(ctx, pageID, userID, via, func(boards engine.Boards, opts engine.ApplyOptions) (engine.Result, error) {
		return boards.ImportMermaid(ctx, pageID.String(), source, engine.MermaidOptions{ApplyOptions: opts})
	})
}

// edit holds the canvas lock like a browser would, so it returns ErrBusy when another instance has it.
func (s *Service) edit(ctx context.Context, pageID, userID uuid.UUID, via string, fn func(engine.Boards, engine.ApplyOptions) (engine.Result, error)) (engine.Result, error) {
	access, err := s.access(ctx, pageID, userID)
	if err != nil {
		return engine.Result{}, err
	}
	if !access.CanWrite {
		return engine.Result{}, inkspace.ErrForbidden
	}
	p := &peer{userID: userID, canWrite: true}
	sess, err := s.open(pageID, p)
	if err != nil {
		return engine.Result{}, err
	}
	defer s.leave(sess, p)
	opts := editRules
	opts.User, opts.Agent = access.User, AuthorName(access.User.Name, via)
	res, err := fn(engine.Boards{Server: s.boards, Engine: s.engine}, opts)
	if errors.Is(err, errLockLost) {
		err = ErrBusy
	}
	return res, err
}

// indexOpen keeps search up to date for canvases that stay open; leave covers the rest.
func (s *Service) indexOpen(ctx context.Context) {
	ticker := time.NewTicker(indexInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		var stale []uuid.UUID
		s.mu.Lock()
		for id, sess := range s.sessions {
			if sess.stale {
				sess.stale = false
				stale = append(stale, id)
			}
		}
		s.mu.Unlock()
		for _, id := range stale {
			s.index(ctx, id)
		}
	}
}

// index copies the text on a canvas to its page's content, which search reads.
func (s *Service) index(ctx context.Context, pageID uuid.UUID) {
	ctx, cancel := context.WithTimeout(ctx, queryTimeout)
	defer cancel()
	text, err := s.Read(ctx, pageID, engine.ReadOptions{Format: "markdown", NoComments: true})
	if err == nil {
		_, text, _ = strings.Cut(text, "\n\n") // the heading is Inkspace's own page name
		text = strings.ReplaceAll(strings.ToValidUTF8(text, ""), "\x00", "")
		err = s.store.SetCanvasText(ctx, store.SetCanvasTextParams{PageID: pageID, Text: strings.TrimSpace(text)})
	}
	if err != nil {
		slog.Warn("canvas: index text", "page", pageID, "err", err)
	}
}
