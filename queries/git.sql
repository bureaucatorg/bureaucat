-- ==================== GIT CONNECTIONS ====================

-- name: ListGitConnections :many
SELECT * FROM git_connections
WHERE workspace_id = $1
ORDER BY created_at ASC;

-- name: GetGitConnection :one
SELECT * FROM git_connections WHERE id = $1;

-- name: CreateGitConnection :one
INSERT INTO git_connections (workspace_id, provider, name, secret, project_scope, created_by)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpdateGitConnection :one
UPDATE git_connections
SET name = $2, project_scope = $3, signing_token = $4, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: RotateGitConnectionSecret :one
UPDATE git_connections
SET secret = $2, updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteGitConnection :exec
DELETE FROM git_connections WHERE id = $1;

-- name: TouchGitConnectionDelivery :exec
UPDATE git_connections SET last_delivery_at = NOW() WHERE id = $1;

-- name: ListGitConnectionProjectIDs :many
-- Only projects still in the connection's workspace count.
SELECT gcp.project_id
FROM git_connection_projects gcp
JOIN git_connections gc ON gc.id = gcp.connection_id
JOIN projects p ON p.id = gcp.project_id AND p.workspace_id = gc.workspace_id AND p.deleted_at IS NULL
WHERE gcp.connection_id = $1;

-- name: ClearGitConnectionProjects :exec
DELETE FROM git_connection_projects WHERE connection_id = $1;

-- name: AddGitConnectionProject :exec
INSERT INTO git_connection_projects (connection_id, project_id)
VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: FilterWorkspaceProjectIDs :many
SELECT id FROM projects
WHERE workspace_id = sqlc.arg('workspace_id')
  AND deleted_at IS NULL
  AND id = ANY(sqlc.arg('ids')::uuid[]);

-- name: AddGitConnectionError :exec
INSERT INTO git_connection_errors (connection_id, event, message)
VALUES ($1, $2, $3);

-- name: TrimGitConnectionErrors :exec
DELETE FROM git_connection_errors d
WHERE d.connection_id = sqlc.arg('connection_id')
  AND d.id NOT IN (
    SELECT e.id FROM git_connection_errors e
    WHERE e.connection_id = sqlc.arg('connection_id')
    ORDER BY e.created_at DESC
    LIMIT 20
  );

-- name: ListGitConnectionErrors :many
SELECT id, event, message, created_at
FROM git_connection_errors
WHERE connection_id = $1
ORDER BY created_at DESC
LIMIT 20;

-- ==================== PULL REQUESTS ====================

-- name: LockGitPullRequestSlot :exec
-- Serializes deliveries for one PR so concurrent webhooks can't double-link.
SELECT pg_advisory_xact_lock(hashtextextended('git_pr:' || sqlc.arg('connection_id')::uuid::text || ':' || sqlc.arg('repo_id')::text || ':' || sqlc.arg('number')::int::text, 0));

-- name: AdoptOrphanPullRequest :exec
-- A PR left behind by a deleted connection is taken over by the connection now delivering it,
-- keeping its row and task links.
UPDATE git_pull_requests
SET connection_id = sqlc.arg('connection_id')::uuid, updated_at = NOW()
WHERE id = (
    SELECT o.id FROM git_pull_requests o
    WHERE o.connection_id IS NULL
      AND o.workspace_id = sqlc.arg('workspace_id')::uuid
      AND o.url = sqlc.arg('url')::text
    ORDER BY o.forge_updated_at DESC
    LIMIT 1
  )
  AND NOT EXISTS (
    SELECT 1 FROM git_pull_requests x
    WHERE x.connection_id = sqlc.arg('connection_id')::uuid
      AND x.repo_id = sqlc.arg('repo_id')::text
      AND x.number = sqlc.arg('number')::int
  );

-- name: GetGitPullRequest :one
SELECT * FROM git_pull_requests
WHERE connection_id = sqlc.arg('connection_id')::uuid
  AND repo_id = sqlc.arg('repo_id')
  AND number = sqlc.arg('number');

-- name: UpsertGitPullRequest :one
-- An older delivery (forge_updated_at behind the stored one) changes nothing and returns no row.
INSERT INTO git_pull_requests (connection_id, workspace_id, provider, repo_id, repo_name, number, title, url, source_branch, target_branch, state, author, forge_updated_at)
VALUES (sqlc.arg('connection_id')::uuid, sqlc.arg('workspace_id'), sqlc.arg('provider'), sqlc.arg('repo_id'), sqlc.arg('repo_name'), sqlc.arg('number'), sqlc.arg('title'),
        sqlc.arg('url'), sqlc.arg('source_branch'), sqlc.arg('target_branch'), sqlc.arg('state'), sqlc.arg('author'), sqlc.arg('forge_updated_at'))
