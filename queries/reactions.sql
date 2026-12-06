-- ==================== REACTIONS ====================

-- name: AddTaskReaction :execrows
-- Inserts unless the task already carries max_emojis distinct emojis and this one is new.
INSERT INTO task_reactions (task_id, user_id, emoji)
SELECT sqlc.arg('task_id')::uuid, sqlc.arg('user_id')::uuid, sqlc.arg('emoji')::text
WHERE EXISTS (
        SELECT 1 FROM task_reactions
        WHERE task_id = sqlc.arg('task_id')::uuid AND emoji = sqlc.arg('emoji')::text
    )
   OR (SELECT COUNT(DISTINCT emoji) FROM task_reactions WHERE task_id = sqlc.arg('task_id')::uuid) < sqlc.arg('max_emojis')::int
ON CONFLICT (task_id, emoji, user_id) DO NOTHING;

-- name: RemoveTaskReaction :exec
DELETE FROM task_reactions
WHERE task_id = $1 AND user_id = $2 AND emoji = $3;

-- name: HasTaskReaction :one
SELECT EXISTS (
    SELECT 1 FROM task_reactions
    WHERE task_id = $1 AND user_id = $2 AND emoji = $3
) AS reacted;

-- name: ListTaskReactions :many
SELECT r.emoji, r.user_id, u.username, u.first_name, u.last_name, u.avatar_url
FROM task_reactions r
JOIN users u ON u.id = r.user_id
WHERE r.task_id = $1
ORDER BY r.created_at ASC, r.user_id ASC;

-- name: AddCommentReaction :execrows
-- Inserts unless the comment already carries max_emojis distinct emojis and this one is new.
INSERT INTO comment_reactions (comment_id, user_id, emoji)
SELECT sqlc.arg('comment_id')::uuid, sqlc.arg('user_id')::uuid, sqlc.arg('emoji')::text
WHERE EXISTS (
        SELECT 1 FROM comment_reactions
        WHERE comment_id = sqlc.arg('comment_id')::uuid AND emoji = sqlc.arg('emoji')::text
    )
   OR (SELECT COUNT(DISTINCT emoji) FROM comment_reactions WHERE comment_id = sqlc.arg('comment_id')::uuid) < sqlc.arg('max_emojis')::int
ON CONFLICT (comment_id, emoji, user_id) DO NOTHING;

-- name: RemoveCommentReaction :exec
DELETE FROM comment_reactions
WHERE comment_id = $1 AND user_id = $2 AND emoji = $3;

-- name: HasCommentReaction :one
SELECT EXISTS (
    SELECT 1 FROM comment_reactions
    WHERE comment_id = $1 AND user_id = $2 AND emoji = $3
) AS reacted;

-- name: ListCommentReactions :many
SELECT r.emoji, r.user_id, u.username, u.first_name, u.last_name, u.avatar_url
FROM comment_reactions r
JOIN users u ON u.id = r.user_id
WHERE r.comment_id = $1
ORDER BY r.created_at ASC, r.user_id ASC;

-- name: ListTaskCommentReactions :many
SELECT r.comment_id, r.emoji, r.user_id, u.username, u.first_name, u.last_name, u.avatar_url
FROM comment_reactions r
JOIN comments c ON c.id = r.comment_id
JOIN users u ON u.id = r.user_id
WHERE c.task_id = $1 AND c.deleted_at IS NULL
ORDER BY r.created_at ASC, r.user_id ASC;
