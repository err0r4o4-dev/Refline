-- +goose Up
ALTER TABLE branches ADD COLUMN deleted_at timestamptz;
ALTER TABLE branches ADD CONSTRAINT branches_workspace_id_key UNIQUE (workspace_id, id);

CREATE TABLE pull_requests (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    branch_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    number bigint NOT NULL CHECK (number > 0),
    state text NOT NULL CHECK (state IN ('open', 'merged', 'closed')),
    head_sha text NOT NULL CHECK (head_sha ~ '^[0-9a-f]{40}$'),
    merge_sha text CHECK (merge_sha ~ '^[0-9a-f]{40}$'),
    merged_at timestamptz,
    merged_by uuid REFERENCES users(id),
    provider_updated_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((state = 'merged') = (merged_at IS NOT NULL)),
    CHECK (state = 'merged' OR (merge_sha IS NULL AND merged_by IS NULL)),
    UNIQUE (repository_id, number),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, branch_id) REFERENCES branches(workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);
CREATE UNIQUE INDEX pull_requests_open_idx ON pull_requests(branch_id) WHERE state = 'open';
CREATE INDEX pull_requests_branch_idx ON pull_requests(workspace_id, branch_id, id DESC);

CREATE TABLE branch_actions (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    branch_id uuid NOT NULL,
    pull_request_id uuid,
    kind text NOT NULL CHECK (kind IN ('open_pr', 'merge', 'delete')),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'succeeded', 'failed', 'unknown')),
    expected_sha text CHECK (expected_sha ~ '^[0-9a-f]{40}$'),
    method text CHECK (method IN ('merge', 'squash', 'rebase')),
    idempotency_key uuid NOT NULL,
    request_fingerprint bytea NOT NULL CHECK (octet_length(request_fingerprint) = 32),
    error_code text CHECK (char_length(error_code) BETWEEN 1 AND 80),
    requested_by uuid NOT NULL,
    attempted_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((kind = 'merge') = (method IS NOT NULL)),
    CHECK (kind = 'open_pr' OR (pull_request_id IS NOT NULL AND expected_sha IS NOT NULL)),
    UNIQUE (workspace_id, idempotency_key),
    FOREIGN KEY (workspace_id, branch_id) REFERENCES branches(workspace_id, id),
    FOREIGN KEY (workspace_id, pull_request_id) REFERENCES pull_requests(workspace_id, id),
    FOREIGN KEY (workspace_id, requested_by) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE UNIQUE INDEX branch_actions_active_idx ON branch_actions(branch_id) WHERE status IN ('pending', 'unknown');
CREATE INDEX branch_actions_branch_idx ON branch_actions(workspace_id, branch_id, id DESC);

ALTER TABLE request_rate_limits DROP CONSTRAINT request_rate_limits_scope_check;
ALTER TABLE request_rate_limits ADD CONSTRAINT request_rate_limits_scope_check
    CHECK (scope IN ('oauth_start', 'branch_create', 'invitation_create', 'branch_merge'));

-- +goose Down
-- Counters cover one minute and are not worth keeping.
DELETE FROM request_rate_limits WHERE scope = 'branch_merge';
ALTER TABLE request_rate_limits DROP CONSTRAINT request_rate_limits_scope_check;
ALTER TABLE request_rate_limits ADD CONSTRAINT request_rate_limits_scope_check
    CHECK (scope IN ('oauth_start', 'branch_create', 'invitation_create'));
DROP TABLE branch_actions;
DROP TABLE pull_requests;
ALTER TABLE branches DROP CONSTRAINT branches_workspace_id_key;
ALTER TABLE branches DROP COLUMN deleted_at;
