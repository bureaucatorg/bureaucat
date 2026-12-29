ALTER TABLE pages ADD COLUMN kind TEXT NOT NULL DEFAULT 'document' CHECK (kind IN ('document', 'canvas'));

-- A canvas is an ordered list of opaque Yjs updates, compacted when an editor opens it.
CREATE TABLE canvas_updates (
    page_id UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
    seq     BIGINT NOT NULL,
    data    BYTEA NOT NULL,
    PRIMARY KEY (page_id, seq)
);

-- The one server instance that has a canvas open. Every write checks its token.
CREATE TABLE canvas_locks (
    page_id    UUID PRIMARY KEY REFERENCES pages(id) ON DELETE CASCADE,
    token      UUID NOT NULL,
    expires_at TIMESTAMPTZ NOT NULL
);

-- Comments live outside the board data, which any editor can write, so authors can't be forged.
CREATE TABLE canvas_threads (
    page_id    UUID NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
    id         TEXT NOT NULL,
    anchor     JSONB NOT NULL,
    resolved   BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (page_id, id)
);

CREATE TABLE canvas_messages (
    page_id    UUID NOT NULL,
    thread_id  TEXT NOT NULL,
    id         TEXT NOT NULL,
    author_id  UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    body       TEXT NOT NULL,
    via        TEXT NOT NULL DEFAULT 'web' CHECK (via IN ('web', 'assistant', 'pat', 'mcp')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    edited_at  TIMESTAMPTZ,
    PRIMARY KEY (page_id, id),
    FOREIGN KEY (page_id, thread_id) REFERENCES canvas_threads(page_id, id) ON DELETE CASCADE
);

CREATE INDEX idx_canvas_messages_thread ON canvas_messages(page_id, thread_id);
CREATE INDEX idx_canvas_messages_author_id ON canvas_messages(author_id);
