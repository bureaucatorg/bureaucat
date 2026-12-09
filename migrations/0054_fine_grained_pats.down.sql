DELETE FROM settings WHERE key = 'pat';

DROP TABLE personal_access_token_projects;

ALTER TABLE personal_access_tokens
    ADD COLUMN scope TEXT NOT NULL DEFAULT 'read_write'
        CHECK (scope IN ('read_only', 'read_write'));

UPDATE personal_access_tokens
SET scope = CASE
    WHEN EXISTS (SELECT 1 FROM jsonb_each_text(permissions) WHERE value = 'write') THEN 'read_write'
    ELSE 'read_only'
END;

ALTER TABLE personal_access_tokens
    DROP COLUMN permissions,
    DROP COLUMN project_access;
