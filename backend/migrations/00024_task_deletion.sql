-- +goose Up
-- A deleted task stays archived and no list shows it again. Its branches, pull requests and AI requests keep their task.
ALTER TABLE tasks ADD COLUMN deleted_at timestamptz CONSTRAINT tasks_deleted_at_check CHECK (deleted_at IS NULL OR archived_at IS NOT NULL);

-- +goose Down
ALTER TABLE tasks DROP COLUMN deleted_at;
