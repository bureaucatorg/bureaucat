ALTER TABLE projects ADD COLUMN is_private BOOLEAN NOT NULL DEFAULT false;

-- Existing projects keep today's invite-only access; new ones are open to their workspace.
UPDATE projects SET is_private = true;

-- Who can open which project, and as what: workspace admins are project admins,
-- other workspace members keep their project role, or are guests on non-private projects.
CREATE VIEW project_access AS
SELECT p.id AS project_id,
       wm.user_id,
       (CASE WHEN wm.role = 'admin' THEN 'admin'
             ELSE COALESCE(pm.role::text, 'guest') END)::project_role AS role
FROM projects p
JOIN workspaces w ON w.id = p.workspace_id AND w.deleted_at IS NULL
JOIN workspace_members wm ON wm.workspace_id = p.workspace_id
LEFT JOIN project_members pm ON pm.project_id = p.id AND pm.user_id = wm.user_id
WHERE wm.role = 'admin' OR pm.role IS NOT NULL OR NOT p.is_private;
