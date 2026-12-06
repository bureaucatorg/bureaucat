CREATE EXTENSION IF NOT EXISTS pg_trgm;

-- Visible text of rich text (HTML or markdown) for indexing: tags, markdown links/images ([@Name](/profile/id) keeps "@Name"),
-- emphasis and heading marks are dropped, entities decoded, and length capped below the 1 MB tsvector limit.
CREATE FUNCTION bureaucat_search_text(body TEXT) RETURNS TEXT
LANGUAGE SQL IMMUTABLE PARALLEL SAFE AS $$
  SELECT left(
    replace(replace(replace(replace(replace(replace(
      regexp_replace(
        regexp_replace(
          regexp_replace(
            regexp_replace(left(coalesce(body, ''), 400000), '<[^>]*>', ' ', 'g'),
            '!?\[([^]]*)\]\([^)[:space:]]*\)', '\1', 'g'),
          '\*\*|__|`', '', 'g'),
        '(^|\n)[[:blank:]]*#{1,6}[[:blank:]]+', '\1', 'g'),
      '&nbsp;', ' '), '&lt;', '<'), '&gt;', '>'), '&quot;', '"'), '&#39;', ''''), '&amp;', '&'),
    100000)
$$;

ALTER TABLE tasks ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english'::regconfig, left(coalesce(title, ''), 2000)), 'A') ||
    setweight(to_tsvector('english'::regconfig, bureaucat_search_text(description)), 'B')
) STORED;
CREATE INDEX idx_tasks_search_vector ON tasks USING GIN (search_vector);
CREATE INDEX idx_tasks_title_trgm ON tasks USING GIN (title gin_trgm_ops);

ALTER TABLE comments ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    to_tsvector('english'::regconfig, bureaucat_search_text(content))
) STORED;
CREATE INDEX idx_comments_search_vector ON comments USING GIN (search_vector);

ALTER TABLE pages ADD COLUMN search_vector tsvector GENERATED ALWAYS AS (
    setweight(to_tsvector('english'::regconfig, left(coalesce(title, ''), 2000)), 'A') ||
    setweight(to_tsvector('english'::regconfig, bureaucat_search_text(content)), 'B')
) STORED;
CREATE INDEX idx_pages_search_vector ON pages USING GIN (search_vector);
CREATE INDEX idx_pages_title_trgm ON pages USING GIN (title gin_trgm_ops);

CREATE INDEX idx_uploads_filename_trgm ON uploads USING GIN (filename gin_trgm_ops);

INSERT INTO settings (key, value) VALUES ('search', '{"typo_threshold": 0.5}')
ON CONFLICT (key) DO NOTHING;
