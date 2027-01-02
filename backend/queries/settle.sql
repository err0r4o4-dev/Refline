-- name: ListMergeChecksOfTasks :many
-- CI states of the current pull requests in the primary repository of each task. A reader of the task may lack access
-- to its other repositories.
SELECT p.task_id, p.merge_checks::text AS merge_checks FROM (
    SELECT DISTINCT ON (b.id) b.task_id, r.merge_checks FROM tasks t
    JOIN branches b ON b.workspace_id = t.workspace_id AND b.task_id = t.id AND b.repository_id = t.repository_id
    JOIN pull_requests r ON r.workspace_id = b.workspace_id AND r.branch_id = b.id
    WHERE t.workspace_id = sqlc.arg(workspace_id) AND t.id = ANY(sqlc.arg(task_ids)::uuid[])
    ORDER BY b.id, (r.state = 'open') DESC, r.merged_at DESC NULLS LAST, r.number DESC
) p WHERE p.merge_checks IS NOT NULL;

-- name: PendingMergeMoves :many
-- Tasks with a merge, or with new commits after one, that is stored but not yet applied.
SELECT p.workspace_id, b.task_id FROM pull_requests p
JOIN branches b ON b.workspace_id = p.workspace_id AND b.id = p.branch_id
JOIN workspaces w ON w.id = p.workspace_id AND w.archived_at IS NULL
WHERE p.merge_move_pending AND (sqlc.narg(workspace_id)::uuid IS NULL OR p.workspace_id = sqlc.narg(workspace_id)::uuid)
UNION
SELECT b.workspace_id, b.task_id FROM branches b
JOIN workspaces w ON w.id = b.workspace_id AND w.archived_at IS NULL
WHERE b.reopen_pending AND (sqlc.narg(workspace_id)::uuid IS NULL OR b.workspace_id = sqlc.narg(workspace_id)::uuid)
LIMIT 8;

-- name: LockTaskBranches :exec
-- Every writer of a pull request locks its branch first. With this lock, the next statements see the same merges.
SELECT id FROM branches WHERE workspace_id = sqlc.arg(workspace_id) AND task_id = sqlc.arg(task_id) ORDER BY id FOR UPDATE;

-- name: HasUnseenWork :one
-- Reports whether a merge that is not yet applied followed another merge of its branch whose new commits nobody reported.
SELECT EXISTS (
    SELECT 1 FROM branches b JOIN LATERAL (
        SELECT p.number, p.merged_at, p.new_work_at FROM pull_requests p WHERE p.workspace_id = b.workspace_id AND p.branch_id = b.id
        AND p.state = 'merged' AND NOT p.merge_move_pending ORDER BY p.merged_at DESC, p.number DESC LIMIT 1
    ) m ON m.new_work_at IS NULL
    JOIN pull_requests n ON n.workspace_id = b.workspace_id AND n.branch_id = b.id AND n.merge_move_pending AND (n.merged_at, n.number) > (m.merged_at, m.number)
    WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.task_id = sqlc.arg(task_id)
);

-- name: ClearMergeMoves :execrows
UPDATE pull_requests p SET merge_move_pending = false FROM branches b
WHERE b.workspace_id = p.workspace_id AND b.id = p.branch_id AND p.merge_move_pending
AND b.workspace_id = sqlc.arg(workspace_id) AND b.task_id = sqlc.arg(task_id);

-- name: ClearReopen :execrows
UPDATE branches SET reopen_pending = false
WHERE workspace_id = sqlc.arg(workspace_id) AND task_id = sqlc.arg(task_id) AND reopen_pending;

-- name: MarkNewWork :execrows
-- Records the first commits after the newest merge of a branch. Skips a locked branch like MarkBranchCommits.
-- merged_at is cleared, because the branch would otherwise still count as merged without a pull request.
WITH free AS (
    SELECT b.id FROM branches b WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.id = sqlc.arg(branch_id)
    AND b.deleted_at IS NULL FOR UPDATE SKIP LOCKED
), marked AS (
    UPDATE pull_requests p SET new_work_at = now() FROM free
    WHERE p.branch_id = free.id AND p.number = sqlc.arg(number) AND p.state = 'merged' AND p.new_work_at IS NULL
    AND NOT EXISTS (SELECT 1 FROM pull_requests n WHERE n.branch_id = p.branch_id AND n.state = 'merged' AND (n.merged_at, n.number) > (p.merged_at, p.number))
    RETURNING p.branch_id
)
UPDATE branches b SET reopen_pending = true, merged_at = NULL FROM marked WHERE b.id = marked.branch_id;

