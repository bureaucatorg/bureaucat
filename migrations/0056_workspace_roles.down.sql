DROP INDEX IF EXISTS workspaces_workspace_key_live_key;
ALTER TABLE workspaces ADD CONSTRAINT workspaces_workspace_key_key UNIQUE (workspace_key);

ALTER TABLE workspace_members DROP COLUMN role;

DROP TYPE workspace_role;
