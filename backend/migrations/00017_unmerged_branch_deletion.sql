-- +goose Up
-- A branch that was never merged can be deleted. Its action has no pull request but still names the commit that was deleted.
ALTER TABLE branch_actions DROP CONSTRAINT branch_actions_check1;
ALTER TABLE branch_actions ADD CONSTRAINT branch_actions_target_check
    CHECK (kind = 'open_pr' OR (expected_sha IS NOT NULL AND (kind = 'delete' OR pull_request_id IS NOT NULL)));

-- +goose Down
-- The old check has no place for these actions. The branches keep deleted_at.
DELETE FROM branch_actions WHERE kind = 'delete' AND pull_request_id IS NULL;
ALTER TABLE branch_actions DROP CONSTRAINT branch_actions_target_check;
ALTER TABLE branch_actions ADD CONSTRAINT branch_actions_check1
    CHECK (kind = 'open_pr' OR (pull_request_id IS NOT NULL AND expected_sha IS NOT NULL));
