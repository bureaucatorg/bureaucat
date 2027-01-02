-- A transition with no from state applies from every state; a transition between two named states overrides it.
ALTER TABLE workflow_transitions ALTER COLUMN from_state_id DROP NOT NULL;
ALTER TABLE workflow_transitions ADD CONSTRAINT workflow_transitions_any_not_auto CHECK (from_state_id IS NOT NULL OR NOT is_auto);

CREATE UNIQUE INDEX idx_workflow_transitions_one_any ON workflow_transitions(to_state_id) WHERE from_state_id IS NULL;
