-- ==================== PROJECTS ====================

-- name: CreateProject :one
INSERT INTO projects (project_key, name, description, icon_id, cover_id, created_by, workspace_id, is_private)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, project_key, name, description, icon_id, cover_id, created_by, created_at, updated_at, deleted_at, disabled, workspace_id, require_template, is_private;

-- name: GetProjectByID :one
SELECT id, project_key, name, description, icon_id, cover_id, created_by, created_at, updated_at, deleted_at, disabled, workspace_id, require_template, is_private
FROM projects
WHERE id = $1 AND deleted_at IS NULL;

-- name: GetProjectByKey :one
SELECT id, project_key, name, description, icon_id, cover_id, created_by, created_at, updated_at, deleted_at, disabled, workspace_id, require_template, is_private
FROM projects
WHERE project_key = $1 AND deleted_at IS NULL;

-- name: SetProjectDisabled :one
UPDATE projects
SET disabled = sqlc.arg('disabled'), updated_at = NOW()
WHERE id = sqlc.arg('id') AND deleted_at IS NULL
RETURNING id, project_key, name, description, icon_id, cover_id, created_by, created_at, updated_at, deleted_at, disabled, workspace_id, require_template, is_private;

-- name: UpdateProject :one
UPDATE projects
SET name = COALESCE(sqlc.narg('name'), name),
    description = COALESCE(sqlc.narg('description'), description),
    icon_id = COALESCE(sqlc.narg('icon_id'), icon_id),
    cover_id = COALESCE(sqlc.narg('cover_id'), cover_id),
    require_template = COALESCE(sqlc.narg('require_template'), require_template),
    is_private = COALESCE(sqlc.narg('is_private'), is_private),
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, project_key, name, description, icon_id, cover_id, created_by, created_at, updated_at, deleted_at, disabled, workspace_id, require_template, is_private;

-- name: ListProjectMembersMissingFromWorkspace :many
-- Project members who are NOT members of the given workspace. Used to preview
-- who would lose visibility of the project when it moves to that workspace.
SELECT u.id, u.username, u.email, u.first_name, u.last_name, u.avatar_url
FROM project_members pm
JOIN users u ON pm.user_id = u.id
WHERE pm.project_id = $1
  AND NOT EXISTS (
    SELECT 1 FROM workspace_members wm
    WHERE wm.workspace_id = $2 AND wm.user_id = pm.user_id
  )
ORDER BY u.first_name ASC, u.last_name ASC;

-- name: MoveProjectToWorkspace :one
-- Members missing from the destination workspace are added to it if add_members, else dropped
-- from the project. Blocker and subtask links that would span workspaces are dropped.
WITH added AS (
    INSERT INTO workspace_members (workspace_id, user_id)
    SELECT sqlc.arg('workspace_id')::uuid, pm.user_id
    FROM project_members pm
    WHERE pm.project_id = sqlc.arg('project_id')::uuid AND sqlc.arg('add_members')::boolean
    ON CONFLICT (workspace_id, user_id) DO NOTHING
    RETURNING workspace_members.id
), dropped AS (
    DELETE FROM project_members pm
    WHERE pm.project_id = sqlc.arg('project_id')::uuid
      AND NOT sqlc.arg('add_members')::boolean
      AND NOT EXISTS (
        SELECT 1 FROM workspace_members wm
        WHERE wm.workspace_id = sqlc.arg('workspace_id')::uuid AND wm.user_id = pm.user_id
      )
    RETURNING pm.id
), unlinked AS (
    DELETE FROM task_blockers tb
    WHERE EXISTS (
        SELECT 1
        FROM tasks bt
        JOIN projects bp ON bp.id = bt.project_id
        JOIN tasks kt ON kt.id = tb.blocker_task_id
        JOIN projects kp ON kp.id = kt.project_id
        WHERE bt.id = tb.task_id
          AND ((bp.id = sqlc.arg('project_id')::uuid AND kp.id <> bp.id AND kp.workspace_id <> sqlc.arg('workspace_id')::uuid)
            OR (kp.id = sqlc.arg('project_id')::uuid AND bp.id <> kp.id AND bp.workspace_id <> sqlc.arg('workspace_id')::uuid))
    )
    RETURNING tb.task_id
), detached AS (
    UPDATE tasks c
    SET parent_task_id = NULL, updated_at = NOW()
    FROM tasks par, projects cp, projects parp
    WHERE par.id = c.parent_task_id AND cp.id = c.project_id AND parp.id = par.project_id
      AND ((cp.id = sqlc.arg('project_id')::uuid AND parp.id <> cp.id AND parp.workspace_id <> sqlc.arg('workspace_id')::uuid)
        OR (parp.id = sqlc.arg('project_id')::uuid AND cp.id <> parp.id AND cp.workspace_id <> sqlc.arg('workspace_id')::uuid))
    RETURNING c.id
)
UPDATE projects mp
SET workspace_id = sqlc.arg('workspace_id')::uuid, updated_at = NOW()
WHERE mp.id = sqlc.arg('project_id')::uuid AND mp.deleted_at IS NULL
RETURNING mp.id, mp.project_key, mp.name, mp.description, mp.icon_id, mp.cover_id, mp.created_by, mp.created_at, mp.updated_at, mp.deleted_at, mp.disabled, mp.workspace_id, mp.require_template, mp.is_private;

-- name: GetEffectiveProjectRole :one
-- The user's role in a project behind the workspace boundary (see the project_access view).
SELECT pa.role::project_role AS role
FROM project_access pa
WHERE pa.project_id = sqlc.arg('project_id')::uuid AND pa.user_id = sqlc.arg('user_id')::uuid;

-- name: SoftDeleteProject :exec
-- Also detaches subtasks whose parent is on the other side of the project's boundary.
WITH detached AS (
    UPDATE tasks c
    SET parent_task_id = NULL, updated_at = NOW()
    FROM tasks par
    WHERE par.id = c.parent_task_id AND par.project_id <> c.project_id
      AND (c.project_id = sqlc.arg('id')::uuid OR par.project_id = sqlc.arg('id')::uuid)
    RETURNING c.id
)
UPDATE projects dp
SET deleted_at = NOW(), updated_at = NOW()
WHERE dp.id = sqlc.arg('id')::uuid AND dp.deleted_at IS NULL;

-- name: RestoreProject :exec
UPDATE projects
SET deleted_at = NULL, updated_at = NOW()
WHERE id = $1 AND deleted_at IS NOT NULL;

