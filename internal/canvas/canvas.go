// Package canvas runs live collaboration on canvas pages with the Inkspace sync server.
package canvas

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	inkspace "github.com/codingcoffee/inkspace/go"
	"github.com/codingcoffee/inkspace/go/engine"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"bureaucat/internal/store"
)

const (
	lockTTLSeconds  = 30
	tickInterval    = 10 * time.Second
	recheckEvery    = 6 // ticks between access rechecks
	queryTimeout    = 10 * time.Second
	acquireAttempts = 5
	acquireDelay    = 100 * time.Millisecond
)

var (
	// ErrBusy means another server instance has the canvas open, or this one is shutting down.
	ErrBusy     = errors.New("canvas is open on another server")
	errLockLost = errors.New("canvas lock lost")
)

// Service serves canvas pages. A canvas is open on one instance at a time: a database lock is held
// while anyone here has it open, and every write checks that lock, so two instances can't mix edits.
type Service struct {
	store  store.Querier
	pool   *pgxpool.Pool
	boards *inkspace.Server
	engine *engine.Engine

	mu       sync.Mutex // never held while calling boards, which calls back into Service
	sessions map[uuid.UUID]*session
	closed   bool
	wg       sync.WaitGroup
}

// session is one stretch of a canvas being open here. Its token is never reused, so a session that
// lost its lock must end before the canvas can be loaded again.
type session struct {
	pageID uuid.UUID
	token  uuid.UUID
	ready  chan struct{} // closed once the lock was taken or err is set
	err    error

	// Guarded by Service.mu.
	refs  int
	lost  bool
	dirty bool // edited since the page time was updated
	stale bool // edited since its text was indexed
	peers map[*peer]struct{}
}

type peer struct {
	userID   uuid.UUID
	canWrite bool
}

type requestKey struct{}

type request struct {
	pageID uuid.UUID
	access inkspace.Access
	err    error
}

func NewService(q store.Querier, pool *pgxpool.Pool) (*Service, error) {
	eng, err := engine.New(engine.Options{})
	if err != nil {
		return nil, err
	}
	s := &Service{store: q, pool: pool, engine: eng, sessions: map[uuid.UUID]*session{}}
	boards, err := inkspace.New(inkspace.Options{
		Storage: storage{s},
		DocID: func(r *http.Request) (string, error) {
			req, ok := r.Context().Value(requestKey{}).(request)
			if !ok {
				return "", inkspace.ErrInvalidDocID
			}
			return req.pageID.String(), nil
		},
		Authorize: func(r *http.Request, _ string) (inkspace.Access, error) {
			req, ok := r.Context().Value(requestKey{}).(request)
			if !ok {
				return inkspace.Access{}, inkspace.ErrForbidden
			}
			return req.access, req.err
		},
		OnChange: s.changed,
	})
	if err != nil {
		return nil, err
	}
	s.boards = boards
	return s, nil
}

// Serve runs one WebSocket connection to a canvas, until it closes. It returns ErrBusy, with
// nothing written, when the canvas can't be opened here right now.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request, pageID, userID uuid.UUID) error {
	access, err := s.access(r.Context(), pageID, userID)
	r = r.WithContext(context.WithValue(r.Context(), requestKey{}, request{pageID, access, err}))
	if err != nil {
		s.boards.ServeHTTP(w, r) // closes with the code that matches err
		return nil
	}
	p := &peer{userID: userID, canWrite: access.CanWrite}
	sess, err := s.open(pageID, p)
	if err != nil {
		return err
	}
	defer s.leave(sess, p)
	s.boards.ServeHTTP(w, r)
	return nil
}

func (s *Service) access(ctx context.Context, pageID, userID uuid.UUID) (inkspace.Access, error) {
	row, err := s.store.GetCanvasAccess(ctx, store.GetCanvasAccessParams{UserID: userID, PageID: pageID})
	if errors.Is(err, pgx.ErrNoRows) {
		return inkspace.Access{}, inkspace.ErrNotFound
	}
	if err != nil {
		return inkspace.Access{}, err
	}
	return inkspace.Access{
		User:     inkspace.User{ID: userID.String(), Name: strings.TrimSpace(row.FirstName + " " + row.LastName)},
		CanWrite: row.CanWrite,
	}, nil
}

// open joins p to the canvas's session, taking the lock if nobody here has it open yet.
func (s *Service) open(pageID uuid.UUID, p *peer) (*session, error) {
	s.mu.Lock()
	sess := s.sessions[pageID]
	if s.closed || (sess != nil && sess.lost) {
		s.mu.Unlock()
		return nil, ErrBusy
	}
	first := sess == nil
	if first {
		sess = &session{pageID: pageID, token: uuid.New(), ready: make(chan struct{}), peers: map[*peer]struct{}{}}
		s.sessions[pageID] = sess
	}
	sess.refs++
	sess.peers[p] = struct{}{}
	s.wg.Add(1)
	s.mu.Unlock()

	if first {
		sess.err = s.acquire(sess)
		close(sess.ready)
	}
	<-sess.ready
	if sess.err != nil {
		s.leave(sess, p)
		return nil, sess.err
	}
	return sess, nil
}