ON CONFLICT (connection_id, repo_id, number) DO UPDATE
SET repo_name        = EXCLUDED.repo_name,
    title            = EXCLUDED.title,
    url              = EXCLUDED.url,
    source_branch    = EXCLUDED.source_branch,
    target_branch    = EXCLUDED.target_branch,
    state            = EXCLUDED.state,
    author           = CASE WHEN EXCLUDED.author = '' THEN git_pull_requests.author ELSE EXCLUDED.author END,
    forge_updated_at = EXCLUDED.forge_updated_at,
    updated_at       = NOW()
WHERE git_pull_requests.forge_updated_at <= EXCLUDED.forge_updated_at
RETURNING *;

-- name: ResolveGitTaskRefs :many
-- Tasks named by "KEY-NUM" refs in projects the connection covers.
SELECT t.id, t.project_id, p.project_key, t.task_number
FROM tasks t
JOIN projects p ON p.id = t.project_id
JOIN git_connections gc ON gc.id = sqlc.arg('connection_id')::uuid AND gc.workspace_id = p.workspace_id
WHERE p.project_key = ANY(sqlc.arg('keys')::text[])
  AND t.task_number = ANY(sqlc.arg('numbers')::int[])
  AND (p.project_key || '-' || t.task_number::text) = ANY(sqlc.arg('refs')::text[])
  AND p.deleted_at IS NULL
  AND t.deleted_at IS NULL
  AND (
    gc.project_scope = 'all'
    OR (gc.project_scope = 'only' AND EXISTS (
      SELECT 1 FROM git_connection_projects gcp WHERE gcp.connection_id = gc.id AND gcp.project_id = p.id))
    OR (gc.project_scope = 'except' AND NOT EXISTS (
      SELECT 1 FROM git_connection_projects gcp WHERE gcp.connection_id = gc.id AND gcp.project_id = p.id))
  );

-- name: ListPullRequestTaskLinks :many
SELECT task_id, ref_key, unlinked_at FROM task_pull_requests WHERE pull_request_id = $1;

-- name: UpsertTaskPullRequest :one
-- Returns whether the link is active. A PR unlinked by hand stays unlinked when another connection delivers the same URL.
INSERT INTO task_pull_requests (task_id, pull_request_id, ref_key, unlinked_at)
VALUES (
  sqlc.arg('task_id'), sqlc.arg('pull_request_id'), sqlc.arg('ref_key'),
  (
    SELECT o.unlinked_at
    FROM task_pull_requests o
    JOIN git_pull_requests opr ON opr.id = o.pull_request_id
    WHERE o.task_id = sqlc.arg('task_id')
      AND o.unlinked_at IS NOT NULL
      AND opr.url = (SELECT npr.url FROM git_pull_requests npr WHERE npr.id = sqlc.arg('pull_request_id'))
    LIMIT 1
  )
)
ON CONFLICT (task_id, pull_request_id) DO UPDATE SET ref_key = EXCLUDED.ref_key
RETURNING (unlinked_at IS NULL)::boolean AS active;

-- name: GetTaskPullRequest :one
SELECT pr.*
FROM git_pull_requests pr
JOIN task_pull_requests tpr ON tpr.pull_request_id = pr.id
WHERE tpr.task_id = sqlc.arg('task_id') AND pr.id = sqlc.arg('pull_request_id');

-- name: UnlinkTaskPullRequestByURL :execrows
-- By URL, so duplicate rows of one PR (see ListTaskPullRequests) are unlinked together.
UPDATE task_pull_requests tpr
SET unlinked_at = NOW()
FROM git_pull_requests pr
WHERE pr.id = tpr.pull_request_id
  AND tpr.task_id = sqlc.arg('task_id')
  AND pr.url = sqlc.arg('url')
  AND tpr.unlinked_at IS NULL;

-- name: RestoreTaskPullRequestByURL :execrows
UPDATE task_pull_requests tpr
SET unlinked_at = NULL
FROM git_pull_requests pr
WHERE pr.id = tpr.pull_request_id
  AND tpr.task_id = sqlc.arg('task_id')
  AND pr.url = sqlc.arg('url')
  AND tpr.unlinked_at IS NOT NULL;

-- name: RemoveTaskPullRequest :exec
DELETE FROM task_pull_requests WHERE task_id = $1 AND pull_request_id = $2;

