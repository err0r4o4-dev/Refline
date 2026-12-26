-- +goose Up
ALTER TABLE tasks DROP CONSTRAINT tasks_status_check;
ALTER TABLE tasks ADD CONSTRAINT tasks_status_check CHECK (status IN ('todo', 'in_progress', 'merged', 'done'));

-- CI of the merge commit. It stays empty for pull requests that were merged before this migration.
ALTER TABLE pull_requests
    ADD COLUMN merge_checks text CHECK (merge_checks IN ('waiting', 'failed', 'passed', 'none', 'unavailable')),
    ADD COLUMN merge_checks_at timestamptz,
    ADD COLUMN merge_move_pending boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT pull_requests_merge_checks_state_check CHECK (state = 'merged' OR (merge_checks IS NULL AND merge_checks_at IS NULL AND NOT merge_move_pending));

-- Finds the merges of a commit when its CI reports a result.
CREATE INDEX pull_requests_merge_checks_idx ON pull_requests(repository_id, merge_sha) WHERE merge_checks IS NOT NULL;
CREATE INDEX pull_requests_move_pending_idx ON pull_requests(id) WHERE merge_move_pending;

-- +goose Down
UPDATE tasks SET status = 'in_progress', version = version + 1, updated_at = now() WHERE status = 'merged';
ALTER TABLE tasks DROP CONSTRAINT tasks_status_check;
ALTER TABLE tasks ADD CONSTRAINT tasks_status_check CHECK (status IN ('todo', 'in_progress', 'done'));
DROP INDEX pull_requests_move_pending_idx;
DROP INDEX pull_requests_merge_checks_idx;
ALTER TABLE pull_requests DROP CONSTRAINT pull_requests_merge_checks_state_check,
    DROP COLUMN merge_move_pending, DROP COLUMN merge_checks_at, DROP COLUMN merge_checks;
