package cli

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

var seedReactionEmojis = []string{"👍", "🎉", "❤️", "🚀", "👀", "😄", "🙏", "🔥", "💯", "😕", "👎", "✅", "🤔", "😂"}
var seedReactionWeights = []int32{30, 12, 10, 9, 9, 8, 6, 6, 4, 3, 2, 5, 4, 4}

// Picks 1-3 weighted emojis per target and a skewed number of reactors (mostly 1-2, rarely ~10)
// from the project's active members; the lateral WHERE clauses force per-row re-evaluation.
const seedTaskReactionsSQL = `
INSERT INTO task_reactions (task_id, user_id, emoji, created_at)
SELECT t.id, m.user_id, e.emoji, LEAST(NOW(), t.created_at + random() * INTERVAL '14 days')
FROM tasks t
CROSS JOIN LATERAL (
    SELECT x.emoji FROM unnest($1::text[], $2::int[]) AS x(emoji, w)
    WHERE t.id IS NOT NULL
    ORDER BY -ln(1 - random()) / x.w
    LIMIT 1 + floor(random() * 3)::int
) e
CROSS JOIN LATERAL (
    SELECT pm.user_id FROM project_members pm
    JOIN users u ON u.id = pm.user_id
    WHERE pm.project_id = t.project_id AND u.deactivated_at IS NULL AND e.emoji IS NOT NULL
    ORDER BY random()
    LIMIT 1 + floor(power(random(), 3) * 10)::int
) m
WHERE t.deleted_at IS NULL AND random() < $3
ON CONFLICT DO NOTHING`

const seedCommentReactionsSQL = `
INSERT INTO comment_reactions (comment_id, user_id, emoji, created_at)
SELECT c.id, m.user_id, e.emoji, LEAST(NOW(), c.created_at + random() * INTERVAL '3 days')
FROM comments c
JOIN tasks t ON t.id = c.task_id
CROSS JOIN LATERAL (
    SELECT x.emoji FROM unnest($1::text[], $2::int[]) AS x(emoji, w)
    WHERE c.id IS NOT NULL
    ORDER BY -ln(1 - random()) / x.w
    LIMIT 1 + floor(random() * 2)::int
) e
CROSS JOIN LATERAL (
    SELECT pm.user_id FROM project_members pm
    JOIN users u ON u.id = pm.user_id
    WHERE pm.project_id = t.project_id AND u.deactivated_at IS NULL
      AND pm.user_id <> c.created_by AND e.emoji IS NOT NULL
    ORDER BY random()
    LIMIT 1 + floor(power(random(), 3) * 8)::int
) m
WHERE c.deleted_at IS NULL AND t.deleted_at IS NULL AND random() < $3
ON CONFLICT DO NOTHING`

// seedReactions sprinkles random emoji reactions over every seeded task and comment.
func seedReactions(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT setseed(0.42)`); err != nil {
		return fmt.Errorf("setseed: %w", err)
	}
	tasks, err := conn.Exec(ctx, seedTaskReactionsSQL, seedReactionEmojis, seedReactionWeights, 0.3)
	if err != nil {
		return fmt.Errorf("task reactions: %w", err)
	}
	comments, err := conn.Exec(ctx, seedCommentReactionsSQL, seedReactionEmojis, seedReactionWeights, 0.35)
	if err != nil {
		return fmt.Errorf("comment reactions: %w", err)
	}
	fmt.Printf("  Added %d task reactions and %d comment reactions\n", tasks.RowsAffected(), comments.RowsAffected())
	return nil
}
