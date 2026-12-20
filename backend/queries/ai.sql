-- name: ReserveAIRequest :execrows
INSERT INTO ai_requests (id, workspace_id, task_id, actor_id, model, quota_date, started_at)
SELECT sqlc.arg(id), sqlc.arg(workspace_id), sqlc.arg(task_id), sqlc.arg(actor_id), sqlc.arg(model), (statement_timestamp() AT TIME ZONE 'UTC')::date, statement_timestamp()
WHERE (SELECT count(*) FROM ai_requests WHERE workspace_id = sqlc.arg(workspace_id) AND quota_date = (statement_timestamp() AT TIME ZONE 'UTC')::date) < sqlc.arg(daily_limit)::int;

-- name: FinishAIRequest :execrows
UPDATE ai_requests SET status = sqlc.arg(status), completed_at = now()
WHERE id = sqlc.arg(id) AND workspace_id = sqlc.arg(workspace_id) AND status = 'reserved';

-- name: InsertBranchSuggestion :one
INSERT INTO branch_suggestions (id, workspace_id, task_id, repository_id, base_branch, branch_name, model, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8) RETURNING *;
