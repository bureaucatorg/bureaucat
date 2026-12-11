ALTER TABLE personal_access_token_projects
    ADD COLUMN permissions JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE personal_access_token_projects tp
SET permissions = (
    SELECT jsonb_object_agg(category, COALESCE(pat.permissions->>category, 'none'))
    FROM unnest(ARRAY['tasks', 'pages', 'cycles', 'modules', 'views', 'project_settings']) AS category
)
FROM personal_access_tokens pat
WHERE pat.id = tp.token_id;

UPDATE personal_access_tokens
SET permissions = permissions || '{"tasks": "none", "pages": "none", "cycles": "none", "modules": "none", "views": "none", "project_settings": "none"}'::jsonb
WHERE project_access = 'selected';
