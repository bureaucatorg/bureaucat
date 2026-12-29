DROP TABLE IF EXISTS canvas_messages;
DROP TABLE IF EXISTS canvas_threads;
DROP TABLE IF EXISTS canvas_locks;
DROP TABLE IF EXISTS canvas_updates;
ALTER TABLE pages DROP COLUMN IF EXISTS kind;
