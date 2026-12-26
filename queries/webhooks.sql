-- ==================== WEBHOOKS ====================

-- name: ListWebhooks :many
SELECT * FROM webhooks
WHERE workspace_id = $1
ORDER BY created_at ASC;

-- name: GetWebhook :one
SELECT * FROM webhooks WHERE id = $1;

-- name: CreateWebhook :one
INSERT INTO webhooks (workspace_id, name, url, events, project_scope, secret, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: UpdateWebhook :one
-- Turning a webhook back on clears why it was disabled and its failure streak.
UPDATE webhooks
SET name            = sqlc.arg('name'),
    url             = sqlc.arg('url'),
    events          = sqlc.arg('events'),
    project_scope   = sqlc.arg('project_scope'),
    disabled_reason = CASE WHEN sqlc.arg('enabled')::boolean THEN NULL ELSE disabled_reason END,
    failing_since   = CASE WHEN sqlc.arg('enabled')::boolean AND NOT enabled THEN NULL ELSE failing_since END,
    enabled         = sqlc.arg('enabled')::boolean,
    updated_at      = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: RotateWebhookSecret :one
-- The old secret keeps signing alongside the new one for 24 hours.
UPDATE webhooks
SET previous_secret            = secret,
    previous_secret_expires_at = NOW() + INTERVAL '24 hours',
    secret                     = sqlc.arg('secret'),
    updated_at                 = NOW()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteWebhook :exec
DELETE FROM webhooks WHERE id = $1;

-- name: ListWebhookProjectIDs :many
-- Only projects still in the webhook's workspace count.
SELECT wp.project_id
FROM webhook_projects wp
JOIN webhooks w ON w.id = wp.webhook_id
JOIN projects p ON p.id = wp.project_id AND p.workspace_id = w.workspace_id AND p.deleted_at IS NULL
WHERE wp.webhook_id = $1;

-- name: ClearWebhookProjects :exec
DELETE FROM webhook_projects WHERE webhook_id = $1;

-- name: AddWebhookProject :exec
INSERT INTO webhook_projects (webhook_id, project_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: MarkWebhookHealthy :exec
UPDATE webhooks SET failing_since = NULL WHERE id = $1 AND failing_since IS NOT NULL;

-- name: MarkWebhookFailing :one
-- Returns when the current failure streak started.
UPDATE webhooks
SET failing_since = COALESCE(failing_since, NOW())
WHERE id = $1
RETURNING failing_since;

-- name: DisableWebhook :exec
UPDATE webhooks
SET enabled = FALSE, disabled_reason = sqlc.arg('reason')::text, updated_at = NOW()
WHERE id = sqlc.arg('id') AND enabled;

-- ==================== WEBHOOK EVENTS ====================

-- name: TryLockWebhookOutbox :one
-- Only one instance folds the outbox at a time.
SELECT pg_try_advisory_xact_lock(hashtextextended('webhook_outbox', 0))::boolean AS locked;

-- name: ListReadyWebhookOutbox :many
-- Batches quiet for 2 seconds, so a request's activity is folded together.
SELECT o.activity_id, o.batch_id, o.project_id, o.from_project_id,
       al.task_id, al.activity_type, al.field_name, al.old_value, al.new_value, al.via, al.created_at,
       al.actor_id, COALESCE(u.username, '')::text AS actor_username,
       COALESCE(u.first_name, '')::text AS actor_first_name, COALESCE(u.last_name, '')::text AS actor_last_name
FROM webhook_outbox o
JOIN activity_log al ON al.id = o.activity_id
LEFT JOIN users u ON u.id = al.actor_id
WHERE o.batch_id IN (
    SELECT r.batch_id FROM webhook_outbox r
    GROUP BY r.batch_id
    HAVING MAX(r.created_at) < NOW() - INTERVAL '2 seconds'
    ORDER BY MIN(r.created_at)
    LIMIT 100
)
ORDER BY al.created_at ASC;

-- name: DeleteWebhookOutbox :exec
DELETE FROM webhook_outbox WHERE activity_id = ANY(sqlc.arg('activity_ids')::uuid[]);

-- name: GetWebhookTask :one
-- Includes soft-deleted tasks, which task.deleted still has to describe.
SELECT t.id, t.project_id, t.task_number, t.title, t.description, t.priority, t.estimate, t.start_date, t.due_date,
       t.created_at, t.updated_at, t.state_id,
       ps.name AS state_name, ps.state_type,
       pt.task_number AS parent_task_number, pp.project_key AS parent_project_key
FROM tasks t
JOIN project_states ps ON ps.id = t.state_id
LEFT JOIN tasks pt ON pt.id = t.parent_task_id
LEFT JOIN projects pp ON pp.id = pt.project_id
WHERE t.id = $1;

-- name: GetWebhookProject :one
SELECT id, project_key, name, workspace_id FROM projects WHERE id = $1;

-- name: GetWebhookCommentAuthor :one
-- Includes soft-deleted comments, which comment.deleted still has to describe.
SELECT u.id, u.username, u.first_name, u.last_name, c.created_at
FROM comments c
JOIN users u ON u.id = c.created_by
WHERE c.id = $1;

-- name: ListMatchingWebhookIDs :many
SELECT DISTINCT w.id
FROM webhooks w
JOIN projects p ON p.workspace_id = w.workspace_id
WHERE p.id = ANY(sqlc.arg('project_ids')::uuid[])
  AND w.enabled
  AND sqlc.arg('event_type')::text = ANY(w.events)
  AND (
    w.project_scope = 'all'
    OR (w.project_scope = 'only' AND EXISTS (
        SELECT 1 FROM webhook_projects wp WHERE wp.webhook_id = w.id AND wp.project_id = p.id))
    OR (w.project_scope = 'except' AND NOT EXISTS (
        SELECT 1 FROM webhook_projects wp WHERE wp.webhook_id = w.id AND wp.project_id = p.id))
  );

-- name: CreateWebhookEvent :one
INSERT INTO webhook_events (project_id, type, payload)
VALUES ($1, $2, $3)
RETURNING id;

-- name: CreateWebhookDeliveries :exec
INSERT INTO webhook_deliveries (webhook_id, event_id)
SELECT UNNEST(sqlc.arg('webhook_ids')::uuid[]), sqlc.arg('event_id')::uuid;

-- name: DeleteOldWebhookEvents :exec
DELETE FROM webhook_events WHERE created_at < NOW() - INTERVAL '7 days';

-- ==================== WEBHOOK DELIVERIES ====================

-- name: ClaimWebhookDeliveries :many
-- Takes a 2-minute lease, so a crash mid-send is retried. At most 5 per webhook per round,
-- so a slow endpoint can't starve the rest.
WITH due AS (
    SELECT d.id
    FROM webhooks w
    CROSS JOIN LATERAL (
        SELECT wd.id, wd.next_attempt_at
        FROM webhook_deliveries wd
        WHERE wd.webhook_id = w.id AND wd.status = 'pending' AND wd.next_attempt_at <= NOW()
        ORDER BY wd.next_attempt_at ASC
        LIMIT 5
        FOR UPDATE SKIP LOCKED
    ) d
    WHERE w.enabled
    ORDER BY d.next_attempt_at ASC
    LIMIT 50
)
UPDATE webhook_deliveries wd
SET attempts = wd.attempts + 1, next_attempt_at = NOW() + INTERVAL '2 minutes'
FROM due, webhooks w, webhook_events e
WHERE wd.id = due.id AND w.id = wd.webhook_id AND e.id = wd.event_id
RETURNING wd.id, wd.webhook_id, wd.event_id, wd.attempts, w.url, w.secret, w.previous_secret, w.previous_secret_expires_at, e.payload;

-- name: FinishWebhookDelivery :exec
-- Records an attempt. A pending status is retried at next_attempt_at.
UPDATE webhook_deliveries
SET status           = sqlc.arg('status'),
    next_attempt_at  = sqlc.arg('next_attempt_at'),
    last_status_code = sqlc.narg('last_status_code'),
    last_error       = sqlc.narg('last_error'),
    last_duration_ms = sqlc.narg('last_duration_ms')
WHERE id = sqlc.arg('id');

-- name: FailPendingWebhookDeliveries :exec
UPDATE webhook_deliveries
SET status = 'failed', last_error = sqlc.arg('reason')::text
WHERE webhook_id = sqlc.arg('webhook_id') AND status = 'pending';

-- name: RedeliverWebhookDelivery :execrows
UPDATE webhook_deliveries
SET status = 'pending', attempts = 0, next_attempt_at = NOW()
WHERE id = sqlc.arg('id') AND webhook_id = sqlc.arg('webhook_id') AND status <> 'pending';

-- name: ListWebhookDeliveries :many
SELECT d.id, d.event_id, d.status, d.attempts, d.next_attempt_at, d.last_status_code, d.last_error, d.last_duration_ms, d.created_at,
       e.type AS event_type, COALESCE(e.payload::jsonb #>> '{data,task,key}', '')::text AS task_key
FROM webhook_deliveries d
JOIN webhook_events e ON e.id = d.event_id
WHERE d.webhook_id = sqlc.arg('webhook_id')
ORDER BY d.created_at DESC, d.id
LIMIT sqlc.arg('row_limit') OFFSET sqlc.arg('row_offset');

-- name: CountWebhookDeliveries :one
SELECT COUNT(*) FROM webhook_deliveries WHERE webhook_id = $1;
