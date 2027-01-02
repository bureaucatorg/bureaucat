-- ==================== SHARED TEMPLATE FIELDS ====================

-- name: ListSharedFields :many
SELECT sf.id, sf.workspace_id, sf.definition, sf.created_at, sf.updated_at,
       (SELECT COUNT(*) FROM task_templates t
        JOIN projects p ON p.id = t.project_id
        WHERE p.workspace_id = sf.workspace_id AND p.deleted_at IS NULL
          AND t.fields @> jsonb_build_array(jsonb_build_object('shared_field_id', sf.id::text)))::bigint AS template_count
FROM workspace_shared_fields sf
WHERE sf.workspace_id = $1
ORDER BY LOWER(sf.definition->>'label') ASC;

-- name: CreateSharedField :one
INSERT INTO workspace_shared_fields (workspace_id, definition)
VALUES ($1, $2)
RETURNING *;

-- name: LockSharedField :one
SELECT * FROM workspace_shared_fields
WHERE id = $1 AND workspace_id = $2
FOR UPDATE;

-- name: UpdateSharedField :one
UPDATE workspace_shared_fields
SET definition = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteSharedField :exec
DELETE FROM workspace_shared_fields WHERE id = $1;

-- name: HoldProjectWorkspace :one
-- Keeps the project in its workspace until the transaction ends.
SELECT workspace_id FROM projects WHERE id = $1 FOR SHARE;

-- name: HoldSharedFields :many
-- Keeps the definitions unchanged until the transaction ends.
SELECT * FROM workspace_shared_fields
WHERE workspace_id = sqlc.arg('workspace_id')::uuid AND id = ANY(sqlc.arg('ids')::uuid[])
ORDER BY id
FOR SHARE;

-- name: LockTemplatesWithSharedField :many
SELECT t.id, t.name, t.fields, p.project_key, (p.deleted_at IS NOT NULL)::boolean AS project_deleted
FROM task_templates t
JOIN projects p ON p.id = t.project_id
WHERE t.fields @> jsonb_build_array(jsonb_build_object('shared_field_id', sqlc.arg('shared_field_id')::text))
ORDER BY t.id
FOR UPDATE OF t;

-- name: LockProjectTemplates :many
SELECT * FROM task_templates WHERE project_id = $1 ORDER BY id FOR UPDATE;

-- name: SetTaskTemplateFields :exec
UPDATE task_templates SET fields = $2, updated_at = NOW() WHERE id = $1;
