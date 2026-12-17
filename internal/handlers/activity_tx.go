package handlers

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"bureaucat/internal/activity"
	"bureaucat/internal/store"
)

// inActivityTx commits a change together with its activity (and queued webhooks), then notifies.
func inActivityTx(ctx context.Context, pool *pgxpool.Pool, svc *activity.Service, fn func(q *store.Queries, feed *activity.Feed) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := store.New(tx)
	feed := svc.Feed(q)
	if err := fn(q, feed); err != nil {
		return err
	}
	if err := feed.Err(); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	feed.Notify()
	return nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
