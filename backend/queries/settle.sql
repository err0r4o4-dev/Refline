-- name: ListMergeChecksOfTasks :many
-- CI states of the current pull requests in the primary repository of each task. A reader of the task may lack access
-- to its other repositories.
SELECT p.task_id, p.merge_checks::text AS merge_checks FROM (
    SELECT DISTINCT ON (b.id) b.task_id, r.merge_checks FROM tasks t
    JOIN branches b ON b.workspace_id = t.workspace_id AND b.task_id = t.id AND b.repository_id = t.repository_id
    JOIN pull_requests r ON r.workspace_id = b.workspace_id AND r.branch_id = b.id
    WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.id = ANY(sqlc.arg(task_ids)::uuid[])
    ORDER BY b.id, (r.state = 'open') DESC, (r.state = 'merged') DESC, r.number DESC
) p WHERE p.merge_checks IS NOT NULL;

-- name: PendingMergeMoves :many
SELECT DISTINCT p.workspace_id, b.task_id FROM pull_requests p
JOIN branches b ON b.workspace_id = p.workspace_id AND b.id = p.branch_id
JOIN workspaces w ON w.id = p.workspace_id AND w.archived_at IS NULL
WHERE p.merge_move_pending AND (sqlc.narg(workspace_id)::uuid IS NULL OR p.workspace_id = sqlc.narg(workspace_id)::uuid) LIMIT 8;

-- name: ClearMergeMoves :execrows
UPDATE pull_requests p SET merge_move_pending = false FROM branches b
WHERE b.workspace_id = p.workspace_id AND b.id = p.branch_id AND p.merge_move_pending
AND b.workspace_id = sqlc.arg(workspace_id) AND b.task_id = sqlc.arg(task_id);

-- name: ListTaskMerges :many
-- The current pull request of every branch that counts for the task: an open one, else a merged one, else the newest. A deleted branch counts only if it was merged.
SELECT b.id, (p.state IS NOT DISTINCT FROM 'merged')::boolean AS merged, p.merge_checks FROM branches b
LEFT JOIN LATERAL (
    SELECT r.state, r.merge_checks FROM pull_requests r WHERE r.workspace_id = b.workspace_id AND r.branch_id = b.id
    ORDER BY (r.state = 'open') DESC, (r.state = 'merged') DESC, r.number DESC LIMIT 1
) p ON true
WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.task_id = sqlc.arg(task_id) AND b.status = 'created'
AND (b.deleted_at IS NULL OR p.state = 'merged');

-- name: TrackedMerges :many
-- Merges of a commit whose task can still move, with the database time before their CI is read.
SELECT p.id, p.workspace_id, b.task_id, p.merged_at, r.owner_name, r.repo_name, now()::timestamptz AS read_at FROM pull_requests p
JOIN branches b ON b.workspace_id = p.workspace_id AND b.id = p.branch_id
JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id AND t.status <> 'done' AND t.archived_at IS NULL
JOIN repositories r ON r.workspace_id = p.workspace_id AND r.id = p.repository_id AND r.state = 'active'
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id AND i.state = 'active'
JOIN workspaces w ON w.id = p.workspace_id AND w.archived_at IS NULL
WHERE i.github_installation_id = sqlc.arg(github_installation_id) AND r.github_repo_id = sqlc.arg(github_repo_id)
AND p.merge_sha = sqlc.arg(merge_sha)::text AND p.merge_checks IS NOT NULL
ORDER BY p.id;

-- name: StoreMergeChecks :one
-- A read that started earlier never replaces a newer result. The result reports whether the state changed.
UPDATE pull_requests p SET merge_checks = sqlc.arg(merge_checks)::text, merge_checks_at = sqlc.arg(read_at)::timestamptz
FROM (SELECT o.id, o.merge_checks FROM pull_requests o WHERE o.id = sqlc.arg(id) FOR UPDATE) previous
WHERE p.id = previous.id AND p.merge_checks IS NOT NULL AND (p.merge_checks_at IS NULL OR p.merge_checks_at <= sqlc.arg(read_at)::timestamptz)
RETURNING (previous.merge_checks IS DISTINCT FROM p.merge_checks)::boolean AS changed;

-- name: DueMergeRepositories :many
-- Repositories with a merge whose CI is due for another read by an open board.
SELECT DISTINCT p.repository_id FROM pull_requests p
JOIN branches b ON b.workspace_id = p.workspace_id AND b.id = p.branch_id
JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id AND t.status <> 'done' AND t.archived_at IS NULL
JOIN repositories r ON r.workspace_id = p.workspace_id AND r.id = p.repository_id AND r.state = 'active'
WHERE p.workspace_id = sqlc.arg(workspace_id) AND p.merge_checks <> 'passed' AND p.merge_sha IS NOT NULL
AND (p.merge_checks_at IS NULL OR p.merge_checks_at <= now() - CASE p.merge_checks WHEN 'waiting' THEN interval '25 seconds' ELSE interval '5 minutes' END)
ORDER BY p.repository_id;

-- name: ClaimDueMerges :many
-- The new time keeps other boards from reading the same commit, and it is the start of this read.
UPDATE pull_requests p SET merge_checks_at = now() FROM (
    SELECT o.id, b.task_id FROM pull_requests o
    JOIN branches b ON b.workspace_id = o.workspace_id AND b.id = o.branch_id
    JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id AND t.status <> 'done' AND t.archived_at IS NULL
    WHERE o.workspace_id = sqlc.arg(workspace_id) AND o.repository_id = sqlc.arg(repository_id) AND o.merge_checks <> 'passed' AND o.merge_sha IS NOT NULL
    AND (o.merge_checks_at IS NULL OR o.merge_checks_at <= now() - CASE o.merge_checks WHEN 'waiting' THEN interval '25 seconds' ELSE interval '5 minutes' END)
    ORDER BY o.merge_checks_at NULLS FIRST, o.id LIMIT sqlc.arg(claim_limit) FOR UPDATE OF o SKIP LOCKED
) due WHERE p.id = due.id
RETURNING p.id, due.task_id, p.merge_sha::text AS merge_sha, p.merged_at, p.merge_checks_at::timestamptz AS read_at;