-- name: ReopenMergedBranch :execrows
-- Records new commits after a merge without a pull request. The caller holds the branch lock.
UPDATE branches SET merged_at = NULL, has_commits = true, work_sha = sqlc.arg(work_sha)::text, reopen_pending = true
WHERE workspace_id = sqlc.arg(workspace_id) AND id = sqlc.arg(id) AND merged_at IS NOT NULL AND deleted_at IS NULL;

-- name: ListTaskMerges :many
-- The current pull request of every branch that counts for the task: an open one, else a merged one, else the newest. A deleted branch counts only if it was merged.
-- A branch can also be merged without a pull request, unless one is open. New commits end a merge, unless they were deleted.
SELECT b.id, ((p.state IS NOT DISTINCT FROM 'merged' AND (p.new_work_at IS NULL OR b.deleted_at IS NOT NULL)) OR (b.merged_at IS NOT NULL AND p.state IS DISTINCT FROM 'open'))::boolean AS merged, p.merge_checks FROM branches b
LEFT JOIN LATERAL (
    SELECT r.state, r.merge_checks, r.new_work_at FROM pull_requests r WHERE r.workspace_id = b.workspace_id AND r.branch_id = b.id
    ORDER BY (r.state = 'open') DESC, r.merged_at DESC NULLS LAST, r.number DESC LIMIT 1
) p ON true
WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.task_id = sqlc.arg(task_id) AND b.status = 'created'
AND (b.deleted_at IS NULL OR p.state = 'merged' OR b.merged_at IS NOT NULL);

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

-- name: DueCommitRepositories :many
-- Repositories with a branch that is due for another comparison with its base, the longest wait first. A merged branch is
-- due less often, to find new commits and then their merge when the event was lost. Only the search for new commits ends
-- after 14 days. The conditions match ClaimDueBranches.
SELECT b.repository_id FROM branches b
JOIN tasks t ON t.workspace_id = b.workspace_id AND t.id = b.task_id AND t.archived_at IS NULL
JOIN repositories r ON r.workspace_id = b.workspace_id AND r.id = b.repository_id AND r.state = 'active'
LEFT JOIN LATERAL (
    SELECT p.number, p.merged_at, p.new_work_at FROM pull_requests p WHERE p.workspace_id = b.workspace_id AND p.branch_id = b.id
    AND p.state = 'merged' ORDER BY p.merged_at DESC, p.number DESC LIMIT 1
) m ON true
WHERE b.workspace_id = sqlc.arg(workspace_id) AND b.status = 'created' AND b.deleted_at IS NULL
AND CASE WHEN m.number IS NULL
    THEN b.commits_checked_at IS NULL OR b.commits_checked_at <= now() - CASE WHEN NOT b.has_commits AND b.created_at > now() - interval '1 day' THEN interval '25 seconds' ELSE interval '5 minutes' END
    ELSE (m.new_work_at IS NOT NULL OR m.merged_at > now() - interval '14 days') AND (b.commits_checked_at IS NULL OR b.commits_checked_at <= now() - interval '15 minutes')
END
GROUP BY b.repository_id
ORDER BY min(COALESCE(b.commits_checked_at, '-infinity')) FILTER (WHERE m.number IS NULL) NULLS LAST, min(COALESCE(b.commits_checked_at, '-infinity')), b.repository_id;

