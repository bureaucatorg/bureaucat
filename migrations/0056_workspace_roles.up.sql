CREATE TYPE workspace_role AS ENUM ('member', 'admin');

ALTER TABLE workspace_members
    ADD COLUMN role workspace_role NOT NULL DEFAULT 'member';

-- Workspace membership is now an access boundary: keep everyone's current
-- project access by making every project member a member of its workspace.
INSERT INTO workspace_members (workspace_id, user_id)
SELECT DISTINCT p.workspace_id, pm.user_id
FROM project_members pm
JOIN projects p ON p.id = pm.project_id
ON CONFLICT (workspace_id, user_id) DO NOTHING;

-- Keys of soft-deleted workspaces become reusable.
ALTER TABLE workspaces DROP CONSTRAINT workspaces_workspace_key_key;
CREATE UNIQUE INDEX workspaces_workspace_key_live_key
    ON workspaces(workspace_key) WHERE deleted_at IS NULL;
