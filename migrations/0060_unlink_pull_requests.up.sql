-- Set when someone unlinks an automatic PR link by hand: the row stays so webhooks don't link it again.
ALTER TABLE task_pull_requests ADD COLUMN unlinked_at TIMESTAMPTZ;
