package canvas

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"bureaucat/internal/store"
)

// storage implements inkspace.Storage on canvas_updates.
type storage struct{ s *Service }

func (st storage) Load(ctx context.Context, docID string) ([][]byte, error) {
	pageID, err := uuid.Parse(docID)
	if err != nil {
		return nil, err
	}
	return st.s.store.ListCanvasUpdates(ctx, pageID)
}

func (st storage) Append(ctx context.Context, docID string, update []byte) error {
	return st.s.locked(ctx, docID, func(q *store.Queries, pageID uuid.UUID) error {
		return q.AppendCanvasUpdate(ctx, store.AppendCanvasUpdateParams{PageID: pageID, Data: update})
	})
}

// Compact stores the snapshot under the sequence number of the last update it replaces, so it sorts
// before the ones that are kept.
func (st storage) Compact(ctx context.Context, docID string, n int, snapshot []byte) error {
	if n <= 0 {
		return fmt.Errorf("canvas: compacting %d updates", n)
	}
	return st.s.locked(ctx, docID, func(q *store.Queries, pageID uuid.UUID) error {
		through, err := q.GetCanvasUpdateSeq(ctx, store.GetCanvasUpdateSeqParams{PageID: pageID, Skip: int32(n - 1)})
		if err != nil {
			return err
		}
		if err := q.DeleteCanvasUpdatesThrough(ctx, store.DeleteCanvasUpdatesThroughParams{PageID: pageID, Seq: through}); err != nil {
			return err
		}
		return q.InsertCanvasUpdate(ctx, store.InsertCanvasUpdateParams{PageID: pageID, Seq: through, Data: snapshot})
	})
}

// Delete is never used: pages are soft-deleted, and a purged page's updates cascade.
func (st storage) Delete(context.Context, string) error {
	return errors.New("canvas: boards are deleted with their page")
}

// locked runs fn in a transaction, only if this instance's session still holds the canvas lock.
func (s *Service) locked(ctx context.Context, docID string, fn func(q *store.Queries, pageID uuid.UUID) error) error {
	pageID, err := uuid.Parse(docID)
	if err != nil {
		return err
	}
	s.mu.Lock()
	sess := s.sessions[pageID]
	s.mu.Unlock()
	if sess == nil {
		return errLockLost
	}
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		q := store.New(tx)
		_, err := q.HoldCanvasLock(ctx, store.HoldCanvasLockParams{PageID: pageID, Token: sess.token})
		if errors.Is(err, pgx.ErrNoRows) {
			return errLockLost
		}
		if err != nil {
			return err
		}
		return fn(q, pageID)
	})
}
