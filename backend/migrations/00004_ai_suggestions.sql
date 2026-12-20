-- +goose Up
CREATE TABLE ai_requests (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    task_id uuid NOT NULL,
    actor_id uuid NOT NULL,
    model text NOT NULL CHECK (char_length(model) BETWEEN 1 AND 128),
    quota_date date NOT NULL DEFAULT (now() AT TIME ZONE 'UTC')::date,
    status text NOT NULL DEFAULT 'reserved' CHECK (status IN ('reserved', 'success', 'failed', 'unknown')),
    started_at timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    CHECK ((status = 'reserved') = (completed_at IS NULL)),
    FOREIGN KEY (workspace_id, task_id) REFERENCES tasks(workspace_id, id),
    FOREIGN KEY (workspace_id, actor_id) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX ai_requests_quota_idx ON ai_requests(workspace_id, quota_date);

CREATE TABLE branch_suggestions (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    task_id uuid NOT NULL,
    repository_id uuid NOT NULL,
    base_branch text NOT NULL CHECK (char_length(base_branch) BETWEEN 1 AND 255),
    branch_name text NOT NULL CHECK (char_length(branch_name) BETWEEN 1 AND 128 AND branch_name ~ '^[a-z0-9][a-z0-9_/-]*$'),
    model text NOT NULL CHECK (char_length(model) BETWEEN 1 AND 128),
    created_by uuid NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (workspace_id, task_id) REFERENCES tasks(workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id),
    FOREIGN KEY (workspace_id, created_by) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX branch_suggestions_task_idx ON branch_suggestions(workspace_id, task_id);

-- +goose Down
DROP TABLE branch_suggestions;
DROP TABLE ai_requests;
