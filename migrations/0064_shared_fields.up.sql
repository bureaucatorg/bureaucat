-- Template fields shared by a workspace's projects. Linked templates hold a copy plus
-- shared_field_id in task_templates.fields, rewritten whenever the definition changes.
CREATE TABLE workspace_shared_fields (
    id           UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    definition   JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE UNIQUE INDEX idx_workspace_shared_fields_label ON workspace_shared_fields(workspace_id, LOWER(definition->>'label'));
