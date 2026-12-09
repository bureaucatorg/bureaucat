ALTER TABLE personal_access_tokens
    ADD COLUMN permissions JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN project_access TEXT NOT NULL DEFAULT 'all'
        CHECK (project_access IN ('all', 'selected'));

UPDATE personal_access_tokens
SET permissions = (
    SELECT jsonb_object_agg(category, CASE WHEN scope = 'read_only' THEN 'read' ELSE 'write' END)
    FROM unnest(ARRAY['tasks', 'pages', 'cycles', 'modules', 'views', 'project_settings',
                      'projects', 'workspaces', 'uploads', 'notifications', 'profile']) AS category
);

ALTER TABLE personal_access_tokens DROP COLUMN scope;

CREATE TABLE personal_access_token_projects (
    token_id UUID NOT NULL REFERENCES personal_access_tokens(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    PRIMARY KEY (token_id, project_id)
);

CREATE INDEX idx_pat_projects_project_id ON personal_access_token_projects(project_id);

INSERT INTO settings (key, value) VALUES ('pat', '{"max_lifetime_days": null}')
ON CONFLICT (key) DO NOTHING;
