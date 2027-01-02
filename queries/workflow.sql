-- ==================== WORKFLOW ENGINE ====================

-- name: GetProjectWorkflow :one
SELECT project_id, enabled, updated_at
FROM project_workflows
WHERE project_id = $1;

-- name: UpsertProjectWorkflow :exec
INSERT INTO project_workflows (project_id)
VALUES ($1)
ON CONFLICT (project_id) DO UPDATE SET updated_at = NOW();

-- name: SetProjectWorkflowEnabled :execrows
UPDATE project_workflows
SET enabled = sqlc.arg('enabled'), updated_at = NOW()
WHERE project_id = sqlc.arg('project_id');

-- name: ListWorkflowStates :many
SELECT state_id, project_id, is_entry, pos_x, pos_y
FROM workflow_states
WHERE project_id = $1;

-- name: GetWorkflowState :one
SELECT state_id, project_id, is_entry, pos_x, pos_y
FROM workflow_states
WHERE state_id = $1;

-- name: DeleteWorkflowStates :exec
DELETE FROM workflow_states WHERE project_id = $1;

-- name: CreateWorkflowState :exec
INSERT INTO workflow_states (state_id, project_id, is_entry, pos_x, pos_y)
VALUES (sqlc.arg('state_id'), sqlc.arg('project_id'), sqlc.arg('is_entry'), sqlc.arg('pos_x'), sqlc.arg('pos_y'));

-- name: ListWorkflowTransitions :many
SELECT id, project_id, from_state_id, to_state_id, allow_assignees, allow_creator, is_auto
FROM workflow_transitions
WHERE project_id = $1;

-- A transition from the exact state wins over one from any state.
-- name: GetWorkflowTransition :one
SELECT id, project_id, from_state_id, to_state_id, allow_assignees, allow_creator, is_auto
FROM workflow_transitions
WHERE to_state_id = sqlc.arg('to_state_id')
  AND (from_state_id = sqlc.arg('from_state_id')::uuid OR from_state_id IS NULL)
ORDER BY from_state_id NULLS LAST
LIMIT 1;

-- name: GetAutoWorkflowTransition :one
SELECT id, to_state_id
FROM workflow_transitions
WHERE from_state_id = sqlc.arg('from_state_id')::uuid AND is_auto;

-- name: DeleteWorkflowTransitions :exec
DELETE FROM workflow_transitions WHERE project_id = $1;

-- name: CreateWorkflowTransition :one
INSERT INTO workflow_transitions (project_id, from_state_id, to_state_id, allow_assignees, allow_creator, is_auto)
VALUES (sqlc.arg('project_id'), sqlc.narg('from_state_id'), sqlc.arg('to_state_id'), sqlc.arg('allow_assignees'), sqlc.arg('allow_creator'), sqlc.arg('is_auto'))
RETURNING id;

-- name: ListWorkflowTransitionMovers :many
SELECT m.transition_id, m.user_id
FROM workflow_transition_movers m
JOIN workflow_transitions t ON t.id = m.transition_id
WHERE t.project_id = $1;

-- name: ListTransitionMoverIDs :many
SELECT user_id FROM workflow_transition_movers WHERE transition_id = $1;

-- name: AddWorkflowTransitionMover :exec
INSERT INTO workflow_transition_movers (transition_id, user_id)
VALUES (sqlc.arg('transition_id'), sqlc.arg('user_id'))
ON CONFLICT DO NOTHING;

-- name: ListWorkflowTransitionRequirements :many
SELECT r.transition_id, r.state_id
FROM workflow_transition_requirements r
JOIN workflow_transitions t ON t.id = r.transition_id
WHERE t.project_id = $1;

-- name: ListTransitionRequiredStateIDs :many
SELECT state_id FROM workflow_transition_requirements WHERE transition_id = $1;

-- name: AddWorkflowTransitionRequirement :exec
INSERT INTO workflow_transition_requirements (transition_id, state_id)
VALUES (sqlc.arg('transition_id'), sqlc.arg('state_id'))
ON CONFLICT DO NOTHING;

-- name: CountVisitedStates :one
SELECT COUNT(DISTINCT new_value->>'state_id')
FROM activity_log
WHERE task_id = sqlc.arg('task_id')
  AND activity_type IN ('task_created', 'state_changed', 'task_moved')
  AND new_value->>'state_id' = ANY(sqlc.arg('state_ids')::text[]);

-- name: ListWorkflowStateActions :many
SELECT a.state_id, a.action, a.user_id
FROM workflow_state_actions a
JOIN workflow_states s ON s.state_id = a.state_id
WHERE s.project_id = $1;

-- name: ListStateActions :many
SELECT action, user_id FROM workflow_state_actions WHERE state_id = $1;

-- name: AddWorkflowStateAction :exec
INSERT INTO workflow_state_actions (state_id, action, user_id)
VALUES (sqlc.arg('state_id'), sqlc.arg('action'), sqlc.arg('user_id'))
ON CONFLICT DO NOTHING;

-- name: ListTasksInAutoTransitionStates :many
SELECT t.id, t.task_number, t.title, t.state_id
FROM tasks t
JOIN workflow_transitions wt ON wt.from_state_id = t.state_id AND wt.is_auto
WHERE t.project_id = $1 AND t.deleted_at IS NULL;
