ALTER TABLE tasks ADD COLUMN estimate INT CHECK (estimate BETWEEN 0 AND 999);
ALTER TABLE task_templates ADD COLUMN default_estimate INT CHECK (default_estimate BETWEEN 0 AND 999);