-- name: ListDeletedProjects :many
SELECT p.id, p.project_key, p.name, p.description, p.created_by, p.created_at, p.updated_at, p.deleted_at, p.workspace_id,
       w.name AS workspace_name,
       u.first_name AS creator_first_name, u.last_name AS creator_last_name, u.username AS creator_username
FROM projects p
JOIN workspaces w ON w.id = p.workspace_id
JOIN users u ON u.id = p.created_by
WHERE p.deleted_at IS NOT NULL
ORDER BY p.deleted_at DESC
LIMIT $1 OFFSET $2;

-- name: CountDeletedProjects :one
SELECT COUNT(*) FROM projects WHERE deleted_at IS NOT NULL;

-- name: ListUserProjects :many
SELECT p.id, p.project_key, p.name, p.description, p.icon_id, p.cover_id, p.created_by, p.created_at, p.updated_at, p.deleted_at, p.workspace_id, pm.role
FROM projects p
JOIN project_members pm ON p.id = pm.project_id
WHERE pm.user_id = $1 AND p.deleted_at IS NULL
ORDER BY p.name ASC
LIMIT $2 OFFSET $3;

-- name: CountUserProjects :one
SELECT COUNT(*)
FROM projects p
JOIN project_members pm ON p.id = pm.project_id
WHERE pm.user_id = $1 AND p.deleted_at IS NULL;

-- name: ListAllProjects :many
SELECT p.id, p.project_key, p.name, p.description, p.icon_id, p.cover_id, p.created_by, p.created_at, p.updated_at, p.deleted_at, p.workspace_id, 'admin' AS role
FROM projects p
WHERE p.deleted_at IS NULL
ORDER BY p.name ASC
LIMIT $1 OFFSET $2;

-- name: CountAllProjects :one
SELECT COUNT(*)
FROM projects p
WHERE p.deleted_at IS NULL;

-- name: ListUserProjectsFiltered :many
SELECT p.id, p.project_key, p.name, p.description, p.icon_id, p.cover_id, p.created_by, p.created_at, p.updated_at, p.deleted_at, p.workspace_id, p.require_template, p.is_private,
       pa.role::project_role AS role
FROM projects p
JOIN project_access pa ON pa.project_id = p.id AND pa.user_id = $1
WHERE p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR p.id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.narg('workspace_id')::uuid IS NULL OR p.workspace_id = sqlc.narg('workspace_id'))
  AND (sqlc.narg('search')::text IS NULL OR p.name ILIKE '%' || sqlc.narg('search') || '%' OR p.project_key ILIKE '%' || sqlc.narg('search') || '%' OR p.description ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY p.name ASC
LIMIT $2 OFFSET $3;

-- name: CountUserProjectsFiltered :one
SELECT COUNT(*)
FROM projects p
JOIN project_access pa ON pa.project_id = p.id AND pa.user_id = $1
WHERE p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR p.id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.narg('workspace_id')::uuid IS NULL OR p.workspace_id = sqlc.narg('workspace_id'))
  AND (sqlc.narg('search')::text IS NULL OR p.name ILIKE '%' || sqlc.narg('search') || '%' OR p.project_key ILIKE '%' || sqlc.narg('search') || '%' OR p.description ILIKE '%' || sqlc.narg('search') || '%');

-- name: ListAllProjectsFiltered :many
SELECT p.id, p.project_key, p.name, p.description, p.icon_id, p.cover_id, p.created_by, p.created_at, p.updated_at, p.deleted_at, p.workspace_id, p.require_template, p.is_private, 'admin' AS role
FROM projects p
WHERE p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR p.id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.narg('workspace_id')::uuid IS NULL OR p.workspace_id = sqlc.narg('workspace_id'))
  AND (sqlc.narg('search')::text IS NULL OR p.name ILIKE '%' || sqlc.narg('search') || '%' OR p.project_key ILIKE '%' || sqlc.narg('search') || '%' OR p.description ILIKE '%' || sqlc.narg('search') || '%')
ORDER BY p.name ASC
LIMIT $1 OFFSET $2;

-- name: CountAllProjectsFiltered :one
SELECT COUNT(*)
FROM projects p
WHERE p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR p.id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.narg('workspace_id')::uuid IS NULL OR p.workspace_id = sqlc.narg('workspace_id'))
  AND (sqlc.narg('search')::text IS NULL OR p.name ILIKE '%' || sqlc.narg('search') || '%' OR p.project_key ILIKE '%' || sqlc.narg('search') || '%' OR p.description ILIKE '%' || sqlc.narg('search') || '%');

-- name: ProjectKeyExists :one
SELECT EXISTS (
    SELECT 1 FROM projects
    WHERE project_key = $1 AND deleted_at IS NULL
) AS exists;

-- ==================== PROJECT MEMBERS ====================

-- name: AddProjectMember :one
INSERT INTO project_members (project_id, user_id, role)
VALUES ($1, $2, $3)
RETURNING id, project_id, user_id, role, joined_at;

-- name: GetProjectMember :one
SELECT pm.id, pm.project_id, pm.user_id, pm.role, pm.joined_at,
       u.username, u.email, u.first_name, u.last_name, u.avatar_url
FROM project_members pm
JOIN users u ON pm.user_id = u.id
WHERE pm.project_id = $1 AND pm.user_id = $2;

-- name: GetProjectMemberRole :one
SELECT role FROM project_members
WHERE project_id = $1 AND user_id = $2;

-- name: UpdateProjectMemberRole :exec
UPDATE project_members
SET role = $3
WHERE project_id = $1 AND user_id = $2;

-- name: RemoveProjectMember :exec
DELETE FROM project_members
WHERE project_id = $1 AND user_id = $2;

-- name: ListProjectMembers :many
SELECT pm.id, pm.project_id, pm.user_id, pm.role, pm.joined_at,
       u.username, u.email, u.first_name, u.last_name, u.avatar_url,
       (u.deactivated_at IS NOT NULL)::boolean AS deactivated
FROM project_members pm
JOIN users u ON pm.user_id = u.id
WHERE pm.project_id = $1
ORDER BY pm.joined_at ASC;

-- name: CountProjectMembers :one
SELECT COUNT(*) FROM project_members WHERE project_id = $1;

-- name: IsProjectMember :one
SELECT EXISTS (
    SELECT 1 FROM project_members
    WHERE project_id = $1 AND user_id = $2
) AS is_member;

-- name: IsAssignableProjectMember :one
SELECT EXISTS (
    SELECT 1 FROM project_members pm
    JOIN users u ON u.id = pm.user_id
    WHERE pm.project_id = $1 AND pm.user_id = $2 AND u.deactivated_at IS NULL
) AS is_assignable;

