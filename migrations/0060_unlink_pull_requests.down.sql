DELETE FROM task_pull_requests WHERE unlinked_at IS NOT NULL;
ALTER TABLE task_pull_requests DROP COLUMN unlinked_at;
