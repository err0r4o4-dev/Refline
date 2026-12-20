-- +goose Up
ALTER TABLE tasks ADD COLUMN task_type text CHECK (task_type IN ('feature', 'fix', 'hotfix', 'refactor', 'docs', 'test', 'chore'));

-- +goose Down
ALTER TABLE tasks DROP COLUMN task_type;