-- name: ClaimDueBranches :many
-- The new time keeps other boards from reading the same branch. merged_number is the newest merged pull request, or 0.
UPDATE branches b SET commits_checked_at = now() FROM (
    SELECT o.id, m.number FROM branches o
    JOIN tasks t ON t.workspace_id = o.workspace_id AND t.id = o.task_id AND t.archived_at IS NULL
    LEFT JOIN LATERAL (
        SELECT p.number, p.merged_at, p.new_work_at FROM pull_requests p WHERE p.workspace_id = o.workspace_id AND p.branch_id = o.id
        AND p.state = 'merged' ORDER BY p.merged_at DESC, p.number DESC LIMIT 1
    ) m ON true
    WHERE o.workspace_id = sqlc.arg(workspace_id) AND o.repository_id = sqlc.arg(repository_id)
    AND o.status = 'created' AND o.deleted_at IS NULL
    AND CASE WHEN m.number IS NULL
        THEN o.commits_checked_at IS NULL OR o.commits_checked_at <= now() - CASE WHEN NOT o.has_commits AND o.created_at > now() - interval '1 day' THEN interval '25 seconds' ELSE interval '5 minutes' END
        ELSE (m.new_work_at IS NOT NULL OR m.merged_at > now() - interval '14 days') AND (o.commits_checked_at IS NULL OR o.commits_checked_at <= now() - interval '15 minutes')
    END
    ORDER BY (m.number IS NOT NULL), o.commits_checked_at NULLS FIRST, o.id LIMIT sqlc.arg(claim_limit) FOR UPDATE OF o SKIP LOCKED
) due WHERE b.id = due.id
RETURNING b.id, b.task_id, b.base_branch, b.base_sha, b.branch_name, b.has_commits, b.merged_at, b.work_sha, COALESCE(due.number, 0)::bigint AS merged_number;

-- name: MarkBranchCommits :execrows
-- New commits also end an earlier merge without a pull request, unless a pull request was merged since. That merge can
-- have been stored while GitHub was read, and the same commits would then undo it. MarkNewWork finds later commits.
-- Skips a locked branch, so that the caller does not hold the workspace while it waits. A later request repeats it.
UPDATE branches b SET has_commits = true, merged_at = NULL, work_sha = sqlc.arg(work_sha)::text FROM (
    SELECT o.id FROM branches o WHERE o.workspace_id = sqlc.arg(workspace_id) AND o.id = sqlc.arg(id)
    AND o.deleted_at IS NULL AND (NOT o.has_commits OR (o.merged_at IS NOT NULL
        AND NOT EXISTS (SELECT 1 FROM pull_requests p WHERE p.workspace_id = o.workspace_id AND p.branch_id = o.id AND p.state = 'merged')))
    FOR UPDATE SKIP LOCKED
) free WHERE b.id = free.id;

-- name: SetBranchWork :exec
-- Remembers newer commits of a branch that already has some. Skips a locked branch like MarkBranchCommits.
UPDATE branches b SET work_sha = sqlc.arg(work_sha)::text FROM (
    SELECT o.id FROM branches o WHERE o.workspace_id = sqlc.arg(workspace_id) AND o.id = sqlc.arg(id)
    AND o.deleted_at IS NULL FOR UPDATE SKIP LOCKED
) free WHERE b.id = free.id;

-- name: ClearBranchWork :exec
-- Forgets work that is no longer on the branch, unless newer work was stored. Skips a locked branch like MarkBranchCommits.
UPDATE branches b SET work_sha = NULL FROM (
    SELECT o.id FROM branches o WHERE o.workspace_id = sqlc.arg(workspace_id) AND o.id = sqlc.arg(id)
    AND o.deleted_at IS NULL AND o.merged_at IS NULL AND o.work_sha = sqlc.arg(work_sha)::text FOR UPDATE SKIP LOCKED
) free WHERE b.id = free.id;

-- name: MarkBranchMerged :many
-- Records a merge without a pull request. Skips a locked branch like MarkBranchCommits.
UPDATE branches b SET has_commits = true, merged_at = now() FROM (
    SELECT o.id FROM branches o WHERE o.workspace_id = sqlc.arg(workspace_id) AND o.id = sqlc.arg(id)
    AND o.deleted_at IS NULL AND o.merged_at IS NULL AND o.work_sha = sqlc.arg(work_sha)::text
    AND NOT EXISTS (SELECT 1 FROM pull_requests p WHERE p.workspace_id = o.workspace_id AND p.branch_id = o.id AND p.state IN ('open', 'merged'))
    FOR UPDATE SKIP LOCKED
) free WHERE b.id = free.id
RETURNING b.repository_id, b.branch_name, b.base_branch;
