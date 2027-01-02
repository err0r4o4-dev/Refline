-- +goose Up
-- new_work_at is when Refline first learned of commits that were pushed after this merge. It is set once per merge.
ALTER TABLE pull_requests ADD COLUMN new_work_at timestamptz,
    ADD CONSTRAINT pull_requests_new_work_check CHECK (state = 'merged' OR new_work_at IS NULL);
-- The task of the branch has not been moved back yet.
ALTER TABLE branches ADD COLUMN reopen_pending boolean NOT NULL DEFAULT false;
CREATE INDEX branches_reopen_pending_idx ON branches(id) WHERE reopen_pending;

-- +goose Down
DROP INDEX branches_reopen_pending_idx;
ALTER TABLE branches DROP COLUMN reopen_pending;
ALTER TABLE pull_requests DROP CONSTRAINT pull_requests_new_work_check, DROP COLUMN new_work_at;
