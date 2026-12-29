-- +goose Up
-- work_sha is the newest commit of the branch that GitHub reported and that the base branch did not have. A branch counts
-- as merged without a pull request only when its base has this commit.
ALTER TABLE branches ADD COLUMN work_sha text CONSTRAINT branches_work_sha_check CHECK (work_sha ~ '^[0-9a-f]{40}$');

-- +goose Down
ALTER TABLE branches DROP COLUMN work_sha;
