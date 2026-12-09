-- name: CreateUpload :one
INSERT INTO uploads (filename, stored_name, mime_type, size_bytes, uploaded_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, filename, stored_name, mime_type, size_bytes, uploaded_by, created_at;

-- name: GetUploadByID :one
SELECT id, filename, stored_name, mime_type, size_bytes, uploaded_by, created_at
FROM uploads
WHERE id = $1;

-- name: DeleteUpload :exec
DELETE FROM uploads WHERE id = $1;

-- name: ListUploadsByUser :many
SELECT id, filename, stored_name, mime_type, size_bytes, uploaded_by, created_at
FROM uploads
WHERE uploaded_by = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UploadVisibleInProjects :one
-- Whether a project-limited token may read an upload: its own, or attached, embedded or used as an icon/cover in one of the projects.
SELECT EXISTS (SELECT 1 FROM uploads u WHERE u.id = sqlc.arg('upload_id')::uuid AND u.uploaded_by = sqlc.arg('user_id')::uuid)
    OR EXISTS (
        SELECT 1 FROM attachments a
        JOIN tasks t ON a.entity_type = 'task' AND a.entity_id = t.id
        WHERE a.upload_id = sqlc.arg('upload_id')::uuid AND t.project_id = ANY(sqlc.arg('project_ids')::uuid[]))
    OR EXISTS (
        SELECT 1 FROM attachments a
        JOIN comments cm ON a.entity_type = 'comment' AND a.entity_id = cm.id
        JOIN tasks t ON cm.task_id = t.id
        WHERE a.upload_id = sqlc.arg('upload_id')::uuid AND t.project_id = ANY(sqlc.arg('project_ids')::uuid[]))
    OR EXISTS (
        SELECT 1 FROM projects p
        WHERE p.id = ANY(sqlc.arg('project_ids')::uuid[])
          AND (p.icon_id = sqlc.arg('upload_id')::uuid OR p.cover_id = sqlc.arg('upload_id')::uuid))
    OR EXISTS (
        SELECT 1 FROM tasks t
        WHERE t.project_id = ANY(sqlc.arg('project_ids')::uuid[])
          AND t.description LIKE '%/api/v1/uploads/' || sqlc.arg('upload_id')::uuid::text || '%')
    OR EXISTS (
        SELECT 1 FROM comments cm
        JOIN tasks t ON cm.task_id = t.id
        WHERE t.project_id = ANY(sqlc.arg('project_ids')::uuid[])
          AND cm.content LIKE '%/api/v1/uploads/' || sqlc.arg('upload_id')::uuid::text || '%')
    OR EXISTS (
        SELECT 1 FROM pages pg
        WHERE pg.project_id = ANY(sqlc.arg('project_ids')::uuid[])
          AND pg.content LIKE '%/api/v1/uploads/' || sqlc.arg('upload_id')::uuid::text || '%');
