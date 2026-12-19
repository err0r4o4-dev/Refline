-- name: UpsertUser :one
INSERT INTO users (id, github_id, username, avatar_url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (github_id) DO UPDATE SET username = EXCLUDED.username, avatar_url = EXCLUDED.avatar_url, updated_at = now()
RETURNING *;

-- name: InsertSession :exec
INSERT INTO sessions (id, user_id, token_hash, created_at, last_seen_at, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(created_at), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = statement_timestamp()
WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: TouchSession :one
WITH active AS (
    UPDATE sessions SET last_seen_at = GREATEST(last_seen_at, statement_timestamp())
    WHERE token_hash = $1 AND revoked_at IS NULL
      AND expires_at > statement_timestamp()
      AND last_seen_at > statement_timestamp() - INTERVAL '24 hours'
    RETURNING user_id, expires_at, last_seen_at
)
SELECT users.id, users.github_id, users.username, users.avatar_url, users.theme, active.expires_at, active.last_seen_at
FROM active JOIN users ON users.id = active.user_id;

-- name: UpdateUserTheme :one
UPDATE users SET theme = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: DeleteExpiredOAuthStates :exec
DELETE FROM oauth_states WHERE expires_at <= statement_timestamp();

-- name: InsertOAuthState :exec
INSERT INTO oauth_states (state_hash, browser_hash, return_path, expires_at) VALUES ($1, $2, $3, $4);

-- name: ConsumeOAuthState :one
DELETE FROM oauth_states
WHERE state_hash = $1 AND browser_hash = $2 AND expires_at > statement_timestamp()
RETURNING return_path;

-- name: DeleteStaleSessions :exec
DELETE FROM sessions WHERE expires_at <= statement_timestamp() - INTERVAL '30 days';