-- ==================== PROJECT STATES ====================

-- name: CreateProjectState :one
INSERT INTO project_states (project_id, state_type, name, color, position, is_default)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, project_id, state_type, name, color, position, is_default, created_at;

-- name: GetProjectStateByID :one
SELECT id, project_id, state_type, name, color, position, is_default, created_at
FROM project_states
WHERE id = $1;

-- name: UpdateProjectState :one
UPDATE project_states
SET name = COALESCE(sqlc.narg('name'), name),
    color = COALESCE(sqlc.narg('color'), color),
    position = COALESCE(sqlc.narg('position'), position)
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
RETURNING id, project_id, state_type, name, color, position, is_default, created_at;

-- name: DeleteProjectState :execrows
DELETE FROM project_states WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: SetDefaultProjectState :exec
-- Marks exactly one state as default for the project, clearing any previous
-- default. Atomic in a single statement (no transaction needed).
UPDATE project_states
SET is_default = (id = sqlc.arg('state_id'))
WHERE project_id = sqlc.arg('project_id');

-- name: ListProjectStates :many
SELECT id, project_id, state_type, name, color, position, is_default, created_at
FROM project_states
WHERE project_id = $1
ORDER BY position ASC, created_at ASC;

-- name: GetDefaultProjectState :one
SELECT id, project_id, state_type, name, color, position, is_default, created_at
FROM project_states
WHERE project_id = $1 AND is_default = true
LIMIT 1;

-- name: CountTasksInState :one
SELECT COUNT(*) FROM tasks WHERE state_id = $1 AND deleted_at IS NULL;

-- ==================== PROJECT LABELS ====================

-- name: CreateProjectLabel :one
INSERT INTO project_labels (project_id, name, color)
VALUES ($1, $2, $3)
RETURNING id, project_id, name, color, created_at;

-- name: GetProjectLabelByID :one
SELECT id, project_id, name, color, created_at
FROM project_labels
WHERE id = $1;

-- name: UpdateProjectLabel :one
UPDATE project_labels
SET name = COALESCE(sqlc.narg('name'), name),
    color = COALESCE(sqlc.narg('color'), color)
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id')
RETURNING id, project_id, name, color, created_at;

-- name: DeleteProjectLabel :execrows
DELETE FROM project_labels WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id');

-- name: ListProjectLabels :many
SELECT id, project_id, name, color, created_at
FROM project_labels
WHERE project_id = $1
ORDER BY name ASC;

-- ==================== TASKS ====================

-- name: CreateTask :one
INSERT INTO tasks (project_id, task_number, title, description, state_id, priority, created_by, start_date, due_date, parent_task_id, estimate)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, sqlc.narg('parent_task_id'), sqlc.narg('estimate'))
RETURNING id, project_id, task_number, title, description, state_id, priority, created_by, start_date, due_date, parent_task_id, created_at, updated_at, deleted_at, estimate;

-- name: GetNextTaskNumber :one
SELECT COALESCE(MAX(task_number), 0) + 1 AS next_number
FROM tasks
WHERE project_id = $1;

-- name: GetTaskByID :one
SELECT t.id, t.project_id, t.task_number, t.title, t.description, t.state_id, t.priority, t.created_by, t.start_date, t.due_date, t.parent_task_id, t.created_at, t.updated_at, t.deleted_at, t.estimate,
       p.project_key,
       ps.name as state_name, ps.state_type, ps.color as state_color,
       u.username as creator_username, u.first_name as creator_first_name, u.last_name as creator_last_name, u.avatar_url as creator_avatar_url,
       pt.task_number as parent_task_number, pt.title as parent_task_title,
       (SELECT COUNT(*) FROM tasks st WHERE st.parent_task_id = t.id AND st.deleted_at IS NULL)::bigint as subtask_count,
       (SELECT COUNT(*) FROM comments c WHERE c.task_id = t.id AND c.deleted_at IS NULL)::bigint as comment_count
FROM tasks t
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
LEFT JOIN tasks pt ON t.parent_task_id = pt.id AND pt.deleted_at IS NULL
WHERE t.id = $1 AND t.deleted_at IS NULL;

-- name: GetTaskByProjectAndNumber :one
SELECT t.id, t.project_id, t.task_number, t.title, t.description, t.state_id, t.priority, t.created_by, t.start_date, t.due_date, t.parent_task_id, t.created_at, t.updated_at, t.deleted_at, t.estimate,
       p.project_key,
       ps.name as state_name, ps.state_type, ps.color as state_color,
       u.username as creator_username, u.first_name as creator_first_name, u.last_name as creator_last_name, u.avatar_url as creator_avatar_url,
       pt.task_number as parent_task_number, pt.title as parent_task_title,
       COALESCE(pt.project_id = t.project_id, false)::boolean as parent_in_project,
       (SELECT COUNT(*) FROM tasks st WHERE st.parent_task_id = t.id AND st.deleted_at IS NULL)::bigint as subtask_count,
       (SELECT COUNT(*) FROM comments c WHERE c.task_id = t.id AND c.deleted_at IS NULL)::bigint as comment_count
FROM tasks t
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
LEFT JOIN tasks pt ON t.parent_task_id = pt.id AND pt.deleted_at IS NULL
WHERE t.project_id = $1 AND t.task_number = $2 AND t.deleted_at IS NULL;

-- name: UpdateTask :one
UPDATE tasks
SET title = COALESCE(sqlc.narg('title'), title),
    description = COALESCE(sqlc.narg('description'), description),
    state_id = COALESCE(sqlc.narg('state_id'), state_id),
    priority = COALESCE(sqlc.narg('priority'), priority),
    start_date = CASE WHEN sqlc.arg('update_start_date')::bool THEN sqlc.narg('start_date') ELSE start_date END,
    due_date = CASE WHEN sqlc.arg('update_due_date')::bool THEN sqlc.narg('due_date') ELSE due_date END,
    estimate = CASE WHEN sqlc.arg('update_estimate')::bool THEN sqlc.narg('estimate')::int ELSE estimate END,
    updated_at = NOW()
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id') AND deleted_at IS NULL
RETURNING id, project_id, task_number, title, description, state_id, priority, created_by, start_date, due_date, parent_task_id, created_at, updated_at, deleted_at, estimate;

-- name: LockTask :one
-- Row-locks a task for the rest of the transaction; no row once it left the project.
SELECT id FROM tasks
WHERE id = sqlc.arg('id') AND project_id = sqlc.arg('project_id') AND deleted_at IS NULL
FOR UPDATE;

