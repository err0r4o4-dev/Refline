-- name: ReserveBranchAction :one
INSERT INTO branch_actions (id, workspace_id, branch_id, pull_request_id, kind, expected_sha, method, idempotency_key, request_fingerprint, requested_by)
VALUES (sqlc.arg(id), sqlc.arg(workspace_id), sqlc.arg(branch_id), sqlc.narg(pull_request_id), sqlc.arg(kind), sqlc.narg(expected_sha), sqlc.narg(method), sqlc.arg(idempotency_key), sqlc.arg(request_fingerprint), sqlc.arg(requested_by))
ON CONFLICT DO NOTHING RETURNING *;

-- name: GetBranchActionByKey :one
SELECT * FROM branch_actions WHERE workspace_id = $1 AND idempotency_key = $2;

-- name: LatestBranchAction :one
SELECT * FROM branch_actions WHERE workspace_id = $1 AND branch_id = $2 ORDER BY id DESC LIMIT 1;

-- name: UnresolvedBranchAction :one
-- A pending action younger than a minute can still be running. "expired" allows treating an absent result as not applied.
SELECT sqlc.embed(a), (a.attempted_at < now() - interval '60 seconds')::boolean AS expired FROM branch_actions a
WHERE a.workspace_id = $1 AND a.branch_id = $2
AND (a.status = 'unknown' OR (a.status = 'pending' AND a.attempted_at < now() - interval '60 seconds'));

-- name: FinishBranchAction :one
UPDATE branch_actions SET status = sqlc.arg(status), error_code = sqlc.narg(error_code),
    pull_request_id = COALESCE(sqlc.narg(pull_request_id), pull_request_id), updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND status IN ('pending', 'unknown')
RETURNING *;

-- name: UpsertPullRequest :one
-- A merged row is final and late reports are ignored. No row is returned for an ignored report.
-- The first report of a merge starts to wait for CI and marks the task for its move.
INSERT INTO pull_requests (id, workspace_id, branch_id, repository_id, number, state, head_sha, merge_sha, merged_at, merged_by, provider_updated_at, merge_checks, merge_move_pending)
VALUES (sqlc.arg(id), sqlc.arg(workspace_id), sqlc.arg(branch_id), sqlc.arg(repository_id), sqlc.arg(number), sqlc.arg(state), sqlc.arg(head_sha), sqlc.narg(merge_sha), sqlc.narg(merged_at), sqlc.narg(merged_by), sqlc.arg(provider_updated_at),
    CASE WHEN sqlc.arg(state) <> 'merged' THEN NULL WHEN sqlc.narg(merge_sha)::text IS NULL THEN 'unavailable' ELSE 'waiting' END, sqlc.arg(state) = 'merged')
ON CONFLICT (repository_id, number) DO UPDATE SET state = excluded.state, head_sha = excluded.head_sha, merge_sha = excluded.merge_sha,
    merged_at = excluded.merged_at, merged_by = excluded.merged_by, provider_updated_at = excluded.provider_updated_at,
    merge_checks = excluded.merge_checks, merge_move_pending = excluded.merge_move_pending, updated_at = now()
WHERE pull_requests.branch_id = excluded.branch_id AND pull_requests.state <> 'merged'
AND (excluded.state = 'merged' OR excluded.provider_updated_at >= pull_requests.provider_updated_at)
RETURNING *;

-- name: CloseSupersededPullRequests :exec
-- GitHub allows one open pull request per head and base, so an older open row missed its close.
UPDATE pull_requests SET state = 'closed', provider_updated_at = sqlc.arg(provider_updated_at), updated_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND branch_id = sqlc.arg(branch_id) AND number <> sqlc.arg(number)
AND state = 'open' AND provider_updated_at <= sqlc.arg(provider_updated_at);

-- name: HasOtherOpenPullRequest :one
SELECT EXISTS (SELECT 1 FROM pull_requests WHERE workspace_id = $1 AND branch_id = $2 AND number <> $3 AND state = 'open');

-- name: LockBranchesForPullRequest :many
-- A pull request older than the branch belongs to an earlier branch with the same name.
SELECT b.* FROM branches b
JOIN repositories r ON r.workspace_id = b.workspace_id AND r.id = b.repository_id
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE i.github_installation_id = sqlc.arg(github_installation_id) AND r.github_repo_id = sqlc.arg(github_repo_id)
AND i.state = 'active' AND r.state = 'active' AND b.branch_name = sqlc.arg(branch_name) AND b.status = 'created' AND b.deleted_at IS NULL
AND b.created_at <= sqlc.arg(pull_created_at)
ORDER BY b.id FOR UPDATE OF b;

-- name: LockBranchesForPush :many
-- An archived task is left out, so that the check of an open page decides after its restore.
SELECT b.* FROM branches b
JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id AND t.archived_at IS NULL
JOIN repositories r ON r.workspace_id = b.workspace_id AND r.id = b.repository_id
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE i.github_installation_id = sqlc.arg(github_installation_id) AND r.github_repo_id = sqlc.arg(github_repo_id)
AND i.state = 'active' AND r.state = 'active' AND b.branch_name = sqlc.arg(branch_name) AND b.status = 'created' AND b.deleted_at IS NULL
ORDER BY b.id FOR UPDATE OF b;

-- name: NewestMerge :one
SELECT * FROM pull_requests WHERE workspace_id = sqlc.arg(workspace_id) AND branch_id = sqlc.arg(branch_id) AND state = 'merged'
ORDER BY merged_at DESC, number DESC LIMIT 1;

-- name: RestoreAfterPullRequest :one
-- The restore that followed when the branch was deleted while the pull request was created. No row means that the branch existed.
SELECT a.attempted_at, a.expected_sha FROM branch_actions a
WHERE a.workspace_id = sqlc.arg(workspace_id) AND a.branch_id = sqlc.arg(branch_id) AND a.kind = 'restore' AND a.status = 'succeeded'
AND a.attempted_at > sqlc.arg(pull_created_at)
AND NOT EXISTS (SELECT 1 FROM branch_actions d WHERE d.workspace_id = a.workspace_id AND d.branch_id = a.branch_id
    AND d.kind IN ('delete', 'restore') AND d.status = 'succeeded' AND d.attempted_at > sqlc.arg(pull_created_at) AND d.id < a.id);

-- name: GetPullRequestByNumber :one
SELECT * FROM pull_requests WHERE workspace_id = $1 AND branch_id = $2 AND number = $3;

-- name: CurrentPullRequests :many
-- An open one, else the last merged one, else the newest. A later pull request that was closed does not undo a merge.
SELECT DISTINCT ON (branch_id) * FROM pull_requests
WHERE workspace_id = sqlc.arg(workspace_id) AND branch_id = ANY(sqlc.arg(branch_ids)::uuid[])
ORDER BY branch_id, (state = 'open') DESC, merged_at DESC NULLS LAST, number DESC;

-- name: FindMemberIDByGitHubID :one
SELECT u.id FROM users u JOIN workspace_members m ON m.user_id = u.id
WHERE m.workspace_id = $1 AND u.github_id = $2 AND m.removed_at IS NULL;

-- name: GetPullRequest :one
SELECT * FROM pull_requests WHERE workspace_id = $1 AND id = $2;
