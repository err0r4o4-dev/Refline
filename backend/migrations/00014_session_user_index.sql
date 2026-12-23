-- +goose Up
-- Signing in and out looks for a user's other live sessions.
CREATE INDEX sessions_user_idx ON sessions(user_id) WHERE revoked_at IS NULL;

-- +goose Down
DROP INDEX sessions_user_idx;
