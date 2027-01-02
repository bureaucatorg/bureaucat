-- The template a task was created from and its answers, kept apart from the free-form description.
-- template_fields are the definitions at the last save, used once the template is gone or the task moved project.
-- template_html is the answers as shown above the description.
ALTER TABLE tasks
    ADD COLUMN template_id     UUID REFERENCES task_templates(id) ON DELETE SET NULL,
    ADD COLUMN template_name   TEXT,
    ADD COLUMN template_fields JSONB,
    ADD COLUMN template_values JSONB,
    ADD COLUMN template_html   TEXT;

CREATE INDEX idx_tasks_template_id ON tasks(template_id) WHERE template_id IS NOT NULL;

ALTER TABLE tasks DROP COLUMN search_vector;
ALTER TABLE tasks ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english'::regconfig, left(coalesce(title, ''), 2000)), 'A') ||
    setweight(to_tsvector('english'::regconfig, bureaucat_search_text(template_html)), 'B') ||
    setweight(to_tsvector('english'::regconfig, bureaucat_search_text(description)), 'B')
) STORED;
CREATE INDEX idx_tasks_search_vector ON tasks USING GIN (search_vector);
