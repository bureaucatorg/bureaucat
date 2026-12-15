-- Actor-less (git) rows can't survive NOT NULL; dropping them breaks those tasks' activity chains.
DELETE FROM notifications WHERE actor_id IS NULL;
ALTER TABLE notifications ALTER COLUMN actor_id SET NOT NULL;
DELETE FROM activity_log WHERE actor_id IS NULL OR via = 'git';
ALTER TABLE activity_log ALTER COLUMN actor_id SET NOT NULL;
ALTER TABLE activity_log DROP CONSTRAINT IF EXISTS activity_log_via_check;
ALTER TABLE activity_log ADD CONSTRAINT activity_log_via_check CHECK (via IN ('web', 'assistant', 'pat', 'workflow', 'mcp'));

DROP TABLE IF EXISTS git_auto_close_errors;
DROP TABLE IF EXISTS project_git_settings;
DROP TABLE IF EXISTS task_links;
DROP TABLE IF EXISTS task_pull_requests;
DROP TABLE IF EXISTS git_pull_requests;
DROP TABLE IF EXISTS git_connection_errors;
DROP TABLE IF EXISTS git_connection_projects;
DROP TABLE IF EXISTS git_connections;
-- Postgres cannot drop enum values, so the new activity types remain.
