-- +goose Up
-- Marks non-owner workspace roles set explicitly in Refline or through an accepted invitation so GitHub synchronization keeps them.
ALTER TABLE workspace_members
    ADD COLUMN role_customized boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT workspace_members_owner_role_not_customized CHECK (NOT role_customized OR role <> 'owner');

-- +goose Down
ALTER TABLE workspace_members
    DROP CONSTRAINT workspace_members_owner_role_not_customized,
    DROP COLUMN role_customized;