// acquire retries briefly, since a page reload can arrive before the old connection's release.
func (s *Service) acquire(sess *session) error {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	for i := range acquireAttempts {
		if i > 0 {
			time.Sleep(acquireDelay)
		}
		n, err := s.store.AcquireCanvasLock(ctx, store.AcquireCanvasLockParams{
			PageID: sess.pageID, Token: sess.token, TtlSeconds: lockTTLSeconds,
		})
		if err != nil {
			return err
		}
		if n > 0 {
			return nil
		}
	}
	return ErrBusy
}

func (s *Service) leave(sess *session, p *peer) {
	defer s.wg.Done()
	s.mu.Lock()
	delete(sess.peers, p)
	sess.refs--
	last, dirty, stale := sess.refs == 0, sess.dirty, sess.stale
	if last {
		delete(s.sessions, sess.pageID)
	}
	s.mu.Unlock()
	if !last || sess.err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	if dirty {
		s.touch(ctx, sess.pageID)
	}
	if err := s.store.ReleaseCanvasLock(ctx, store.ReleaseCanvasLockParams{PageID: sess.pageID, Token: sess.token}); err != nil {
		slog.Warn("canvas: release lock", "page", sess.pageID, "err", err)
	}
	if stale {
		s.index(context.Background(), sess.pageID)
	}
}

func (s *Service) changed(docID string, _ inkspace.User) {
	pageID, err := uuid.Parse(docID)
	if err != nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if sess := s.sessions[pageID]; sess != nil {
		sess.dirty, sess.stale = true, true
	}
}

func (s *Service) touch(ctx context.Context, pageID uuid.UUID) {
	if err := s.store.TouchPage(ctx, pageID); err != nil {
		slog.Warn("canvas: update page time", "page", pageID, "err", err)
	}
}

// Disconnect makes everyone on a canvas reconnect, which checks their access again.
func (s *Service) Disconnect(pageID uuid.UUID) { s.boards.Disconnect(pageID.String()) }

// Run renews locks, disconnects people whose access changed and indexes text, until ctx ends.
func (s *Service) Run(ctx context.Context) {
	go s.indexOpen(ctx)
	ticker := time.NewTicker(tickInterval)
	defer ticker.Stop()
	for tick := 1; ; tick++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.maintain(ctx, tick%recheckEvery == 0)
		}
	}
}

func (s *Service) maintain(ctx context.Context, recheck bool) {
	s.mu.Lock()
	open := make([]*session, 0, len(s.sessions))
	for _, sess := range s.sessions {
		open = append(open, sess)
	}
	s.mu.Unlock()

	for _, sess := range open {
		select {
		case <-sess.ready:
		default:
			continue
		}
		if sess.err != nil {
			continue
		}
		n, err := s.store.RenewCanvasLock(ctx, store.RenewCanvasLockParams{
			PageID: sess.pageID, Token: sess.token, TtlSeconds: lockTTLSeconds,
		})
		if err != nil {
			slog.Warn("canvas: renew lock", "page", sess.pageID, "err", err) // writes still check it
			continue
		}

		s.mu.Lock()
		if n == 0 {
			sess.lost = true
		}
		lost, dirty := sess.lost, sess.dirty
		sess.dirty = false
		peers := make([]peer, 0, len(sess.peers))
		for p := range sess.peers {
			peers = append(peers, *p)
		}
		s.mu.Unlock()

		if dirty {
			s.touch(ctx, sess.pageID)
		}
		if lost || (recheck && s.accessChanged(ctx, sess.pageID, peers)) {
			s.Disconnect(sess.pageID)
		}
	}
}

func (s *Service) accessChanged(ctx context.Context, pageID uuid.UUID, peers []peer) bool {
	for _, p := range peers {
		access, err := s.access(ctx, pageID, p.userID)
		if errors.Is(err, inkspace.ErrNotFound) {
			return true
		}
		if err == nil && access.CanWrite != p.canWrite {
			return true
		}
	}
	return false
}

// Close disconnects everyone and releases the locks, so another instance can take over at once.
func (s *Service) Close(ctx context.Context) error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	err := s.boards.Close(ctx)
	done := make(chan struct{})
	go func() { s.wg.Wait(); close(done) }()
	select {
	case <-done:
		return err
	case <-ctx.Done():
		return errors.Join(err, ctx.Err())
	}
}
