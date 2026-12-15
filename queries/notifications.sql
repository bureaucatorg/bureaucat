-- ==================== NOTIFICATIONS ====================

-- name: LockNotificationSlot :exec
-- Serializes find-or-create per (recipient, task) so concurrent activity can't create duplicate rows.
SELECT pg_advisory_xact_lock(hashtextextended('notifications:' || sqlc.arg('recipient_id')::uuid::text || ':' || sqlc.arg('task_id')::uuid::text, 0));

-- name: GetOpenNotification :one
-- Most recent notification for a (recipient, task) pair still within the
-- coalescing window. Used to merge new activity into an existing notification
-- instead of creating a new one (max 1 notification per task per window).
SELECT id, recipient_id, task_id, activity_type, actor_id, event_count, read_at, created_at, updated_at, mentioned
FROM notifications
WHERE recipient_id = sqlc.arg('recipient_id')
  AND task_id = sqlc.arg('task_id')
  AND created_at > sqlc.arg('cutoff')
ORDER BY created_at DESC
LIMIT 1;

-- name: CreateNotification :one
INSERT INTO notifications (recipient_id, task_id, activity_type, actor_id, comment_id, via, mentioned)
VALUES (sqlc.arg('recipient_id'), sqlc.arg('task_id'), sqlc.arg('activity_type'), NULLIF(sqlc.arg('actor_id')::uuid, '00000000-0000-0000-0000-000000000000'::uuid), sqlc.narg('comment_id'), sqlc.arg('via'), sqlc.arg('mentioned'))
RETURNING id, recipient_id, task_id, activity_type, actor_id, event_count, read_at, created_at, updated_at, mentioned;

-- name: CoalesceNotification :exec
-- Merge a new activity into an existing open notification: bump the count,
-- update the latest actor/type/comment, and re-surface as unread.
-- A mention stays the headline: later non-mention activity keeps its actor/type/comment.
UPDATE notifications
SET event_count   = event_count + 1,
    activity_type = CASE WHEN mentioned AND NOT sqlc.arg('mentioned')::boolean THEN activity_type ELSE sqlc.arg('activity_type') END,
    actor_id      = CASE WHEN mentioned AND NOT sqlc.arg('mentioned')::boolean THEN actor_id ELSE NULLIF(sqlc.arg('actor_id')::uuid, '00000000-0000-0000-0000-000000000000'::uuid) END,
    comment_id    = CASE WHEN mentioned AND NOT sqlc.arg('mentioned')::boolean THEN comment_id ELSE sqlc.narg('comment_id') END,
    via           = CASE WHEN mentioned AND NOT sqlc.arg('mentioned')::boolean THEN via ELSE sqlc.arg('via') END,
    mentioned     = mentioned OR sqlc.arg('mentioned')::boolean,
    read_at       = NULL,
    updated_at    = NOW()
WHERE id = sqlc.arg('id');

-- name: ListNotifications :many
-- A recipient's notifications, newest first, with task/project/actor display fields.
SELECT n.id, n.task_id, n.activity_type, COALESCE(n.actor_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS actor_id, n.comment_id, n.event_count, n.read_at, n.created_at, n.updated_at, n.via, n.mentioned,
       COALESCE(u.username, '')::text AS username, COALESCE(u.first_name, '')::text AS first_name, COALESCE(u.last_name, '')::text AS last_name, u.avatar_url,
       t.task_number, t.title AS task_title, p.project_key
FROM notifications n
LEFT JOIN users u ON n.actor_id = u.id
JOIN tasks t ON n.task_id = t.id
JOIN projects p ON t.project_id = p.id
WHERE n.recipient_id = sqlc.arg('recipient_id')
  AND t.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
ORDER BY n.created_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountNotifications :one
SELECT COUNT(*)
FROM notifications n
JOIN tasks t ON n.task_id = t.id
WHERE n.recipient_id = sqlc.arg('recipient_id')
  AND t.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]));

-- name: CountUnreadNotifications :one
SELECT COUNT(*)
FROM notifications n
JOIN tasks t ON n.task_id = t.id
WHERE n.recipient_id = sqlc.arg('recipient_id')
  AND t.deleted_at IS NULL
  AND n.read_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]));

-- name: MarkNotificationRead :exec
UPDATE notifications n
SET read_at = NOW()
WHERE n.id = sqlc.arg('id')
  AND n.recipient_id = sqlc.arg('recipient_id')
  AND n.read_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR n.task_id IN (SELECT ft.id FROM tasks ft WHERE ft.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[])));

-- name: MarkAllNotificationsRead :exec
UPDATE notifications n
SET read_at = NOW()
WHERE n.recipient_id = sqlc.arg('recipient_id')
  AND n.read_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR n.task_id IN (SELECT ft.id FROM tasks ft WHERE ft.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[])));

-- ==================== EMAIL DIGEST ====================

-- name: ClaimEmailNotifications :many
-- Claim unread notifications whose coalescing window has closed, for opted-in
-- recipients, marking them emailed. Atomic, so concurrent workers never double-send.
UPDATE notifications n
SET emailed_at = NOW()
FROM users r, tasks t, projects p, project_states s
WHERE n.emailed_at IS NULL
  AND n.created_at <= sqlc.arg('cutoff')
  AND n.read_at IS NULL
  AND r.id = n.recipient_id
  AND r.email_notifications
  AND t.id = n.task_id
  AND t.deleted_at IS NULL
  AND p.id = t.project_id
  AND s.id = t.state_id
RETURNING n.id, n.task_id, n.recipient_id, n.activity_type, n.comment_id, n.event_count, n.created_at, n.updated_at, n.via, n.mentioned,
          r.email AS recipient_email,
          COALESCE((SELECT a.first_name FROM users a WHERE a.id = n.actor_id), '')::text AS actor_first_name,
          COALESCE((SELECT a.last_name FROM users a WHERE a.id = n.actor_id), '')::text AS actor_last_name,
          t.task_number, t.title AS task_title,
          p.project_key, p.name AS project_name,
          s.name AS state_name, s.color AS state_color;

-- name: ListEmailActivity :many
-- The activity batched into one notification: other users' changes to the task
-- within the notification's lifetime, oldest first.
SELECT al.activity_type, al.field_name, al.old_value, al.new_value, al.via,
       COALESCE(u.first_name, '')::text AS first_name, COALESCE(u.last_name, '')::text AS last_name
FROM activity_log al
LEFT JOIN users u ON u.id = al.actor_id
WHERE al.task_id = sqlc.arg('task_id')
  AND al.actor_id IS DISTINCT FROM sqlc.arg('recipient_id')::uuid
  AND al.created_at >= sqlc.arg('since')
  AND al.created_at <= sqlc.arg('until')
ORDER BY al.created_at ASC
LIMIT 20;

-- name: SkipEmailNotifications :exec
-- Mark the remaining closed-window rows processed so they are never emailed later.
UPDATE notifications
SET emailed_at = NOW()
WHERE emailed_at IS NULL
  AND created_at <= sqlc.arg('cutoff');

-- name: GetUserEmailNotifications :one
SELECT email_notifications FROM users WHERE id = $1;

-- name: UpdateUserEmailNotifications :exec
UPDATE users
SET email_notifications = $2, updated_at = NOW()
WHERE id = $1;
