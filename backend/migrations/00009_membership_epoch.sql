-- +goose Up
-- membership_epoch counts GitHub changes that can alter who may access a managed workspace. Webhooks bump it, so every
-- server instance sees the change. roster_synced_epoch is the epoch that the last full roster import started from.
ALTER TABLE github_managed_workspaces
    ADD COLUMN membership_epoch bigint NOT NULL DEFAULT 0,
    ADD COLUMN roster_synced_epoch bigint NOT NULL DEFAULT 0,
    ADD COLUMN roster_synced_at timestamptz;

-- +goose Down
ALTER TABLE github_managed_workspaces
    DROP COLUMN roster_synced_at,
    DROP COLUMN roster_synced_epoch,
    DROP COLUMN membership_epoch;
