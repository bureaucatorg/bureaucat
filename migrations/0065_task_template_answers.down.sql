-- Put the answers back into the description. Markdown goes first, as a leading "<" marks a description as HTML.
UPDATE tasks
SET description = CASE
    WHEN coalesce(description, '') = '' THEN template_html
    WHEN description LIKE '<%' THEN template_html || '<h3>Additional details</h3>' || description
    ELSE description || E'\n\n' || template_html
END
WHERE coalesce(template_html, '') <> '';

ALTER TABLE tasks DROP COLUMN search_vector;
ALTER TABLE tasks
    DROP COLUMN template_id,
    DROP COLUMN template_name,
    DROP COLUMN template_fields,
    DROP COLUMN template_values,
    DROP COLUMN template_html;

ALTER TABLE tasks ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english'::regconfig, left(coalesce(title, ''), 2000)), 'A') ||
    setweight(to_tsvector('english'::regconfig, bureaucat_search_text(description)), 'B')
) STORED;
CREATE INDEX idx_tasks_search_vector ON tasks USING GIN (search_vector);
