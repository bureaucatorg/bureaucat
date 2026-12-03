DROP TABLE IF EXISTS workflow_transition_requirements;
DROP INDEX IF EXISTS idx_workflow_transitions_one_auto;
ALTER TABLE workflow_transitions DROP COLUMN IF EXISTS is_auto;