-- name: MoveTask :one
-- Move a task to a different project, assigning a new project-local task number
-- and state. Cycle/module links and labels are handled separately by the caller.
UPDATE tasks
SET project_id = sqlc.arg('project_id'),
    task_number = sqlc.arg('task_number'),
    state_id = sqlc.arg('state_id'),
    updated_at = NOW()
WHERE id = sqlc.arg('id') AND deleted_at IS NULL
RETURNING id, project_id, task_number, title, description, state_id, priority, created_by, start_date, due_date, parent_task_id, created_at, updated_at, deleted_at, estimate;

-- name: DeleteTaskCycleLinks :exec
DELETE FROM cycle_tasks WHERE task_id = $1;

-- name: DeleteTaskModuleLinks :exec
DELETE FROM module_tasks WHERE task_id = $1;

-- name: SoftDeleteTask :exec
UPDATE tasks
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListSubtasks :many
-- Direct children of a task, own project first. visible is false when the viewer can't open
-- the child's project.
SELECT ((sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
        AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
            SELECT 1 FROM project_access pa
            WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid)))::boolean AS visible,
       t.id, t.project_id, t.task_number, t.title, t.state_id, t.priority,
       t.created_by, u.first_name as creator_first_name, u.last_name as creator_last_name, u.avatar_url as creator_avatar_url,
       p.project_key, ps.name as state_name, ps.state_type, ps.color as state_color
FROM tasks t
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
WHERE t.parent_task_id = sqlc.arg('parent_id')::uuid AND t.deleted_at IS NULL
ORDER BY (t.project_id = sqlc.arg('project_id')::uuid) DESC, p.project_key ASC, t.task_number ASC;

-- name: ListSubtaskIDsForMove :many
-- Children in the parent's own project, which move with it. Used to cascade and log the move.
SELECT t.id, t.task_number, t.state_id, ps.name as state_name
FROM tasks t
JOIN project_states ps ON t.state_id = ps.id
WHERE t.parent_task_id = sqlc.arg('parent_id')::uuid AND t.project_id = sqlc.arg('project_id')::uuid
  AND t.deleted_at IS NULL
ORDER BY t.task_number ASC;

-- name: CascadeSoftDeleteSubtasks :many
-- Soft-deletes a task's children in its own project, which go with the parent.
UPDATE tasks
SET deleted_at = NOW(), updated_at = NOW()
WHERE parent_task_id = sqlc.arg('parent_id')::uuid AND project_id = sqlc.arg('project_id')::uuid
  AND deleted_at IS NULL
RETURNING id, title, description, state_id, priority;

-- name: DetachSubtasksInOtherProjects :exec
-- Makes a task's children in other projects top-level again.
UPDATE tasks
SET parent_task_id = NULL, updated_at = NOW()
WHERE parent_task_id = sqlc.arg('parent_id')::uuid AND project_id <> sqlc.arg('project_id')::uuid
  AND deleted_at IS NULL;

-- name: DetachCrossWorkspaceSubtasks :exec
-- Drops parent links between the given tasks and tasks in another workspace.
UPDATE tasks c
SET parent_task_id = NULL, updated_at = NOW()
FROM tasks par, projects cp, projects parp
WHERE par.id = c.parent_task_id AND cp.id = c.project_id AND parp.id = par.project_id
  AND (c.id = ANY(sqlc.arg('task_ids')::uuid[]) OR par.id = ANY(sqlc.arg('task_ids')::uuid[]))
  AND cp.workspace_id <> parp.workspace_id;

-- name: ListSubtaskCandidates :many
-- Workspace tasks the viewer can open and attach under the given parent, own project first.
-- Children of other parents are included, since attaching re-parents them.
SELECT t.id, t.project_id, t.task_number, t.title, t.state_id, t.priority,
       t.created_by, u.first_name as creator_first_name, u.last_name as creator_last_name, u.avatar_url as creator_avatar_url,
       p.project_key, ps.name as state_name, ps.state_type, ps.color as state_color
FROM tasks t
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
WHERE p.workspace_id = (SELECT op.workspace_id FROM projects op WHERE op.id = sqlc.arg('project_id')::uuid)
  AND t.deleted_at IS NULL AND p.deleted_at IS NULL AND NOT p.disabled
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid))
  AND t.id <> sqlc.arg('parent_id')::uuid
  AND (t.parent_task_id IS DISTINCT FROM sqlc.arg('parent_id')::uuid)
  AND NOT EXISTS (
      SELECT 1 FROM tasks c
      WHERE c.parent_task_id = t.id AND c.deleted_at IS NULL
  )
  AND (sqlc.narg('search')::text IS NULL
       OR t.title ILIKE '%' || sqlc.narg('search') || '%'
       OR t.task_number::text LIKE sqlc.narg('search') || '%'
       OR (strpos(sqlc.narg('search')::text, '-') > 0
           AND p.project_key || '-' || t.task_number::text ILIKE sqlc.narg('search') || '%'))
ORDER BY (UPPER(sqlc.narg('search')::text) IN (t.task_number::text, UPPER(p.project_key) || '-' || t.task_number::text)) DESC,
         (t.project_id = sqlc.arg('project_id')::uuid) DESC,
         t.created_at DESC
LIMIT sqlc.arg('limit')::int;

-- name: ListTaskParents :many
-- The parent of each given subtask; visible is false when the viewer can't open its project.
SELECT t.id AS child_id, pt.id AS parent_id, pt.task_number, pt.title, p.project_key,
       ((sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR pt.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
        AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
            SELECT 1 FROM project_access pa
            WHERE pa.project_id = pt.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid)))::boolean AS visible
FROM tasks t
JOIN tasks pt ON pt.id = t.parent_task_id
JOIN projects p ON p.id = pt.project_id
WHERE t.id = ANY(sqlc.arg('task_ids')::uuid[]) AND pt.deleted_at IS NULL;

-- name: HasSubtasks :one
SELECT EXISTS (
    SELECT 1 FROM tasks WHERE parent_task_id = sqlc.arg('parent_id')::uuid AND deleted_at IS NULL
)::boolean AS has_subtasks;

-- name: SetTaskParent :exec
-- Sets (or clears) a task's parent. Used to attach/re-parent an existing task
-- as a subtask.
UPDATE tasks
SET parent_task_id = sqlc.narg('parent_task_id'), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: DetachSubtask :execrows
-- Turns a subtask back into a top-level task, only if it belongs to parent_id.
UPDATE tasks
SET parent_task_id = NULL, updated_at = NOW()
WHERE id = sqlc.arg('id')::uuid AND parent_task_id = sqlc.arg('parent_id')::uuid AND deleted_at IS NULL;

