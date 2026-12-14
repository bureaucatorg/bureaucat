DROP VIEW IF EXISTS project_access;

ALTER TABLE projects DROP COLUMN is_private;
