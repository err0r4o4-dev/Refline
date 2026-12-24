-- +goose Up
CREATE TABLE notification_channels (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    provider text NOT NULL CHECK (provider IN ('discord', 'slack')),
    sealed_url bytea NOT NULL CHECK (octet_length(sealed_url) BETWEEN 29 AND 1024),
    events text[] NOT NULL DEFAULT '{}' CHECK (events <@ ARRAY['merged', 'conflict', 'ci_failed']),
    enabled boolean NOT NULL DEFAULT true,
    disabled_reason text CHECK (disabled_reason IN ('denied', 'gone', 'unreadable')),
    url_saved_at timestamptz NOT NULL DEFAULT now(),
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (disabled_reason IS NULL OR NOT enabled),
    UNIQUE (workspace_id, provider),
    UNIQUE (workspace_id, id)
);
CREATE INDEX notification_channels_creator_idx ON notification_channels(created_by);

CREATE TABLE notification_deliveries (
    id uuid PRIMARY KEY DEFAULT uuidv7() CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL,
    channel_id uuid NOT NULL,
    dedupe_key text NOT NULL CHECK (char_length(dedupe_key) BETWEEN 1 AND 200),
    event text NOT NULL CHECK (event IN ('merged', 'conflict', 'ci_failed')),
    payload jsonb NOT NULL CHECK (jsonb_typeof(payload) = 'object'),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'sent', 'failed')),
    attempts integer NOT NULL DEFAULT 0 CHECK (attempts BETWEEN 0 AND 3),
    next_attempt_at timestamptz NOT NULL DEFAULT now(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (channel_id, dedupe_key),
    FOREIGN KEY (workspace_id, channel_id) REFERENCES notification_channels(workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX notification_deliveries_channel_idx ON notification_deliveries(workspace_id, channel_id);
CREATE INDEX notification_deliveries_due_idx ON notification_deliveries(attempts, id) WHERE status = 'pending';
CREATE INDEX notification_deliveries_age_idx ON notification_deliveries(created_at);

-- Finds the open pull requests of a commit when its CI fails.
CREATE INDEX pull_requests_open_head_idx ON pull_requests(repository_id, head_sha) WHERE state = 'open';

ALTER TABLE request_rate_limits DROP CONSTRAINT request_rate_limits_scope_check;
ALTER TABLE request_rate_limits ADD CONSTRAINT request_rate_limits_scope_check
    CHECK (scope IN ('oauth_start', 'branch_create', 'invitation_create', 'branch_merge', 'notification_change', 'notification_test'));

-- +goose Down
DELETE FROM request_rate_limits WHERE scope IN ('notification_change', 'notification_test');
ALTER TABLE request_rate_limits DROP CONSTRAINT request_rate_limits_scope_check;
ALTER TABLE request_rate_limits ADD CONSTRAINT request_rate_limits_scope_check
    CHECK (scope IN ('oauth_start', 'branch_create', 'invitation_create', 'branch_merge'));
DROP INDEX pull_requests_open_head_idx;
DROP TABLE notification_deliveries;
DROP TABLE notification_channels;
