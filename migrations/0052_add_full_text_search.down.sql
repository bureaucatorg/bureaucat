DELETE FROM settings WHERE key = 'search';
DROP INDEX IF EXISTS idx_uploads_filename_trgm;
DROP INDEX IF EXISTS idx_pages_title_trgm;
ALTER TABLE pages DROP COLUMN IF EXISTS search_vector;
ALTER TABLE comments DROP COLUMN IF EXISTS search_vector;
DROP INDEX IF EXISTS idx_tasks_title_trgm;
ALTER TABLE tasks DROP COLUMN IF EXISTS search_vector;
DROP FUNCTION IF EXISTS bureaucat_search_text(TEXT);
