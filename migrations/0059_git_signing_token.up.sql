-- GitLab's webhook signing token (whsec_...). When set, deliveries must be signed and the plain secret is ignored.
ALTER TABLE git_connections ADD COLUMN signing_token TEXT NOT NULL DEFAULT '';
