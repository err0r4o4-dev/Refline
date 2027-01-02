-- name: ReserveBranch :one
INSERT INTO branches (id, workspace_id, task_id, repository_id, base_branch, base_sha, branch_name, idempotency_key, request_fingerprint, status, created_by)
VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,'pending',$10)
ON CONFLICT DO NOTHING RETURNING *;

-- name: NextBranchSequence :one
-- Deleted branches keep their number. Only the sequence of a task ID puts a dot in a name.
SELECT (GREATEST(count(*), max(substring(branch_name FROM '\.([0-9]{1,6})')::bigint)) + 1)::bigint AS sequence
FROM branches WHERE workspace_id = $1 AND task_id = $2 AND status IN ('pending', 'created', 'unknown');

-- name: GetBranchByKey :one
SELECT * FROM branches WHERE workspace_id = $1 AND idempotency_key = $2;

-- name: GetBranch :one
SELECT * FROM branches WHERE workspace_id = $1 AND id = $2;

-- name: LockBranch :one
SELECT * FROM branches WHERE workspace_id = $1 AND id = $2 FOR UPDATE;

-- name: FindMemberBranch :one
SELECT b.* FROM branches b JOIN workspace_members m ON m.workspace_id = b.workspace_id
JOIN workspaces w ON w.id = b.workspace_id
WHERE b.id = sqlc.arg(branch_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL;

-- name: FinishBranch :one
UPDATE branches SET status = sqlc.arg(status), remote_sha = sqlc.narg(remote_sha), error_code = sqlc.narg(error_code), updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND status IN ('pending','unknown')
RETURNING *;

-- name: MarkBranchDeleted :one
-- deleted_sha is null when the last commit is not certain.
UPDATE branches SET deleted_at = COALESCE(deleted_at, now()), deleted_sha = sqlc.narg(deleted_sha), updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) RETURNING *;

-- name: ClaimBranchRestore :exec
-- Holds the name of the branch. It violates branches_active_name_idx when another branch uses the name.
UPDATE branches SET restoring = true, updated_at = now() WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id);

-- name: FinishBranchRestore :one
UPDATE branches SET restoring = false, updated_at = now(),
    deleted_at = CASE WHEN sqlc.arg(restored)::bool THEN NULL ELSE deleted_at END,
    deleted_sha = CASE WHEN sqlc.arg(restored)::bool THEN NULL ELSE deleted_sha END
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) RETURNING *;

-- name: ClearNewWork :exec
-- The branch is at the commit of its newest merge again, so nothing was pushed after it. The next push counts as the first.
UPDATE pull_requests p SET new_work_at = NULL
WHERE p.workspace_id = sqlc.arg(workspace_id) AND p.branch_id = sqlc.arg(branch_id) AND p.head_sha = sqlc.arg(head_sha)::text AND p.new_work_at IS NOT NULL
AND NOT EXISTS (SELECT 1 FROM pull_requests n WHERE n.branch_id = p.branch_id AND n.state = 'merged' AND (n.merged_at, n.number) > (p.merged_at, p.number));

-- name: ObserveBranch :one
UPDATE branches SET status = 'unknown', error_code = sqlc.arg(error_code), updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id)
AND ((status = 'unknown' AND error_code IS DISTINCT FROM sqlc.arg(error_code)) OR (status = 'pending' AND attempted_at < now() - interval '30 seconds'))
RETURNING *;

-- name: BranchSuggestionMatches :one
SELECT EXISTS (SELECT 1 FROM branch_suggestions WHERE id = $1 AND workspace_id = $2 AND task_id = $3 AND repository_id = $4 AND base_branch = $5 AND branch_name = $6);

-- name: ListBranchOperations :many
-- Newest first: UUID v7 identifiers follow creation time.
SELECT sqlc.embed(b), (t.archived_at IS NOT NULL)::bool AS task_archived FROM branches b JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id
WHERE b.workspace_id = sqlc.arg(workspace_id)
AND (sqlc.narg(task_id)::uuid IS NULL OR b.task_id = sqlc.narg(task_id)::uuid)
AND (sqlc.narg(repository_id)::uuid IS NULL OR b.repository_id = sqlc.narg(repository_id)::uuid)
AND (sqlc.narg(status)::text IS NULL OR b.status = sqlc.narg(status)::text)
AND b.repository_id = ANY(sqlc.arg(readable_ids)::uuid[]) AND t.repository_id = ANY(sqlc.arg(readable_ids)::uuid[])
AND (sqlc.narg(after_id)::uuid IS NULL OR b.id < sqlc.narg(after_id)::uuid)
ORDER BY b.id DESC LIMIT sqlc.arg(page_limit);

-- name: BranchActivityRepositories :many
SELECT b.id, t.repository_id AS primary_repository_id, t.id AS task_id, (t.deleted_at IS NOT NULL)::boolean AS task_deleted FROM branches b
JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id
WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.id = ANY(sqlc.arg(branch_ids)::uuid[]);
