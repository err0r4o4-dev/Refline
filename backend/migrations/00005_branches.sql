-- +goose Up
CREATE TABLE branches (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    task_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    base_branch text NOT NULL CHECK (char_length(base_branch) BETWEEN 1 AND 255),
    base_sha text NOT NULL CHECK (base_sha ~ '^[0-9a-f]{40}$'),
    branch_name text NOT NULL CHECK (char_length(branch_name) BETWEEN 1 AND 128 AND branch_name ~ '^[a-z0-9][a-z0-9_/-]*$'),
    idempotency_key uuid NOT NULL,
    request_fingerprint bytea NOT NULL CHECK (octet_length(request_fingerprint) = 32),
    status text NOT NULL CHECK (status IN ('pending', 'created', 'failed', 'conflict', 'unknown')),
    created_by uuid NOT NULL,
    attempted_at timestamptz NOT NULL DEFAULT now(),
    remote_sha text CHECK (remote_sha ~ '^[0-9a-f]{40}$'),
    error_code text CHECK (char_length(error_code) BETWEEN 1 AND 80),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((status = 'created') = (remote_sha IS NOT NULL)),
    CHECK (status <> 'created' OR remote_sha = base_sha),
    UNIQUE (repository_id, branch_name),
    UNIQUE (workspace_id, idempotency_key),
    FOREIGN KEY (workspace_id, task_id) REFERENCES tasks(workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id),
    FOREIGN KEY (workspace_id, created_by) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX branches_task_idx ON branches(workspace_id, task_id, id);
CREATE INDEX branches_workspace_idx ON branches(workspace_id, id);
CREATE INDEX branches_status_idx ON branches(workspace_id, status, id);
CREATE INDEX branches_actor_idx ON branches(workspace_id, created_by);

-- +goose Down
DROP TABLE branches;