-- name: ListProjectTasks :many
SELECT t.id, t.project_id, t.task_number, t.title, t.description, t.state_id, t.priority, t.created_by, t.created_at, t.updated_at, t.deleted_at,
       p.project_key,
       ps.name as state_name, ps.state_type, ps.color as state_color,
       u.username as creator_username
FROM tasks t
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
WHERE t.project_id = $1 AND t.deleted_at IS NULL
ORDER BY t.created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountProjectTasks :one
SELECT COUNT(*)
FROM tasks
WHERE project_id = $1 AND deleted_at IS NULL;

-- name: ListProjectTaskIDsIn :many
SELECT id
FROM tasks
WHERE project_id = @project_id AND id = ANY(@task_ids::uuid[]) AND deleted_at IS NULL;

-- Filtered list and count are now built dynamically by internal/store/tasks_filter.go
-- from a FilterTree. The projection here is documented for reference by that runner.

-- name: ListAssigneesForTasks :many
SELECT ta.task_id, ta.id, ta.user_id, ta.assigned_at,
       u.username, u.email, u.first_name, u.last_name, u.avatar_url
FROM task_assignees ta
JOIN users u ON ta.user_id = u.id
WHERE ta.task_id = ANY(@task_ids::uuid[])
ORDER BY ta.assigned_at ASC;

-- name: ListLabelsForTasks :many
SELECT tl.task_id, tl.label_id, tl.added_at,
       pl.name, pl.color
FROM task_labels tl
JOIN project_labels pl ON tl.label_id = pl.id
WHERE tl.task_id = ANY(@task_ids::uuid[])
ORDER BY pl.name ASC;

-- ==================== GLOBAL SEARCH ====================

-- name: SearchUserProjects :many
-- Matches projects by key, name, or description across projects the user is a member of.
SELECT p.id, p.project_key, p.name, p.description, p.icon_id
FROM projects p
JOIN project_access pa ON pa.project_id = p.id AND pa.user_id = @user_id::uuid
WHERE p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR p.id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (
    p.project_key ILIKE '%' || @query::text || '%'
    OR p.name ILIKE '%' || @query::text || '%'
    OR p.description ILIKE '%' || @query::text || '%'
  )
ORDER BY
  CASE WHEN p.project_key ILIKE @query::text || '%' THEN 0
       WHEN p.name ILIKE @query::text || '%' THEN 1
       ELSE 2 END,
  p.name ASC
LIMIT @limit_count;

-- name: SearchAllProjects :many
-- Admin variant: matches across all projects.
SELECT p.id, p.project_key, p.name, p.description, p.icon_id
FROM projects p
WHERE p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR p.id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (
    p.project_key ILIKE '%' || @query::text || '%'
    OR p.name ILIKE '%' || @query::text || '%'
    OR p.description ILIKE '%' || @query::text || '%'
  )
ORDER BY
  CASE WHEN p.project_key ILIKE @query::text || '%' THEN 0
       WHEN p.name ILIKE @query::text || '%' THEN 1
       ELSE 2 END,
  p.name ASC
LIMIT @limit_count;

-- ==================== TASK ASSIGNEES ====================

-- name: AddTaskAssignee :one
INSERT INTO task_assignees (task_id, user_id, assigned_by)
VALUES ($1, $2, $3)
RETURNING id, task_id, user_id, assigned_at, assigned_by;

-- name: RemoveTaskAssignee :exec
DELETE FROM task_assignees
WHERE task_id = $1 AND user_id = $2;

-- name: ListTaskAssignees :many
SELECT ta.id, ta.task_id, ta.user_id, ta.assigned_at, ta.assigned_by,
       u.username, u.email, u.first_name, u.last_name, u.avatar_url
FROM task_assignees ta
JOIN users u ON ta.user_id = u.id
WHERE ta.task_id = $1
ORDER BY ta.assigned_at ASC;

-- name: IsTaskAssignee :one
SELECT EXISTS (
    SELECT 1 FROM task_assignees
    WHERE task_id = $1 AND user_id = $2
) AS is_assignee;

-- ==================== TASK FOLLOWERS ====================

-- name: FollowTask :exec
INSERT INTO task_followers (task_id, user_id)
VALUES ($1, $2)
ON CONFLICT (task_id, user_id) DO NOTHING;

-- name: ListProjectMentionable :many
-- The given users who can open the project (see project_access, or global admins) and aren't deactivated.
SELECT u.id FROM users u
WHERE u.id = ANY(sqlc.arg('user_ids')::uuid[])
  AND u.deactivated_at IS NULL
  AND (u.user_type = 'admin' OR EXISTS (
    SELECT 1 FROM project_access pa
    WHERE pa.project_id = sqlc.arg('project_id')::uuid AND pa.user_id = u.id
  ));

-- name: UnfollowTask :exec
DELETE FROM task_followers
WHERE task_id = $1 AND user_id = $2;

-- name: ListTaskFollowers :many
SELECT tf.user_id, tf.followed_at,
       u.username, u.first_name, u.last_name, u.avatar_url
FROM task_followers tf
JOIN users u ON tf.user_id = u.id
WHERE tf.task_id = $1
ORDER BY tf.followed_at ASC;

-- ==================== TASK BLOCKERS ====================

-- name: ListTaskBlockerLinks :many
-- Both sides of a task's blocker links: is_blocked_by is true when the row blocks the
-- given task. visible is false when the viewer can't open the linked task's project.
SELECT (tb.task_id = sqlc.arg('task_id')::uuid)::boolean AS is_blocked_by,
       ((sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
        AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
            SELECT 1 FROM project_access pa
            WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid)))::boolean AS visible,
       t.id, t.task_number, t.title, t.state_id, t.priority,
       t.created_by, u.first_name as creator_first_name, u.last_name as creator_last_name, u.avatar_url as creator_avatar_url,
       p.project_key, ps.name as state_name, ps.state_type, ps.color as state_color
FROM task_blockers tb
JOIN tasks t ON t.id = CASE WHEN tb.task_id = sqlc.arg('task_id')::uuid THEN tb.blocker_task_id ELSE tb.task_id END
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
WHERE (tb.task_id = sqlc.arg('task_id')::uuid OR tb.blocker_task_id = sqlc.arg('task_id')::uuid)
  AND t.deleted_at IS NULL AND p.deleted_at IS NULL
ORDER BY p.project_key ASC, t.task_number ASC;

