DROP INDEX IF EXISTS idx_workflow_transitions_one_any;
DELETE FROM workflow_transitions WHERE from_state_id IS NULL;
ALTER TABLE workflow_transitions DROP CONSTRAINT IF EXISTS workflow_transitions_any_not_auto;
ALTER TABLE workflow_transitions ALTER COLUMN from_state_id SET NOT NULL;
