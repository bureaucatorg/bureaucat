-- name: CreatePersonalAccessToken :one
INSERT INTO personal_access_tokens (user_id, name, token_hash, expires_at, permissions, project_access)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, user_id, name, token_hash, expires_at, last_used_at, created_at, permissions, project_access;

-- name: DeletePersonalAccessToken :exec
DELETE FROM personal_access_tokens
WHERE id = $1 AND user_id = $2;

-- name: GetPersonalAccessTokenByHash :one
SELECT pat.id, pat.user_id, pat.expires_at, pat.last_used_at, pat.created_at,
       pat.permissions, pat.project_access,
       COALESCE((SELECT array_agg(tp.project_id) FROM personal_access_token_projects tp WHERE tp.token_id = pat.id), '{}')::uuid[] AS project_ids,
       u.username, u.user_type
FROM personal_access_tokens pat
JOIN users u ON pat.user_id = u.id
WHERE pat.token_hash = $1
  AND (pat.expires_at IS NULL OR pat.expires_at > NOW())
  AND u.deactivated_at IS NULL;

-- name: ListPersonalAccessTokensByUser :many
SELECT id, name, expires_at, last_used_at, created_at, permissions, project_access
FROM personal_access_tokens
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: ListPersonalAccessTokenProjectsByUser :many
SELECT tp.token_id, p.id AS project_id, p.project_key, p.name
FROM personal_access_token_projects tp
JOIN personal_access_tokens pat ON pat.id = tp.token_id
JOIN projects p ON p.id = tp.project_id
WHERE pat.user_id = $1
ORDER BY p.project_key ASC;

-- name: UpdatePersonalAccessTokenLastUsed :exec
UPDATE personal_access_tokens
SET last_used_at = NOW()
WHERE id = $1;

-- name: UpdatePersonalAccessTokenGrant :one
UPDATE personal_access_tokens
SET permissions = $3, project_access = $4
WHERE id = $1 AND user_id = $2
RETURNING id, user_id, name, expires_at, last_used_at, created_at, permissions, project_access;

-- name: DeletePersonalAccessTokenProjects :exec
DELETE FROM personal_access_token_projects
WHERE token_id = $1;

-- name: AddPersonalAccessTokenProjects :exec
INSERT INTO personal_access_token_projects (token_id, project_id)
SELECT sqlc.arg('token_id')::uuid, unnest(sqlc.arg('project_ids')::uuid[])
ON CONFLICT DO NOTHING;

-- name: CountGrantableProjects :one
-- Projects a token may be limited to: live ones the user belongs to (any live one for admins).
SELECT COUNT(*)
FROM projects p
WHERE p.id = ANY(sqlc.arg('project_ids')::uuid[])
  AND p.deleted_at IS NULL
  AND (sqlc.arg('is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_members pm WHERE pm.project_id = p.id AND pm.user_id = sqlc.arg('user_id')::uuid));

-- name: CapPersonalAccessTokenExpiry :execrows
UPDATE personal_access_tokens
SET expires_at = NOW() + make_interval(days => sqlc.arg('max_days')::int)
WHERE expires_at IS NULL OR expires_at > NOW() + make_interval(days => sqlc.arg('max_days')::int);