-- name: ListBlockerCandidates :many
-- Tasks in the project's workspace that the viewer can open and that aren't linked to the
-- given task yet, own project first. Disabled projects are read-only, so they're left out.
SELECT t.id, t.project_id, t.task_number, t.title, t.state_id, t.priority,
       t.created_by, u.first_name as creator_first_name, u.last_name as creator_last_name, u.avatar_url as creator_avatar_url,
       p.project_key, ps.name as state_name, ps.state_type, ps.color as state_color
FROM tasks t
JOIN projects p ON t.project_id = p.id
JOIN project_states ps ON t.state_id = ps.id
JOIN users u ON t.created_by = u.id
WHERE p.workspace_id = (SELECT op.workspace_id FROM projects op WHERE op.id = sqlc.arg('project_id')::uuid)
  AND t.deleted_at IS NULL AND p.deleted_at IS NULL AND NOT p.disabled
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid))
  AND t.id <> sqlc.arg('task_id')::uuid
  AND NOT EXISTS (
      SELECT 1 FROM task_blockers tb
      WHERE (tb.task_id = sqlc.arg('task_id')::uuid AND tb.blocker_task_id = t.id)
         OR (tb.blocker_task_id = sqlc.arg('task_id')::uuid AND tb.task_id = t.id)
  )
  AND (sqlc.narg('search')::text IS NULL
       OR t.title ILIKE '%' || sqlc.narg('search') || '%'
       OR t.task_number::text LIKE sqlc.narg('search') || '%'
       OR (strpos(sqlc.narg('search')::text, '-') > 0
           AND p.project_key || '-' || t.task_number::text ILIKE sqlc.narg('search') || '%'))
ORDER BY (UPPER(sqlc.narg('search')::text) IN (t.task_number::text, UPPER(p.project_key) || '-' || t.task_number::text)) DESC,
         (t.project_id = sqlc.arg('project_id')::uuid) DESC,
         t.created_at DESC
LIMIT sqlc.arg('limit')::int;

-- name: GetBlockerTaskRef :one
-- The other side of a blocker or subtask link, only if the viewer can open its project.
SELECT t.id, t.task_number, t.title, p.project_key, p.disabled,
       (p.workspace_id = (
           SELECT op.workspace_id FROM tasks ot JOIN projects op ON op.id = ot.project_id
           WHERE ot.id = sqlc.arg('linked_to')::uuid))::boolean AS same_workspace
FROM tasks t
JOIN projects p ON t.project_id = p.id
WHERE t.id = sqlc.arg('id')::uuid AND t.deleted_at IS NULL AND p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid));

-- name: ListOpenableTaskIDs :many
-- The given tasks whose project the viewer can open.
SELECT t.id
FROM tasks t
JOIN projects p ON t.project_id = p.id
WHERE t.id = ANY(sqlc.arg('task_ids')::uuid[]) AND p.deleted_at IS NULL
  AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
  AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid));

-- name: BlockerLinkWouldCycle :one
-- True if blocked_id already (transitively) blocks blocker_id, so adding
-- "blocker_id blocks blocked_id" would close a cycle.
WITH RECURSIVE downstream AS (
    SELECT tb.task_id
    FROM task_blockers tb
    JOIN tasks t ON t.id = tb.task_id AND t.deleted_at IS NULL
    WHERE tb.blocker_task_id = sqlc.arg('blocked_id')::uuid
  UNION
    SELECT tb.task_id
    FROM task_blockers tb
    JOIN downstream d ON tb.blocker_task_id = d.task_id
    JOIN tasks t ON t.id = tb.task_id AND t.deleted_at IS NULL
)
SELECT EXISTS (
    SELECT 1 FROM downstream WHERE task_id = sqlc.arg('blocker_id')::uuid
)::boolean AS would_cycle;

-- name: LockTaskBlockers :exec
-- Serializes blocker and subtask adds and task moves, so concurrent ones can't form a
-- cycle or leave a link between workspaces. Take it before any task row lock.
SELECT pg_advisory_xact_lock(hashtextextended('task_blockers', 0));

-- name: AddTaskBlocker :execrows
INSERT INTO task_blockers (task_id, blocker_task_id)
VALUES ($1, $2)
ON CONFLICT (task_id, blocker_task_id) DO NOTHING;

-- name: RemoveTaskBlockerLink :many
-- Removes the link between two tasks in whichever direction it exists.
DELETE FROM task_blockers
WHERE (task_id = sqlc.arg('a_id')::uuid AND blocker_task_id = sqlc.arg('b_id')::uuid)
   OR (task_id = sqlc.arg('b_id')::uuid AND blocker_task_id = sqlc.arg('a_id')::uuid)
RETURNING task_id, blocker_task_id;

-- name: DeleteCrossWorkspaceBlockerLinks :exec
-- Drops the given tasks' blocker links to tasks in another workspace.
DELETE FROM task_blockers tb
WHERE (tb.task_id = ANY(sqlc.arg('task_ids')::uuid[]) OR tb.blocker_task_id = ANY(sqlc.arg('task_ids')::uuid[]))
  AND (SELECT bp.workspace_id FROM tasks bt JOIN projects bp ON bp.id = bt.project_id WHERE bt.id = tb.task_id)
   <> (SELECT kp.workspace_id FROM tasks kt JOIN projects kp ON kp.id = kt.project_id WHERE kt.id = tb.blocker_task_id);

-- ==================== TASK LABELS ====================

-- name: AddTaskLabel :exec
INSERT INTO task_labels (task_id, label_id, added_by)
VALUES ($1, $2, $3);

-- name: RemoveTaskLabel :exec
DELETE FROM task_labels
WHERE task_id = $1 AND label_id = $2;

-- name: ListTaskLabels :many
SELECT tl.task_id, tl.label_id, tl.added_at, tl.added_by,
       pl.name, pl.color
FROM task_labels tl
JOIN project_labels pl ON tl.label_id = pl.id
WHERE tl.task_id = $1
ORDER BY pl.name ASC;

-- name: HasTaskLabel :one
SELECT EXISTS (
    SELECT 1 FROM task_labels
    WHERE task_id = $1 AND label_id = $2
) AS has_label;

-- ==================== COMMENTS ====================

-- name: CreateComment :one
INSERT INTO comments (task_id, content, created_by)
VALUES ($1, $2, $3)
RETURNING id, task_id, content, version, created_by, created_at, updated_at, deleted_at;

-- name: GetCommentByID :one
SELECT c.id, c.task_id, c.content, c.version, c.created_by, c.created_at, c.updated_at, c.deleted_at,
       u.username, u.first_name, u.last_name, u.avatar_url
