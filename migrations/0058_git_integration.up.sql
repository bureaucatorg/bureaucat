-- Forge webhooks (GitHub, GitLab, Gitea, Forgejo) configured per workspace.
CREATE TABLE git_connections (
    id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    workspace_id     UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider         VARCHAR(16) NOT NULL CHECK (provider IN ('github', 'gitlab', 'gitea', 'forgejo')),
    name             VARCHAR(100) NOT NULL,
    secret           TEXT NOT NULL,
    project_scope    VARCHAR(8) NOT NULL DEFAULT 'all' CHECK (project_scope IN ('all', 'only', 'except')),
    created_by       UUID REFERENCES users(id) ON DELETE SET NULL,
    last_delivery_at TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_git_connections_workspace_id ON git_connections(workspace_id);

-- The projects a connection's 'only'/'except' scope lists.
CREATE TABLE git_connection_projects (
    connection_id UUID NOT NULL REFERENCES git_connections(id) ON DELETE CASCADE,
    project_id    UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    PRIMARY KEY (connection_id, project_id)
);

-- Recent delivery failures, trimmed to the latest 20 per connection.
CREATE TABLE git_connection_errors (
    id            UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    connection_id UUID NOT NULL REFERENCES git_connections(id) ON DELETE CASCADE,
    event         VARCHAR(64) NOT NULL DEFAULT '',
    message       TEXT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_git_connection_errors_connection ON git_connection_errors(connection_id, created_at DESC);

-- A deleted connection leaves its PRs (and their task links) behind with connection_id NULL.
CREATE TABLE git_pull_requests (
    id               UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    connection_id    UUID REFERENCES git_connections(id) ON DELETE SET NULL,
    workspace_id     UUID NOT NULL REFERENCES workspaces(id) ON DELETE CASCADE,
    provider         VARCHAR(16) NOT NULL CHECK (provider IN ('github', 'gitlab', 'gitea', 'forgejo')),
    repo_id          TEXT NOT NULL,
    repo_name        TEXT NOT NULL,
    number           INT NOT NULL,
    title            TEXT NOT NULL,
    url              TEXT NOT NULL,
    source_branch    TEXT NOT NULL,
    target_branch    TEXT NOT NULL,
    state            VARCHAR(8) NOT NULL CHECK (state IN ('open', 'draft', 'merged', 'closed')),
    author           TEXT NOT NULL DEFAULT '',
    forge_updated_at TIMESTAMPTZ NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (connection_id, repo_id, number)
);

CREATE INDEX idx_git_pull_requests_workspace_url ON git_pull_requests(workspace_id, url);

-- Automatic links. ref_key is the key that matched, so a moved task keeps its link while the PR still names it.
CREATE TABLE task_pull_requests (
    task_id         UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    pull_request_id UUID NOT NULL REFERENCES git_pull_requests(id) ON DELETE CASCADE,
    ref_key         VARCHAR(32) NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (task_id, pull_request_id)
);

CREATE INDEX idx_task_pull_requests_pull_request_id ON task_pull_requests(pull_request_id);

-- Manual links: any web URL, never counted for auto-close.
CREATE TABLE task_links (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    task_id    UUID NOT NULL REFERENCES tasks(id) ON DELETE CASCADE,
    url        TEXT NOT NULL,
    title      VARCHAR(255) NOT NULL DEFAULT '',
    created_by UUID REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (task_id, url)
);

CREATE TABLE project_git_settings (
    project_id     UUID PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
    auto_close     BOOLEAN NOT NULL DEFAULT FALSE,
    close_state_id UUID REFERENCES project_states(id) ON DELETE SET NULL,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Recent auto-close failures, trimmed to the latest 20 per project.
CREATE TABLE git_auto_close_errors (
    id         UUID PRIMARY KEY DEFAULT uuid_generate_v4(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    task_id    UUID REFERENCES tasks(id) ON DELETE CASCADE,
    message    TEXT NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_git_auto_close_errors_project ON git_auto_close_errors(project_id, created_at DESC);

-- Git-driven activity has no user behind it: actor_id is NULL and via is 'git'.
ALTER TABLE activity_log ALTER COLUMN actor_id DROP NOT NULL;
ALTER TABLE activity_log DROP CONSTRAINT IF EXISTS activity_log_via_check;
ALTER TABLE activity_log ADD CONSTRAINT activity_log_via_check CHECK (via IN ('web', 'assistant', 'pat', 'workflow', 'mcp', 'git'));
ALTER TABLE notifications ALTER COLUMN actor_id DROP NOT NULL;

ALTER TYPE activity_type ADD VALUE IF NOT EXISTS 'pr_linked';
ALTER TYPE activity_type ADD VALUE IF NOT EXISTS 'pr_unlinked';
ALTER TYPE activity_type ADD VALUE IF NOT EXISTS 'pr_state_changed';
ALTER TYPE activity_type ADD VALUE IF NOT EXISTS 'auto_close_blocked';
ALTER TYPE activity_type ADD VALUE IF NOT EXISTS 'link_added';
ALTER TYPE activity_type ADD VALUE IF NOT EXISTS 'link_removed';
