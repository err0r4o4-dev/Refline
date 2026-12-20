-- +goose Up
CREATE TABLE github_managed_workspaces (
    workspace_id uuid PRIMARY KEY REFERENCES workspaces(id)
);
-- Existing workspaces stay manually managed; an owner opts in explicitly.

ALTER TABLE users ADD COLUMN has_signed_in boolean NOT NULL DEFAULT false;
UPDATE users SET has_signed_in = true;

-- +goose Down
ALTER TABLE users DROP COLUMN has_signed_in;
DROP TABLE github_managed_workspaces;
