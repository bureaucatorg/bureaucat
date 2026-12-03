-- Automatic transitions fire on their own once every required state has been visited.
ALTER TABLE workflow_transitions ADD COLUMN is_auto BOOLEAN NOT NULL DEFAULT FALSE;

CREATE UNIQUE INDEX idx_workflow_transitions_one_auto ON workflow_transitions(from_state_id) WHERE is_auto;

CREATE TABLE workflow_transition_requirements (
    transition_id UUID NOT NULL REFERENCES workflow_transitions(id) ON DELETE CASCADE,
    state_id      UUID NOT NULL REFERENCES project_states(id) ON DELETE CASCADE,
    PRIMARY KEY (transition_id, state_id)
);