FROM comments c
JOIN users u ON c.created_by = u.id
WHERE c.id = $1 AND c.deleted_at IS NULL;

-- name: UpdateComment :one
UPDATE comments
SET content = $2,
    version = version + 1,
    updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL
RETURNING id, task_id, content, version, created_by, created_at, updated_at, deleted_at;

-- name: SoftDeleteComment :exec
UPDATE comments
SET deleted_at = NOW(), updated_at = NOW()
WHERE id = $1 AND deleted_at IS NULL;

-- name: ListTaskComments :many
SELECT c.id, c.task_id, c.content, c.version, c.created_by, c.created_at, c.updated_at, c.deleted_at,
       u.username, u.first_name, u.last_name, u.avatar_url,
       (SELECT COUNT(*) FROM attachments a WHERE a.entity_type = 'comment' AND a.entity_id = c.id)::int AS attachment_count
FROM comments c
JOIN users u ON c.created_by = u.id
WHERE c.task_id = $1 AND c.deleted_at IS NULL
ORDER BY c.created_at ASC;

-- name: CountTaskComments :one
SELECT COUNT(*) FROM comments WHERE task_id = $1 AND deleted_at IS NULL;

-- ==================== ACTIVITY LOG ====================

-- name: CreateActivityLog :one
-- A nil actor_id (git-driven activity) is stored as NULL. queue_webhook also queues the row for
-- outgoing webhooks in the same statement, if a workspace involved has an enabled one.
WITH logged AS (
    INSERT INTO activity_log (task_id, activity_type, actor_id, field_name, old_value, new_value, checksum, created_at, via, checksum_version)
    VALUES (sqlc.arg('task_id'), sqlc.arg('activity_type'), NULLIF(sqlc.arg('actor_id')::uuid, '00000000-0000-0000-0000-000000000000'::uuid), sqlc.arg('field_name'), sqlc.arg('old_value'), sqlc.arg('new_value'), sqlc.arg('checksum'), sqlc.arg('created_at'), sqlc.arg('via'), sqlc.arg('checksum_version'))
    RETURNING id, task_id
), queued AS (
    INSERT INTO webhook_outbox (activity_id, batch_id, project_id, from_project_id)
    SELECT l.id, sqlc.arg('batch_id')::uuid, t.project_id, sqlc.narg('from_project_id')::uuid
    FROM logged l
    JOIN tasks t ON t.id = l.task_id
    WHERE sqlc.arg('queue_webhook')::boolean
      AND EXISTS (
        SELECT 1 FROM webhooks w
        JOIN projects p ON p.workspace_id = w.workspace_id
        WHERE w.enabled AND p.id IN (t.project_id, sqlc.narg('from_project_id')::uuid)
      )
)
SELECT id FROM logged;

-- name: GetLastActivityChecksum :one
SELECT checksum
FROM activity_log
WHERE task_id = $1
ORDER BY created_at DESC
LIMIT 1;

-- name: ListTaskActivity :many
-- Actor-less (git) rows come back with a nil actor_id and empty names.
SELECT al.id, al.task_id, al.activity_type, COALESCE(al.actor_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS actor_id, al.field_name, al.old_value, al.new_value, al.created_at, al.checksum, al.via,
       COALESCE(u.username, '')::text AS username, COALESCE(u.first_name, '')::text AS first_name, COALESCE(u.last_name, '')::text AS last_name, u.avatar_url
FROM activity_log al
LEFT JOIN users u ON al.actor_id = u.id
WHERE al.task_id = $1
ORDER BY al.created_at ASC;

-- name: VerifyActivityChain :many
SELECT id, task_id, activity_type, COALESCE(actor_id, '00000000-0000-0000-0000-000000000000'::uuid)::uuid AS actor_id, field_name, old_value, new_value, created_at, checksum, via, checksum_version
FROM activity_log
WHERE task_id = $1
ORDER BY created_at ASC;

-- ==================== TASK TEMPLATES ====================

-- name: CreateTaskTemplate :one
INSERT INTO task_templates (project_id, name, title, description, created_by, fields, default_priority, default_labels, default_assignees, default_estimate)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, sqlc.narg('default_estimate'))
RETURNING *;

-- name: GetTaskTemplateByID :one
SELECT * FROM task_templates WHERE id = $1;

-- name: ListTaskTemplates :many
SELECT * FROM task_templates WHERE project_id = $1 ORDER BY name ASC;

-- name: UpdateTaskTemplate :one
UPDATE task_templates
SET name = COALESCE(sqlc.narg('name'), name),
    title = COALESCE(sqlc.narg('title'), title),
    description = COALESCE(sqlc.narg('description'), description),
    fields = COALESCE(sqlc.narg('fields'), fields),
    default_priority = CASE WHEN sqlc.arg('set_default_priority')::boolean THEN sqlc.narg('default_priority')::int ELSE default_priority END,
    default_estimate = CASE WHEN sqlc.arg('set_default_estimate')::boolean THEN sqlc.narg('default_estimate')::int ELSE default_estimate END,
    default_labels = COALESCE(sqlc.narg('default_labels')::uuid[], default_labels),
    default_assignees = COALESCE(sqlc.narg('default_assignees')::uuid[], default_assignees),
    updated_at = NOW()
WHERE id = $1
RETURNING *;

-- name: DeleteTaskTemplate :exec
DELETE FROM task_templates WHERE id = $1;

-- name: SetTaskTemplate :exec
UPDATE tasks
SET template_id = sqlc.narg('template_id'),
    template_name = sqlc.narg('template_name'),
    template_fields = sqlc.narg('template_fields'),
    template_values = sqlc.narg('template_values'),
    template_html = sqlc.narg('template_html')
WHERE id = $1;

-- name: GetTaskTemplateData :one
-- The current_ columns are NULL once the template is deleted or the task has moved to another project.
SELECT t.project_id, t.template_id, t.template_name, t.template_fields, t.template_values, t.template_html,
       tt.name AS current_name, tt.description AS current_description, tt.fields AS current_fields
FROM tasks t
LEFT JOIN task_templates tt ON tt.id = t.template_id AND tt.project_id = t.project_id
WHERE t.id = $1;

-- ==================== USER ACTIVITY ====================

-- name: ListUserActivity :many
SELECT id, task_id, activity_type, actor_id, field_name, old_value, new_value, created_at, via,
       username, first_name, last_name,
       task_number, project_key, task_title
