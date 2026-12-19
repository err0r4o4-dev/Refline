-- +goose Up
CREATE TABLE tasks (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    repository_id uuid NOT NULL,
    task_number bigint NOT NULL CHECK (task_number BETWEEN 1 AND 9007199254740991),
    title text NOT NULL CHECK (char_length(title) BETWEEN 1 AND 160 AND btrim(title) <> ''),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) <= 6000),
    status text NOT NULL DEFAULT 'todo' CHECK (status IN ('todo', 'in_progress', 'done')),
    priority text NOT NULL DEFAULT 'medium' CHECK (priority IN ('urgent', 'high', 'medium', 'low')),
    due_date date,
    position bigint NOT NULL,
    version bigint NOT NULL DEFAULT 1 CHECK (version BETWEEN 1 AND 9007199254740991),
    created_by uuid NOT NULL REFERENCES users(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    archived_at timestamptz,
    UNIQUE (workspace_id, task_number),
    UNIQUE (workspace_id, id),
    FOREIGN KEY (workspace_id, repository_id) REFERENCES repositories(workspace_id, id),
    FOREIGN KEY (workspace_id, created_by) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX tasks_board_idx ON tasks(workspace_id, repository_id, status, position, id) WHERE archived_at IS NULL;
CREATE INDEX tasks_updated_idx ON tasks(workspace_id, updated_at);
CREATE INDEX tasks_due_idx ON tasks(workspace_id, due_date) WHERE archived_at IS NULL;

CREATE TABLE task_assignees (
    workspace_id uuid NOT NULL,
    task_id uuid NOT NULL,
    user_id uuid NOT NULL,
    assigned_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (task_id, user_id),
    FOREIGN KEY (workspace_id, task_id) REFERENCES tasks(workspace_id, id),
    FOREIGN KEY (workspace_id, user_id) REFERENCES workspace_members(workspace_id, user_id)
);
CREATE INDEX task_assignees_member_idx ON task_assignees(workspace_id, user_id);

CREATE TABLE labels (
    id uuid PRIMARY KEY CHECK (uuid_extract_version(id) IS NOT DISTINCT FROM 7),
    workspace_id uuid NOT NULL REFERENCES workspaces(id),
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 60 AND btrim(name) <> ''),
    color text NOT NULL CHECK (color ~ '^#[0-9a-fA-F]{6}$'),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (workspace_id, id)
);
CREATE UNIQUE INDEX labels_normalized_name_idx ON labels(workspace_id, lower(btrim(name)));

CREATE TABLE task_labels (
    workspace_id uuid NOT NULL,
    task_id uuid NOT NULL,
    label_id uuid NOT NULL,
    PRIMARY KEY (task_id, label_id),
    FOREIGN KEY (workspace_id, task_id) REFERENCES tasks(workspace_id, id),
    FOREIGN KEY (workspace_id, label_id) REFERENCES labels(workspace_id, id) ON DELETE CASCADE
);
CREATE INDEX task_labels_label_idx ON task_labels(workspace_id, label_id);

-- +goose Down
DROP TABLE task_labels;
DROP TABLE labels;
DROP TABLE task_assignees;
DROP TABLE tasks;
