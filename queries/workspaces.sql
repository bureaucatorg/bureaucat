-- ==================== WORKSPACES ====================

-- name: CreateWorkspace :one
INSERT INTO workspaces (workspace_key, name, description, created_by)
VALUES ($1, $2, $3, $4)
RETURNING id, workspace_key, name, description, created_by, created_at, updated_at, deleted_at;

-- name: GetWorkspaceByID :one
SELECT id, workspace_key, name, description, created_by, created_at, updated_at, deleted_at
FROM workspaces
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetWorkspaceByKey :one
SELECT id, workspace_key, name, description, created_by, created_at, updated_at, deleted_at
FROM workspaces
WHERE workspace_key = $1 AND deleted_at IS NULL;

-- name: UpdateWorkspace :one
UPDATE workspaces
SET name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, workspace_key, name, description, created_by, created_at, updated_at, deleted_at;

-- name: SoftDeleteWorkspace :exec
UPDATE workspaces
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: WorkspaceKeyExists :one
SELECT EXISTS (
    SELECT 1 FROM workspaces
    WHERE workspace_key = $1 AND deleted_at IS NULL
) AS exists;

-- name: ListUserWorkspaces :many
SELECT w.id, w.workspace_key, w.name, w.description, w.created_by, w.created_at, w.updated_at, w.deleted_at, wm.role
FROM workspaces w
JOIN workspace_members wm ON w.id = wm.workspace_id
WHERE wm.user_id = $1 AND w.deleted_at IS NULL
ORDER BY w.name ASC
LIMIT $2 OFFSET $3;

-- name: CountUserWorkspaces :one
SELECT COUNT(*)
FROM workspaces w
JOIN workspace_members wm ON w.id = wm.workspace_id
WHERE wm.user_id = $1 AND w.deleted_at IS NULL;

-- name: ListUserWorkspacesFiltered :many
-- project_count counts only the projects the user can open.
SELECT w.id, w.workspace_key, w.name, w.description, w.created_by, w.created_at, w.updated_at, w.deleted_at, wm.role,
       (SELECT COUNT(*) FROM workspace_members c WHERE c.workspace_id = w.id)::bigint AS member_count,
       (SELECT COUNT(*) FROM projects p
        JOIN project_access pa ON pa.project_id = p.id AND pa.user_id = wm.user_id
        WHERE p.workspace_id = w.id AND p.deleted_at IS NULL)::bigint AS project_count
