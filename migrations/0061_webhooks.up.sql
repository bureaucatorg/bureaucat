-- Outgoing webhooks, configured per workspace.
CREATE TABLE webhooks (
    id                         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id               UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    name                       VARCHAR(100) NOT NULL,
    url                        TEXT NOT NULL,
    events                     TEXT[] NOT NULL,
    project_scope              VARCHAR(8) NOT NULL DEFAULT 'all' CHECK (project_scope IN ('all', 'only', 'except')),
    secret                     TEXT NOT NULL,
    previous_secret            TEXT,
    previous_secret_expires_at TIMESTAMPTZ,
    enabled                    BOOLEAN NOT NULL DEFAULT TRUE,
    disabled_reason            TEXT,
    failing_since              TIMESTAMPTZ,
    created_by                 UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at                 TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhooks_workspace_id ON webhooks(workspace_id);

-- The projects a webhook's 'only'/'except' scope lists.
CREATE TABLE webhook_projects (
    webhook_id UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    PRIMARY KEY (webhook_id, project_id)
);

-- Activity waiting to be folded into events. Written with the activity row; one batch per request.
CREATE TABLE webhook_outbox (
    activity_id     UUID PRIMARY KEY REFERENCES activity_log(id) ON DELETE CASCADE,
    batch_id        UUID NOT NULL,
    project_id      UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    from_project_id UUID REFERENCES projects(id) ON DELETE CASCADE,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhook_outbox_batch_id ON webhook_outbox(batch_id);

-- payload is TEXT because JSONB would reorder keys and break the signature across retries.
CREATE TABLE webhook_events (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    type       VARCHAR(64) NOT NULL,
    payload    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_webhook_events_created_at ON webhook_events(created_at);

CREATE TABLE webhook_deliveries (
    id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    webhook_id       UUID NOT NULL REFERENCES webhooks(id) ON DELETE CASCADE,
    event_id         UUID NOT NULL REFERENCES webhook_events(id) ON DELETE CASCADE,
    status           VARCHAR(10) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'failed')),
    attempts         INT NOT NULL DEFAULT 0,
    next_attempt_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    last_status_code INT,
    last_error       TEXT,
    last_duration_ms INT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (webhook_id, event_id)
);

CREATE INDEX idx_webhook_deliveries_pending ON webhook_deliveries(webhook_id, next_attempt_at) WHERE status = 'pending';
CREATE INDEX idx_webhook_deliveries_webhook_created ON webhook_deliveries(webhook_id, created_at DESC);
CREATE INDEX idx_webhook_deliveries_event_id ON webhook_deliveries(event_id);
