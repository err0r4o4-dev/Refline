-- +goose Up
-- The API allows capital letters and dots only in the ID of a task, such as REF-024.2.
ALTER TABLE branch_suggestions DROP CONSTRAINT branch_suggestions_branch_name_check,
    ADD CONSTRAINT branch_suggestions_branch_name_check CHECK (char_length(branch_name) BETWEEN 1 AND 128 AND branch_name ~ '^[A-Za-z0-9][A-Za-z0-9_/.-]*$');
ALTER TABLE branches DROP CONSTRAINT branches_branch_name_check,
    ADD CONSTRAINT branches_branch_name_check CHECK (char_length(branch_name) BETWEEN 1 AND 128 AND branch_name ~ '^[A-Za-z0-9][A-Za-z0-9_/.-]*$');
ALTER TABLE workspaces ALTER COLUMN branch_template SET DEFAULT '{type}/{task_id}-{slug}';
UPDATE workspaces SET branch_template = '{type}/{task_id}-{slug}' WHERE branch_template = '{type}/{slug}';

-- +goose Down
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM branches WHERE branch_name ~ '[A-Z.]') OR EXISTS (SELECT 1 FROM branch_suggestions WHERE branch_name ~ '[A-Z.]') THEN
        RAISE EXCEPTION 'cannot roll back: branch names with a task ID exist';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE branch_suggestions DROP CONSTRAINT branch_suggestions_branch_name_check,
    ADD CONSTRAINT branch_suggestions_branch_name_check CHECK (char_length(branch_name) BETWEEN 1 AND 128 AND branch_name ~ '^[a-z0-9][a-z0-9_/-]*$');
ALTER TABLE branches DROP CONSTRAINT branches_branch_name_check,
    ADD CONSTRAINT branches_branch_name_check CHECK (char_length(branch_name) BETWEEN 1 AND 128 AND branch_name ~ '^[a-z0-9][a-z0-9_/-]*$');
ALTER TABLE workspaces ALTER COLUMN branch_template SET DEFAULT '{type}/{slug}';
-- The previous release rejects every template with a task ID.
UPDATE workspaces SET branch_template = CASE
    WHEN branch_template = '{type}/{task_id}-{slug}' OR strpos(branch_template, '{task_number}') > 0 THEN '{type}/{slug}'
    ELSE replace(branch_template, '{task_id}', '{task_number}') END
WHERE strpos(branch_template, '{task_id}') > 0;
