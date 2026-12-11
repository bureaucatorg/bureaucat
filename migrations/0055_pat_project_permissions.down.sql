UPDATE personal_access_tokens pat
SET permissions = pat.permissions || COALESCE((
    SELECT jsonb_object_agg(category, CASE MAX(CASE tp.permissions->>category WHEN 'write' THEN 2 WHEN 'read' THEN 1 ELSE 0 END)
                                          WHEN 2 THEN 'write' WHEN 1 THEN 'read' ELSE 'none' END)
    FROM personal_access_token_projects tp
    CROSS JOIN unnest(ARRAY['tasks', 'pages', 'cycles', 'modules', 'views', 'project_settings']) AS category
    WHERE tp.token_id = pat.id
    GROUP BY category
), '{}'::jsonb)
WHERE pat.project_access = 'selected';

ALTER TABLE personal_access_token_projects DROP COLUMN permissions;
