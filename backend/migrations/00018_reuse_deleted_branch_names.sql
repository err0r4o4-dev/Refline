-- +goose Up
-- A deleted branch releases its name.
ALTER TABLE branches DROP CONSTRAINT branches_repository_id_branch_name_key;
CREATE UNIQUE INDEX branches_active_name_idx ON branches(repository_id, branch_name) WHERE deleted_at IS NULL;

-- +goose Down
-- The old constraint also covers deleted branches, so it cannot return once a name was used again.
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM branches GROUP BY repository_id, branch_name HAVING count(*) > 1) THEN
        RAISE EXCEPTION 'Cannot roll back: the name of a deleted branch was used again';
    END IF;
END $$;
-- +goose StatementEnd
DROP INDEX branches_active_name_idx;
ALTER TABLE branches ADD CONSTRAINT branches_repository_id_branch_name_key UNIQUE (repository_id, branch_name);
