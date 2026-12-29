-- ==================== CANVAS ====================

-- name: GetCanvasPageID :one
-- Deleted pages are included, so an open board can be told it is gone.
SELECT pg.id
FROM pages pg
JOIN projects p ON p.id = pg.project_id
WHERE p.project_key = sqlc.arg('project_key')::text
  AND pg.page_number = sqlc.arg('page_number')::int
  AND pg.kind = 'canvas';

-- name: GetCanvasAccess :one
-- No row when the user can't open the page (any more).
SELECT u.first_name, u.last_name,
       (NOT p.disabled AND (u.user_type::text = 'admin' OR COALESCE(pa.role::text, '') IN ('member', 'admin')))::boolean AS can_write
FROM pages pg
JOIN projects p ON p.id = pg.project_id AND p.deleted_at IS NULL
JOIN users u ON u.id = sqlc.arg('user_id')::uuid AND u.deactivated_at IS NULL
LEFT JOIN project_access pa ON pa.project_id = p.id AND pa.user_id = u.id
WHERE pg.id = sqlc.arg('page_id')::uuid
  AND pg.deleted_at IS NULL
  AND (u.user_type::text = 'admin' OR pa.role IS NOT NULL);

-- name: TouchPage :exec
UPDATE pages SET updated_at = NOW() WHERE id = $1 AND deleted_at IS NULL;

-- name: SetCanvasText :exec
-- A canvas page's content is a copy of the text on it, for search. Editing it does nothing.
UPDATE pages SET content = left(sqlc.arg('text')::text, 400000)
WHERE id = sqlc.arg('page_id')::uuid AND kind = 'canvas' AND deleted_at IS NULL
  AND content IS DISTINCT FROM left(sqlc.arg('text')::text, 400000);

-- name: AcquireCanvasLock :execrows
-- Affects no row while another holder's lock is live.
INSERT INTO canvas_locks (page_id, token, expires_at)
VALUES (sqlc.arg('page_id')::uuid, sqlc.arg('token')::uuid, NOW() + sqlc.arg('ttl_seconds')::int * INTERVAL '1 second')
ON CONFLICT (page_id) DO UPDATE
SET token = EXCLUDED.token, expires_at = EXCLUDED.expires_at
WHERE canvas_locks.expires_at < NOW();

-- name: RenewCanvasLock :execrows
UPDATE canvas_locks
SET expires_at = NOW() + sqlc.arg('ttl_seconds')::int * INTERVAL '1 second'
WHERE page_id = sqlc.arg('page_id')::uuid AND token = sqlc.arg('token')::uuid;

-- name: HoldCanvasLock :one
-- Keeps the lock from changing hands until the transaction ends.
SELECT page_id FROM canvas_locks
WHERE page_id = sqlc.arg('page_id')::uuid AND token = sqlc.arg('token')::uuid
FOR UPDATE;

-- name: ReleaseCanvasLock :exec
DELETE FROM canvas_locks
WHERE page_id = sqlc.arg('page_id')::uuid AND token = sqlc.arg('token')::uuid;

-- name: ListCanvasUpdates :many
SELECT data FROM canvas_updates WHERE page_id = $1 ORDER BY seq;

-- name: AppendCanvasUpdate :exec
INSERT INTO canvas_updates (page_id, seq, data)
SELECT sqlc.arg('page_id')::uuid, COALESCE(MAX(seq), 0) + 1, sqlc.arg('data')::bytea
FROM canvas_updates
WHERE page_id = sqlc.arg('page_id')::uuid;

-- name: GetCanvasUpdateSeq :one
SELECT seq FROM canvas_updates
WHERE page_id = sqlc.arg('page_id')::uuid
ORDER BY seq
LIMIT 1 OFFSET sqlc.arg('skip')::int;

-- name: DeleteCanvasUpdatesThrough :exec
DELETE FROM canvas_updates
WHERE page_id = sqlc.arg('page_id')::uuid AND seq <= sqlc.arg('seq')::bigint;

-- name: InsertCanvasUpdate :exec
INSERT INTO canvas_updates (page_id, seq, data) VALUES ($1, $2, $3);

-- name: ListCanvasMessages :many
-- Every thread's messages, or one thread's when thread_id is set.
SELECT t.id AS thread_id, t.anchor, t.resolved, t.created_at AS thread_created_at,
       m.id AS message_id, m.author_id, m.body, m.via, m.created_at, m.edited_at,
       u.username, u.first_name, u.last_name
FROM canvas_threads t
JOIN canvas_messages m ON m.page_id = t.page_id AND m.thread_id = t.id
JOIN users u ON u.id = m.author_id
WHERE t.page_id = sqlc.arg('page_id')::uuid
  AND (sqlc.narg('thread_id')::text IS NULL OR t.id = sqlc.narg('thread_id')::text)
ORDER BY t.created_at, t.id, m.created_at, m.id;

-- name: CreateCanvasThread :exec
INSERT INTO canvas_threads (page_id, id, anchor) VALUES ($1, $2, $3);

-- name: LockCanvasThread :one
SELECT id FROM canvas_threads WHERE page_id = $1 AND id = $2 FOR UPDATE;

-- name: CreateCanvasMessage :exec
INSERT INTO canvas_messages (page_id, thread_id, id, author_id, body, via)
VALUES ($1, $2, $3, $4, $5, $6);

-- name: UpdateCanvasThread :exec
UPDATE canvas_threads
SET resolved = COALESCE(sqlc.narg('resolved')::boolean, resolved),
    anchor = COALESCE(sqlc.narg('anchor')::jsonb, anchor)
WHERE page_id = sqlc.arg('page_id')::uuid AND id = sqlc.arg('id')::text;

-- name: EditCanvasMessage :execrows
UPDATE canvas_messages
SET body = sqlc.arg('body')::text, edited_at = NOW()
WHERE page_id = sqlc.arg('page_id')::uuid
  AND thread_id = sqlc.arg('thread_id')::text
  AND id = sqlc.arg('id')::text
  AND author_id = sqlc.arg('author_id')::uuid;

-- name: DeleteCanvasMessage :execrows
DELETE FROM canvas_messages
WHERE page_id = sqlc.arg('page_id')::uuid
  AND thread_id = sqlc.arg('thread_id')::text
  AND id = sqlc.arg('id')::text
  AND (author_id = sqlc.arg('user_id')::uuid OR sqlc.arg('is_admin')::boolean);

-- name: DeleteEmptyCanvasThread :exec
DELETE FROM canvas_threads t
WHERE t.page_id = sqlc.arg('page_id')::uuid AND t.id = sqlc.arg('id')::text
  AND NOT EXISTS (SELECT 1 FROM canvas_messages m WHERE m.page_id = t.page_id AND m.thread_id = t.id);

-- name: DeleteCanvasThread :execrows
-- Other people's messages are only removed by a project admin.
DELETE FROM canvas_threads t
WHERE t.page_id = sqlc.arg('page_id')::uuid AND t.id = sqlc.arg('id')::text
  AND (sqlc.arg('is_admin')::boolean OR NOT EXISTS (
      SELECT 1 FROM canvas_messages m
      WHERE m.page_id = t.page_id AND m.thread_id = t.id AND m.author_id <> sqlc.arg('user_id')::uuid));
