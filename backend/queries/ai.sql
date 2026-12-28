-- name: ReserveAIRequest :execrows
INSERT INTO ai_requests (id, workspace_id, task_id, actor_id, model, quota_date, started_at)
SELECT sqlc.arg(id), sqlc.arg(workspace_id), sqlc.arg(task_id), sqlc.arg(actor_id), sqlc.arg(model), (statement_timestamp() AT TIME ZONE 'UTC')::date, statement_timestamp()
WHERE (SELECT count(*) FROM ai_requests WHERE workspace_id = sqlc.arg(workspace_id) AND quota_date = (statement_timestamp() AT TIME ZONE 'UTC')::date) < sqlc.arg(daily_limit)::int;

-- name: FinishAIRequest :execrows
UPDATE ai_requests SET status = sqlc.arg(status), completed_at = now()
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND status = 'reserved';

-- name: FinishRateLimitedAIRequest :execrows
UPDATE ai_requests SET status = 'failed', completed_at = now(), retry_after = sqlc.arg(retry_after)
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND status = 'reserved';

-- name: LockGlobalAIQuota :exec
SELECT pg_advisory_xact_lock(728344912);

-- name: ExpireAIReservations :exec
UPDATE ai_requests SET status = 'unknown', completed_at = statement_timestamp()
WHERE status = 'reserved' AND started_at <= statement_timestamp() - interval '2 minutes';

-- name: CheckGlobalAIQuota :one
SELECT
    (SELECT count(*) FROM ai_requests WHERE quota_date = (statement_timestamp() AT TIME ZONE 'UTC')::date) < sqlc.arg(global_limit)::int
    AND (SELECT count(*) FROM ai_requests AS requests WHERE requests.actor_id = sqlc.arg(actor_id) AND started_at > statement_timestamp() - interval '1 minute') < 5
    AND (SELECT count(*) FROM ai_requests WHERE status IN ('reserved', 'unknown') AND started_at > statement_timestamp() - interval '2 minutes') < 2
    AND NOT EXISTS (SELECT 1 FROM ai_requests AS requests WHERE requests.task_id = sqlc.arg(task_id) AND status IN ('reserved', 'unknown') AND started_at > statement_timestamp() - interval '2 minutes')
    AND NOT EXISTS (SELECT 1 FROM ai_requests WHERE retry_after > statement_timestamp()) AS allowed;

-- name: InsertBranchSuggestion :one
INSERT INTO branch_suggestions (id, workspace_id, task_id, repository_id, base_branch, branch_name, model, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;

-- name: ListTaskUsedBranchNames :many
SELECT used.branch_name
FROM (
    SELECT bs.branch_name, bs.created_at AS seen_at
    FROM branch_suggestions AS bs
    WHERE bs.workspace_id = sqlc.arg(workspace_id) AND bs.task_id = sqlc.arg(task_id)
    UNION ALL
    SELECT b.branch_name, b.created_at AS seen_at
    FROM branches AS b
    WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.task_id = sqlc.arg(task_id)
) AS used
GROUP BY used.branch_name
ORDER BY max(used.seen_at) DESC, used.branch_name ASC
LIMIT 25;
