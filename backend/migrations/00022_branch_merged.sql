-- +goose Up
-- merged_at is the time at which Refline found that the base branch has all commits of the branch without a merged pull
-- request. It becomes null again when the branch gets new commits.
ALTER TABLE branches ADD COLUMN merged_at timestamptz;

-- +goose Down
ALTER TABLE branches DROP COLUMN merged_at;