-- name: ListTaskPullRequests :many
-- One row per PR URL, in case two connections (or a deleted one) delivered the same PR.
SELECT DISTINCT ON (pr.url)
       pr.id, pr.repo_name, pr.number, pr.title, pr.url, pr.source_branch, pr.target_branch,
       pr.state, pr.author, pr.forge_updated_at, pr.provider, tpr.created_at AS linked_at, tpr.unlinked_at
FROM task_pull_requests tpr
JOIN git_pull_requests pr ON pr.id = tpr.pull_request_id
WHERE tpr.task_id = $1
ORDER BY pr.url, pr.forge_updated_at DESC;

-- name: ListTaskPullRequestStates :many
-- The freshest state per PR URL, so a stale duplicate row can't hold back auto-close.
SELECT DISTINCT ON (pr.url) pr.state
FROM task_pull_requests tpr
JOIN git_pull_requests pr ON pr.id = tpr.pull_request_id
WHERE tpr.task_id = $1 AND tpr.unlinked_at IS NULL
ORDER BY pr.url, pr.forge_updated_at DESC;

-- name: ListPullRequestsByURLs :many
SELECT DISTINCT ON (pr.url) pr.url, pr.state, pr.repo_name, pr.number, pr.provider
FROM git_pull_requests pr
WHERE pr.workspace_id = sqlc.arg('workspace_id')
  AND pr.url = ANY(sqlc.arg('urls')::text[])
ORDER BY pr.url, pr.forge_updated_at DESC;

-- ==================== TASK LINKS ====================

-- name: ListTaskLinks :many
SELECT * FROM task_links WHERE task_id = $1 ORDER BY created_at ASC;

-- name: CountTaskLinks :one
SELECT COUNT(*) FROM task_links WHERE task_id = $1;

-- name: CreateTaskLink :one
INSERT INTO task_links (task_id, url, title, created_by)
VALUES ($1, $2, $3, $4)
ON CONFLICT (task_id, url) DO NOTHING
RETURNING *;

-- name: GetTaskLink :one
SELECT * FROM task_links WHERE id = $1 AND task_id = $2;

-- name: DeleteTaskLink :exec
DELETE FROM task_links WHERE id = $1 AND task_id = $2;

-- ==================== PROJECT GIT SETTINGS ====================

-- name: GetProjectGitSettings :one
SELECT * FROM project_git_settings WHERE project_id = $1;

-- name: UpsertProjectGitSettings :one
INSERT INTO project_git_settings (project_id, auto_close, close_state_id)
VALUES ($1, $2, $3)
ON CONFLICT (project_id) DO UPDATE
SET auto_close = EXCLUDED.auto_close, close_state_id = EXCLUDED.close_state_id, updated_at = NOW()
RETURNING *;

-- name: AddGitAutoCloseError :exec
INSERT INTO git_auto_close_errors (project_id, task_id, message)
VALUES ($1, $2, $3);

-- name: TrimGitAutoCloseErrors :exec
DELETE FROM git_auto_close_errors d
WHERE d.project_id = sqlc.arg('project_id')
  AND d.id NOT IN (
    SELECT e.id FROM git_auto_close_errors e
    WHERE e.project_id = sqlc.arg('project_id')
    ORDER BY e.created_at DESC
    LIMIT 20
  );

-- name: ListGitAutoCloseErrors :many
SELECT e.id, e.message, e.created_at, t.task_number, p.project_key, t.title AS task_title
FROM git_auto_close_errors e
LEFT JOIN tasks t ON t.id = e.task_id AND t.deleted_at IS NULL
LEFT JOIN projects p ON p.id = t.project_id
WHERE e.project_id = $1
ORDER BY e.created_at DESC
LIMIT 20;

-- name: ProjectHasGitConnection :one
-- Whether any connection in the project's workspace covers the project.
SELECT EXISTS (
  SELECT 1
  FROM git_connections gc
  JOIN projects p ON p.id = sqlc.arg('project_id')::uuid AND p.workspace_id = gc.workspace_id
  WHERE gc.project_scope = 'all'
     OR (gc.project_scope = 'only' AND EXISTS (
       SELECT 1 FROM git_connection_projects gcp WHERE gcp.connection_id = gc.id AND gcp.project_id = p.id))
     OR (gc.project_scope = 'except' AND NOT EXISTS (
       SELECT 1 FROM git_connection_projects gcp WHERE gcp.connection_id = gc.id AND gcp.project_id = p.id))
)::boolean;