FROM workspaces w
JOIN workspace_members wm ON w.id = wm.workspace_id
WHERE wm.user_id = $1 AND w.deleted_at IS NULL
  AND (sqlc.narg('search')::text IS NULL OR w.name ILIKE '%' || sqlc.narg('search') || '%' OR w.workspace_key ILIKE '%' || sqlc.narg('search') || '%' OR w.description ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY w.name ASC
LIMIT $2 OFFSET $3;

-- name: CountUserWorkspacesFiltered :one
SELECT COUNT(*)
FROM workspaces w
JOIN workspace_members wm ON w.id = wm.workspace_id
WHERE wm.user_id = $1 AND w.deleted_at IS NULL
  AND (sqlc.narg('search')::text IS NULL OR w.name ILIKE '%' || sqlc.narg('search') || '%' OR w.workspace_key ILIKE '%' || sqlc.narg('search') || '%' OR w.description ILIKE '%' || sqlc.narg('search') || '%');

-- name: ListAllWorkspaces :many
SELECT w.id, w.workspace_key, w.name, w.description, w.created_by, w.created_at, w.updated_at, w.deleted_at, 'admin'::workspace_role AS role
FROM workspaces w
WHERE w.deleted_at IS NULL
ORDER BY w.name ASC
LIMIT $1 OFFSET $2;

-- name: CountAllWorkspaces :one
SELECT COUNT(*)
FROM workspaces w
WHERE w.deleted_at IS NULL;

-- name: ListAllWorkspacesFiltered :many
SELECT w.id, w.workspace_key, w.name, w.description, w.created_by, w.created_at, w.updated_at, w.deleted_at, 'admin'::workspace_role AS role,
       (SELECT COUNT(*) FROM workspace_members c WHERE c.workspace_id = w.id)::bigint AS member_count,
       (SELECT COUNT(*) FROM projects p WHERE p.workspace_id = w.id AND p.deleted_at IS NULL)::bigint AS project_count
FROM workspaces w
WHERE w.deleted_at IS NULL
  AND (sqlc.narg('search')::text IS NULL OR w.name ILIKE '%' || sqlc.narg('search') || '%' OR w.workspace_key ILIKE '%' || sqlc.narg('search') || '%' OR w.description ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY w.name ASC
LIMIT $1 OFFSET $2;

-- name: CountAllWorkspacesFiltered :one
SELECT COUNT(*)
FROM workspaces w
WHERE w.deleted_at IS NULL
  AND (sqlc.narg('search')::text IS NULL OR w.name ILIKE '%' || sqlc.narg('search') || '%' OR w.workspace_key ILIKE '%' || sqlc.narg('search') || '%' OR w.description ILIKE '%' || sqlc.narg('search') || '%');

-- ==================== WORKSPACE MEMBERS ====================

-- name: AddWorkspaceMember :one
INSERT INTO workspace_members (workspace_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING id, workspace_id, user_id, joined_at, role;

-- name: EnsureWorkspaceMember :exec
INSERT INTO workspace_members (workspace_id, user_id)
VALUES ($1, $2)
ON CONFLICT (workspace_id, user_id) DO NOTHING;

-- name: RemoveWorkspaceMember :execrows
-- Also drops the user's memberships in the workspace's projects (deleted ones
-- included), so project members always stay a subset of workspace members.
WITH dropped AS (
    DELETE FROM project_members pm
    USING projects p
    WHERE pm.project_id = p.id
      AND p.workspace_id = sqlc.arg('workspace_id')::uuid
      AND pm.user_id = sqlc.arg('user_id')::uuid
    RETURNING pm.id
)
DELETE FROM workspace_members wm
WHERE wm.workspace_id = sqlc.arg('workspace_id')::uuid
  AND wm.user_id = sqlc.arg('user_id')::uuid;

-- name: UpdateWorkspaceMemberRole :execrows
UPDATE workspace_members
SET role = $3
WHERE workspace_id = $1 AND user_id = $2;

-- name: GetWorkspaceMemberRole :one
SELECT wm.role
FROM workspace_members wm
JOIN workspaces w ON w.id = wm.workspace_id AND w.deleted_at IS NULL
WHERE wm.workspace_id = $1 AND wm.user_id = $2;

-- name: ListWorkspaceMemberProjects :many
-- Live projects in the workspace the user is a member of: what removing them
-- from the workspace would take away.
SELECT p.project_key, p.name, pm.role
FROM project_members pm
JOIN projects p ON p.id = pm.project_id
WHERE p.workspace_id = $1 AND pm.user_id = $2 AND p.deleted_at IS NULL
ORDER BY p.name ASC;

-- name: CountWorkspaceProjects :one
SELECT COUNT(*) FROM projects
WHERE workspace_id = $1 AND deleted_at IS NULL;

-- name: SearchWorkspaceMemberUsers :many
-- Workspace members matching the query: the pool a project admin can add from.
SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.user_type, u.avatar_url, u.created_at
FROM users u
JOIN workspace_members wm ON wm.user_id = u.id AND wm.workspace_id = sqlc.arg('workspace_id')
WHERE u.deactivated_at IS NULL
  AND (u.username ILIKE '%' || sqlc.arg('query')::text || '%'
    OR u.email ILIKE '%' || sqlc.arg('query')::text || '%'
    OR u.first_name ILIKE '%' || sqlc.arg('query')::text || '%'
    OR u.last_name ILIKE '%' || sqlc.arg('query')::text || '%'
    OR (u.first_name || ' ' || u.last_name) ILIKE '%' || sqlc.arg('query')::text || '%')
ORDER BY u.username ASC
LIMIT 20;

-- name: ListWorkspaceMembers :many
-- Admins first, then by name. A NULL page_size returns every match.
SELECT wm.id, wm.workspace_id, wm.user_id, wm.joined_at, wm.role,
       u.username, u.email, u.first_name, u.last_name, u.avatar_url,
       (u.deactivated_at IS NOT NULL)::boolean AS deactivated
FROM workspace_members wm
JOIN users u ON wm.user_id = u.id
WHERE wm.workspace_id = sqlc.arg('workspace_id')::uuid
  AND (sqlc.narg('search')::text IS NULL
    OR u.username ILIKE '%' || sqlc.narg('search') || '%'
    OR u.email ILIKE '%' || sqlc.narg('search') || '%'
    OR (u.first_name || ' ' || u.last_name) ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY wm.role DESC, u.first_name ASC, u.last_name ASC, u.username ASC
LIMIT sqlc.narg('page_size')::int OFFSET sqlc.arg('page_offset')::int;

-- name: CountWorkspaceMembers :one
SELECT COUNT(*)
FROM workspace_members wm
JOIN users u ON wm.user_id = u.id
WHERE wm.workspace_id = sqlc.arg('workspace_id')::uuid
  AND (sqlc.narg('search')::text IS NULL
    OR u.username ILIKE '%' || sqlc.narg('search') || '%'
    OR u.email ILIKE '%' || sqlc.narg('search') || '%'
    OR (u.first_name || ' ' || u.last_name) ILIKE '%' || sqlc.narg('search') || '%');

-- name: SearchUsersOutsideWorkspace :many
-- Active users matching the query who aren't in the workspace yet: the pool a workspace admin adds from.
SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.user_type, u.avatar_url, u.created_at
FROM users u
WHERE u.deactivated_at IS NULL
  AND NOT EXISTS (
    SELECT 1 FROM workspace_members wm
    WHERE wm.workspace_id = sqlc.arg('workspace_id')::uuid AND wm.user_id = u.id)
  AND (u.username ILIKE '%' || sqlc.arg('query')::text || '%'
    OR u.email ILIKE '%' || sqlc.arg('query')::text || '%'
    OR (u.first_name || ' ' || u.last_name) ILIKE '%' || sqlc.arg('query')::text || '%')
ORDER BY u.username ASC
LIMIT 20;

-- name: GetWorkspaceMember :one
SELECT wm.id, wm.workspace_id, wm.user_id, wm.joined_at, wm.role,
       u.username, u.email, u.first_name, u.last_name, u.avatar_url
FROM workspace_members wm
JOIN users u ON wm.user_id = u.id
WHERE wm.workspace_id = $1 AND wm.user_id = $2;

-- name: IsWorkspaceMember :one
SELECT EXISTS (
    SELECT 1 FROM workspace_members
    WHERE workspace_id = $1 AND user_id = $2
) AS is_member;
