-- +goose Up
DROP TABLE task_labels;
DROP TABLE labels;

-- +goose Down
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
