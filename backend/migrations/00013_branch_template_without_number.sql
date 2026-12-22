-- +goose Up
ALTER TABLE workspaces ALTER COLUMN branch_template SET DEFAULT '{type}/{slug}';
UPDATE workspaces SET branch_template = '{type}/{slug}' WHERE branch_template = '{type}/{task_number}-{slug}';

-- +goose Down
-- The previous release rejects every template without a task number.
ALTER TABLE workspaces ALTER COLUMN branch_template SET DEFAULT '{type}/{task_number}-{slug}';
UPDATE workspaces SET branch_template = '{type}/{task_number}-{slug}' WHERE strpos(branch_template, '{task_number}') = 0;