FROM (
  -- Activities from activity_log
  SELECT al.id, al.task_id, al.activity_type, u.id AS actor_id, al.field_name, al.old_value, al.new_value, al.created_at, al.via,
         u.username, u.first_name, u.last_name,
         t.task_number, p.project_key, t.title as task_title
  FROM activity_log al
  JOIN users u ON al.actor_id = u.id
  JOIN tasks t ON al.task_id = t.id
  JOIN projects p ON t.project_id = p.id
  WHERE al.actor_id = sqlc.arg('actor_id')::uuid
    AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
    AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid
    ))

  UNION ALL

  -- Synthetic "task_created" entries for imported tasks with no activity_log
  SELECT t.id as id, t.id as task_id, 'task_created'::activity_type as activity_type, t.created_by as actor_id,
         NULL::varchar(100) as field_name, NULL::jsonb as old_value, NULL::jsonb as new_value, t.created_at, 'web'::text as via,
         u.username, u.first_name, u.last_name,
         t.task_number, p.project_key, t.title as task_title
  FROM tasks t
  JOIN users u ON t.created_by = u.id
  JOIN projects p ON t.project_id = p.id
  WHERE t.created_by = sqlc.arg('actor_id')::uuid
    AND t.deleted_at IS NULL
    AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
    AND NOT EXISTS (
      SELECT 1 FROM activity_log al
      WHERE al.task_id = t.id AND al.actor_id = sqlc.arg('actor_id')::uuid AND al.activity_type = 'task_created'
    )
    AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid
    ))
) combined
ORDER BY created_at DESC
LIMIT sqlc.arg('limit')::int OFFSET sqlc.arg('offset')::int;

-- name: CountUserActivity :one
SELECT (
  (SELECT COUNT(*) FROM activity_log al1
   JOIN tasks t1 ON al1.task_id = t1.id
   WHERE al1.actor_id = sqlc.arg('actor_id')::uuid
   AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t1.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
   AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
     SELECT 1 FROM project_access pa
     WHERE pa.project_id = t1.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid
   )))
  +
  (SELECT COUNT(*) FROM tasks t
   WHERE t.created_by = sqlc.arg('actor_id')::uuid AND t.deleted_at IS NULL
   AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
   AND NOT EXISTS (
     SELECT 1 FROM activity_log al2
     WHERE al2.task_id = t.id AND al2.actor_id = sqlc.arg('actor_id')::uuid AND al2.activity_type = 'task_created'
   )
   AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
     SELECT 1 FROM project_access pa
     WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid
   )))
)::bigint;

-- name: ListUserActivityDates :many
SELECT activity_date, SUM(cnt)::int as activity_count
FROM (
  SELECT DATE(al.created_at AT TIME ZONE 'UTC') as activity_date, COUNT(*) as cnt
  FROM activity_log al
  JOIN tasks t1 ON al.task_id = t1.id
  WHERE al.actor_id = sqlc.arg('actor_id')::uuid AND al.created_at >= sqlc.arg('since')::timestamptz
    AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t1.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
    AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t1.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid
    ))
  GROUP BY DATE(al.created_at AT TIME ZONE 'UTC')

  UNION ALL

  SELECT DATE(t.created_at AT TIME ZONE 'UTC') as activity_date, COUNT(*) as cnt
  FROM tasks t
  WHERE t.created_by = sqlc.arg('actor_id')::uuid AND t.deleted_at IS NULL AND t.created_at >= sqlc.arg('since')::timestamptz
    AND (sqlc.narg('allowed_project_ids')::uuid[] IS NULL OR t.project_id = ANY(sqlc.narg('allowed_project_ids')::uuid[]))
    AND NOT EXISTS (
      SELECT 1 FROM activity_log al
      WHERE al.task_id = t.id AND al.actor_id = sqlc.arg('actor_id')::uuid AND al.activity_type = 'task_created'
    )
    AND (sqlc.arg('viewer_is_admin')::boolean OR EXISTS (
      SELECT 1 FROM project_access pa
      WHERE pa.project_id = t.project_id AND pa.user_id = sqlc.arg('viewer_id')::uuid
    ))
  GROUP BY DATE(t.created_at AT TIME ZONE 'UTC')
) combined
GROUP BY activity_date
ORDER BY activity_date ASC;

-- ==================== TASK PARTICIPANTS ====================

-- name: ListTaskParticipants :many
-- Everyone involved with a task: its creator, current assignees, followers, and
-- anyone who has commented (non-deleted comments). Used to fan out notifications.
SELECT DISTINCT user_id FROM (
  SELECT t.created_by AS user_id
  FROM tasks t
  WHERE t.id = sqlc.arg('task_id')

  UNION

  SELECT ta.user_id
  FROM task_assignees ta
  WHERE ta.task_id = sqlc.arg('task_id')

  UNION

  SELECT tf.user_id
  FROM task_followers tf
  WHERE tf.task_id = sqlc.arg('task_id')

  UNION

  SELECT c.created_by AS user_id
  FROM comments c
  WHERE c.task_id = sqlc.arg('task_id') AND c.deleted_at IS NULL
) participants;

-- ==================== IMPORT HELPERS ====================

-- name: GetProjectStateByProjectAndName :one
SELECT id, project_id, state_type, name, color, position, is_default, created_at
FROM project_states
WHERE project_id = $1 AND name = $2
LIMIT 1;

-- name: GetProjectLabelByProjectAndName :one
SELECT id, project_id, name, color, created_at
FROM project_labels
WHERE project_id = $1 AND name = $2
LIMIT 1;

-- name: ListProjectsWithWorkspaceByIDs :many
SELECT p.id, p.project_key, p.name, w.name AS workspace_name
FROM projects p
JOIN workspaces w ON w.id = p.workspace_id
WHERE p.id = ANY(sqlc.arg('ids')::uuid[]) AND p.deleted_at IS NULL;

-- name: AddUserToDefaultProjects :exec
-- Adds the user to each live project with the given role, plus each project's workspace.
WITH defaults AS (
  SELECT p.id AS project_id, p.workspace_id
  FROM projects p
  WHERE p.id = ANY(sqlc.arg('project_ids')::uuid[]) AND p.deleted_at IS NULL
), added_projects AS (
  INSERT INTO project_members (project_id, user_id, role)
  SELECT project_id, sqlc.arg('user_id')::uuid, sqlc.arg('role')::project_role FROM defaults
  ON CONFLICT (project_id, user_id) DO NOTHING
)
INSERT INTO workspace_members (workspace_id, user_id)
SELECT DISTINCT workspace_id, sqlc.arg('user_id')::uuid FROM defaults
ON CONFLICT (workspace_id, user_id) DO NOTHING;
