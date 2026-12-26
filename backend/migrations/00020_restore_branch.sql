-- +goose Up
-- deleted_sha is the commit that the branch had when it was deleted, or null when it is not certain.
-- A branch that exists has none, so an API that does not know the column always leaves it null when it deletes.
-- A restore that is running holds the name of the branch.
ALTER TABLE branches
    ADD COLUMN deleted_sha text CONSTRAINT branches_deleted_sha_check CHECK (deleted_sha ~ '^[0-9a-f]{40}$'),
    ADD COLUMN restoring boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT branches_deleted_sha_state_check CHECK (deleted_sha IS NULL OR deleted_at IS NOT NULL),
    ADD CONSTRAINT branches_restoring_check CHECK (NOT restoring OR deleted_at IS NOT NULL);
DROP INDEX branches_active_name_idx;
CREATE UNIQUE INDEX branches_active_name_idx ON branches(repository_id, branch_name) WHERE deleted_at IS NULL OR restoring;

ALTER TABLE branch_actions DROP CONSTRAINT branch_actions_kind_check;
ALTER TABLE branch_actions ADD CONSTRAINT branch_actions_kind_check CHECK (kind IN ('open_pr', 'merge', 'delete', 'restore'));
ALTER TABLE branch_actions DROP CONSTRAINT branch_actions_target_check;
ALTER TABLE branch_actions ADD CONSTRAINT branch_actions_target_check
    CHECK (kind = 'open_pr' OR (expected_sha IS NOT NULL AND (kind IN ('delete', 'restore') OR pull_request_id IS NOT NULL)));

-- GitHub confirmed the commit that was merged. The commit of an earlier unmerged deletion can be older than the last one.
UPDATE branches b SET deleted_sha = p.head_sha
FROM branch_actions a JOIN pull_requests p ON p.workspace_id = a.workspace_id AND p.id = a.pull_request_id
WHERE a.workspace_id = b.workspace_id AND a.branch_id = b.id AND b.deleted_at IS NOT NULL
AND a.kind = 'delete' AND a.status = 'succeeded' AND p.state = 'merged' AND p.head_sha = a.expected_sha
AND NOT EXISTS (SELECT 1 FROM branch_actions later WHERE later.workspace_id = a.workspace_id AND later.branch_id = a.branch_id
    AND later.kind = 'delete' AND later.status = 'succeeded' AND later.id > a.id);

-- +goose Down
-- The old checks have no place for these actions. Restored branches stay restored.
DELETE FROM branch_actions WHERE kind = 'restore';
ALTER TABLE branch_actions DROP CONSTRAINT branch_actions_target_check;
ALTER TABLE branch_actions ADD CONSTRAINT branch_actions_target_check
    CHECK (kind = 'open_pr' OR (expected_sha IS NOT NULL AND (kind = 'delete' OR pull_request_id IS NOT NULL)));
ALTER TABLE branch_actions DROP CONSTRAINT branch_actions_kind_check;
ALTER TABLE branch_actions ADD CONSTRAINT branch_actions_kind_check CHECK (kind IN ('open_pr', 'merge', 'delete'));
DROP INDEX branches_active_name_idx;
CREATE UNIQUE INDEX branches_active_name_idx ON branches(repository_id, branch_name) WHERE deleted_at IS NULL;
ALTER TABLE branches DROP CONSTRAINT branches_restoring_check, DROP CONSTRAINT branches_deleted_sha_state_check, DROP COLUMN restoring, DROP COLUMN deleted_sha;
