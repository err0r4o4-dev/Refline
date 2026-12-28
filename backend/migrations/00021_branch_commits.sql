-- +goose Up
-- has_commits is true once GitHub reported a commit that the base branch does not have. It never becomes false again.
-- commits_checked_at limits how often GitHub is asked. Existing branches start without a result.
ALTER TABLE branches
    ADD COLUMN has_commits boolean NOT NULL DEFAULT false,
    ADD COLUMN commits_checked_at timestamptz;

-- +goose Down
ALTER TABLE branches DROP COLUMN commits_checked_at, DROP COLUMN has_commits;
