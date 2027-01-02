-- name: UpsertUser :one
INSERT INTO users (id, github_id, username, avatar_url)
VALUES ($1, $2, $3, $4)
ON CONFLICT (github_id) DO UPDATE SET username = EXCLUDED.username, avatar_url = EXCLUDED.avatar_url, updated_at = now()
RETURNING *;

-- name: UpsertUsers :many
-- Rows are written in github_id order. Concurrent rosters that share people then lock them in one order and cannot deadlock.
INSERT INTO users (id, github_id, username, avatar_url)
SELECT r.id, r.github_id, r.username, NULLIF(r.avatar_url, '')
FROM (SELECT unnest(sqlc.arg(ids)::uuid[]) AS id, unnest(sqlc.arg(github_ids)::bigint[]) AS github_id,
    unnest(sqlc.arg(usernames)::text[]) AS username, unnest(sqlc.arg(avatar_urls)::text[]) AS avatar_url) r
ORDER BY r.github_id
ON CONFLICT (github_id) DO UPDATE SET username = EXCLUDED.username, avatar_url = EXCLUDED.avatar_url, updated_at = now()
RETURNING id, github_id;

-- name: InsertSession :exec
INSERT INTO sessions (id, user_id, token_hash, created_at, last_seen_at, expires_at)
VALUES (sqlc.arg(id), sqlc.arg(user_id), sqlc.arg(token_hash), sqlc.arg(created_at), sqlc.arg(created_at), sqlc.arg(expires_at));

-- name: RevokeSession :exec
UPDATE sessions SET revoked_at = statement_timestamp()
WHERE token_hash = $1 AND revoked_at IS NULL;

-- name: TouchSession :one
-- Activity is written at most once a minute, so ordinary requests only read the session. An idle session can therefore
-- expire up to one minute early, never late.
WITH active AS (
    SELECT s.id, s.user_id, s.expires_at, s.last_seen_at FROM sessions s
    WHERE s.token_hash = $1 AND s.revoked_at IS NULL
      AND s.expires_at > statement_timestamp()
      AND s.last_seen_at > statement_timestamp() - INTERVAL '24 hours'
), touched AS (
    UPDATE sessions SET last_seen_at = GREATEST(sessions.last_seen_at, statement_timestamp()) FROM active
    WHERE sessions.id = active.id AND active.last_seen_at < statement_timestamp() - INTERVAL '1 minute'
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

-- name: LockSessionUser :one
-- The lock excludes a sign-in, which updates the user, but not foreign-key checks: a sign-out can wait for a token renewal,
-- and nobody who records what the user did may wait with it.
SELECT users.id FROM users JOIN sessions ON sessions.user_id = users.id
WHERE sessions.token_hash = $1 FOR NO KEY UPDATE OF users;

-- name: UpsertGitHubToken :exec
INSERT INTO github_user_tokens (user_id, access_token, access_expires_at, refresh_token, refresh_expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id) DO UPDATE SET access_token = EXCLUDED.access_token, access_expires_at = EXCLUDED.access_expires_at,
    refresh_token = EXCLUDED.refresh_token, refresh_expires_at = EXCLUDED.refresh_expires_at, updated_at = now();

-- name: GetGitHubToken :one
SELECT * FROM github_user_tokens WHERE user_id = $1;

-- name: SampleGitHubToken :one
-- Any stored token can prove that TOKEN_ENCRYPTION_KEY belongs to this database.
SELECT * FROM github_user_tokens ORDER BY updated_at DESC LIMIT 1;

-- name: LockGitHubToken :one
SELECT * FROM github_user_tokens WHERE user_id = $1 FOR UPDATE;

-- name: DeleteGitHubToken :exec
DELETE FROM github_user_tokens WHERE user_id = $1;

-- name: DeleteGitHubTokenByGitHubID :exec
DELETE FROM github_user_tokens USING users WHERE users.id = github_user_tokens.user_id AND users.github_id = $1;

-- name: DeleteUnusedGitHubToken :exec
DELETE FROM github_user_tokens t WHERE t.user_id = $1 AND NOT EXISTS (
    SELECT 1 FROM sessions s WHERE s.user_id = t.user_id AND s.revoked_at IS NULL
      AND s.expires_at > statement_timestamp() AND s.last_seen_at > statement_timestamp() - INTERVAL '24 hours');

-- name: DeleteUnusedGitHubTokens :exec
DELETE FROM github_user_tokens t WHERE t.updated_at < statement_timestamp() - INTERVAL '5 minutes' AND NOT EXISTS (
    SELECT 1 FROM sessions s WHERE s.user_id = t.user_id AND s.revoked_at IS NULL
      AND s.expires_at > statement_timestamp() AND s.last_seen_at > statement_timestamp() - INTERVAL '24 hours');
