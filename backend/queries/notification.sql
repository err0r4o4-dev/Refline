-- name: ListNotificationChannels :many
SELECT * FROM notification_channels WHERE workspace_id = $1 ORDER BY provider;

-- name: GetNotificationChannel :one
SELECT * FROM notification_channels WHERE workspace_id = $1 AND provider = $2;

-- name: InsertNotificationChannel :one
INSERT INTO notification_channels (id, workspace_id, provider, sealed_url, events, enabled, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING *;

-- name: UpdateNotificationChannel :one
-- A channel that the provider refused stays marked until it is enabled again or gets another URL.
UPDATE notification_channels SET sealed_url = COALESCE(sqlc.narg(sealed_url), sealed_url),
    url_saved_at = CASE WHEN sqlc.narg(sealed_url)::bytea IS NULL THEN url_saved_at ELSE now() END,
    events = sqlc.arg(events), enabled = sqlc.arg(enabled),
    disabled_reason = CASE WHEN sqlc.arg(enabled) OR sqlc.narg(sealed_url)::bytea IS NOT NULL THEN NULL ELSE disabled_reason END, updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) RETURNING *;

-- name: DeleteNotificationChannel :one
DELETE FROM notification_channels WHERE workspace_id = $1 AND provider = $2 RETURNING id;

-- name: DisableNotificationChannel :execrows
-- The URL is compared, because an attempt with an old URL says nothing about its replacement.
UPDATE notification_channels SET enabled = false, disabled_reason = sqlc.arg(reason)::text, updated_at = now()
WHERE id = sqlc.arg(id) AND sealed_url = sqlc.arg(sealed_url);

-- name: EnqueueNotification :exec
-- One row per channel that wants the event. A repeated event keeps the first row. The lock waits for a removal of the
-- channel and then skips it. Otherwise the foreign key would fail and undo the event itself.
INSERT INTO notification_deliveries (workspace_id, channel_id, dedupe_key, event, payload)
SELECT p.workspace_id, c.id, sqlc.arg(event)::text || ':' || p.id || CASE WHEN sqlc.arg(event)::text = 'merged' THEN '' ELSE ':' || p.head_sha END, sqlc.arg(event)::text,
    jsonb_build_object('owner', r.owner_name, 'repository', r.repo_name, 'branch', b.branch_name, 'base', b.base_branch, 'number', p.number,
        'task_prefix', w.task_prefix, 'task_number', t.task_number, 'title', t.title)
FROM pull_requests p
JOIN notification_channels c ON c.workspace_id = p.workspace_id AND c.enabled AND sqlc.arg(event)::text = ANY(c.events)
JOIN branches b ON b.workspace_id = p.workspace_id AND b.id = p.branch_id
JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id
JOIN repositories r ON r.workspace_id = p.workspace_id AND r.id = p.repository_id
JOIN workspaces w ON w.id = p.workspace_id AND w.archived_at IS NULL
WHERE p.id = sqlc.arg(pull_request_id)
FOR KEY SHARE OF c
ON CONFLICT (channel_id, dedupe_key) DO NOTHING;

-- name: OpenPullRequestsWithHead :many
SELECT p.id FROM pull_requests p
JOIN repositories r ON r.workspace_id = p.workspace_id AND r.id = p.repository_id
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE i.github_installation_id = sqlc.arg(github_installation_id) AND r.github_repo_id = sqlc.arg(github_repo_id)
AND i.state = 'active' AND r.state = 'active' AND p.state = 'open' AND p.head_sha = sqlc.arg(head_sha)
ORDER BY p.id;

-- name: ClaimNotificationDeliveries :many
-- New deliveries come before retries. The next attempt time is the lease that keeps other instances away.
WITH due AS MATERIALIZED (
    SELECT d.id FROM notification_deliveries d
    JOIN notification_channels c ON c.id = d.channel_id AND c.enabled AND d.event = ANY(c.events)
    JOIN workspaces w ON w.id = d.workspace_id AND w.archived_at IS NULL
    WHERE d.status = 'pending' AND d.attempts < 3 AND d.next_attempt_at <= now() AND d.created_at > now() - interval '24 hours'
    ORDER BY d.attempts, d.id LIMIT 4 FOR UPDATE OF d SKIP LOCKED
)
UPDATE notification_deliveries d SET attempts = d.attempts + 1, next_attempt_at = now() + interval '1 minute', updated_at = now()
FROM due, notification_channels c
WHERE d.id = due.id AND c.id = d.channel_id
RETURNING d.id, d.event, d.payload, d.attempts, c.id AS channel_id, c.provider, c.sealed_url;

-- name: FinishNotificationDelivery :exec
UPDATE notification_deliveries SET status = sqlc.arg(status), next_attempt_at = now() + sqlc.arg(delay_seconds)::int * interval '1 second', updated_at = now()
WHERE id = sqlc.arg(id) AND status = 'pending' AND attempts = sqlc.arg(attempts);

-- name: ExpireNotificationDeliveries :exec
UPDATE notification_deliveries SET status = 'failed', updated_at = now()
WHERE id IN (
    SELECT id FROM notification_deliveries
    WHERE status = 'pending' AND (created_at <= now() - interval '24 hours' OR (attempts >= 3 AND next_attempt_at <= now()))
    FOR UPDATE SKIP LOCKED
);

-- name: PurgeNotificationDeliveries :exec
DELETE FROM notification_deliveries WHERE id IN (
    SELECT id FROM notification_deliveries WHERE created_at < now() - interval '30 days' FOR UPDATE SKIP LOCKED
);
