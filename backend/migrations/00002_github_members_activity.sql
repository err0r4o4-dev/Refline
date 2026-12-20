-- +goose Up
-- Tokens are AES-256-GCM ciphertext bound to the user and token kind. Plaintext never reaches the database.
CREATE TABLE github_user_tokens (
    user_id uuid PRIMARY KEY REFERENCES users(id),
    access_token bytea NOT NULL,
    access_expires_at timestamptz,
    refresh_token bytea,
    refresh_expires_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE github_installations (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    github_installation_id bigint NOT NULL CHECK (github_installation_id > 0),
    state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'unavailable', 'disconnected')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, github_installation_id),
    UNIQUE (workspace_id, id)
);
CREATE INDEX github_installations_github_idx ON github_installations(github_installation_id);

CREATE TABLE repositories (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    installation_id uuid NOT NULL,
    github_repo_id bigint NOT NULL CHECK (github_repo_id > 0),
    owner_name text NOT NULL CHECK (char_length(owner_name) BETWEEN 1 AND 100),
    repo_name text NOT NULL CHECK (char_length(repo_name) BETWEEN 1 AND 100),
    default_branch text CHECK (char_length(default_branch) BETWEEN 1 AND 255),
    state text NOT NULL DEFAULT 'active' CHECK (state IN ('active', 'unavailable', 'disconnected')),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, github_repo_id),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, installation_id) REFERENCES github_installations(workspace_id, id)
);
CREATE INDEX repositories_state_idx ON repositories(workspace_id, state);
CREATE INDEX repositories_github_idx ON repositories(github_repo_id);
CREATE INDEX repositories_installation_idx ON repositories(workspace_id, installation_id);

CREATE TABLE invitations (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    github_user_id bigint NOT NULL CHECK (github_user_id > 0),
    github_username text NOT NULL CHECK (char_length(github_username) BETWEEN 1 AND 100),
    role text NOT NULL CHECK (role IN ('admin', 'member', 'viewer')),
    invited_by uuid NOT NULL REFERENCES users(id),
    status text NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'accepted', 'expired', 'revoked')),
    idempotency_key uuid NOT NULL,
    request_fingerprint bytea NOT NULL CHECK (octet_length(request_fingerprint) = 32),
    expires_at timestamptz NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, idempotency_key),
    UNIQUE (workspace_id, id),
    CHECK (expires_at = created_at + INTERVAL '168 hours')
);
CREATE UNIQUE INDEX invitations_one_pending ON invitations(workspace_id, github_user_id) WHERE status = 'pending';
CREATE INDEX invitations_status_idx ON invitations(workspace_id, status, expires_at);
CREATE INDEX invitations_target_idx ON invitations(github_user_id, status);
CREATE INDEX invitations_invited_by_idx ON invitations(invited_by);

CREATE TABLE invitation_repositories (
    workspace_id uuid NOT NULL,
    invitation_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    requested_permission text NOT NULL CHECK (requested_permission IN ('pull', 'push')),
    provider_invitation_id bigint CHECK (provider_invitation_id > 0),
    state text NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'granted', 'failed', 'unknown', 'revoked')),
    -- Set before the provider call. A pending row with an attempt and no provider ID has an unrecorded outcome.
    attempted_at timestamptz,
    updated_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (invitation_id, repository_id),
    FOREIGN KEY (workspace_id, invitation_id) REFERENCES invitations(workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);
CREATE INDEX invitation_repositories_invitation_idx ON invitation_repositories(workspace_id, invitation_id);
CREATE INDEX invitation_repositories_repository_idx ON invitation_repositories(workspace_id, repository_id);

CREATE TABLE activity_logs (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    actor_id uuid REFERENCES users(id),
    action text NOT NULL CHECK (char_length(action) BETWEEN 1 AND 100),
    resource_type text NOT NULL CHECK (char_length(resource_type) BETWEEN 1 AND 80),
    resource_id uuid,
    -- Set when the event names a repository, so readers without access to it can be excluded.
    repository_id uuid,
    outcome text NOT NULL CHECK (outcome IN ('success', 'failure', 'pending')),
    metadata jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(metadata) = 'object'),
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id)
);
CREATE INDEX activity_logs_workspace_idx ON activity_logs(workspace_id, id DESC);
CREATE INDEX activity_logs_repository_idx ON activity_logs(workspace_id, repository_id);
CREATE INDEX activity_logs_actor_idx ON activity_logs(actor_id);

-- A row exists only when the delivery was fully processed in the same transaction.
CREATE TABLE github_webhook_deliveries (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    delivery_id text NOT NULL UNIQUE CHECK (char_length(delivery_id) BETWEEN 1 AND 128),
    event_type text NOT NULL CHECK (char_length(event_type) BETWEEN 1 AND 80),
    processed_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE github_webhook_deliveries;
DROP TABLE activity_logs;
DROP TABLE invitation_repositories;
DROP TABLE invitations;
DROP TABLE repositories;
DROP TABLE github_installations;
DROP TABLE github_user_tokens;
