-- name: InsertWorkspace :one
INSERT INTO workspaces (id, name, slug, task_prefix, branch_template)
VALUES ($1, $2, $3, $4, $5) RETURNING *;

-- name: InsertOwnerMembership :exec
INSERT INTO workspace_members (workspace_id, user_id, role) VALUES ($1, $2, 'owner');

-- name: ListAccessibleWorkspaces :many
SELECT w.id, w.name, w.slug, w.task_prefix, w.branch_template, m.role, w.created_at, EXISTS (SELECT 1 FROM github_managed_workspaces g WHERE g.workspace_id = w.id) AS github_managed
FROM workspaces w JOIN workspace_members m ON m.workspace_id = w.id
WHERE m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL
  AND (sqlc.narg(after_id)::uuid IS NULL OR w.id > sqlc.narg(after_id)::uuid)
  AND w.id <> ALL(sqlc.arg(withheld_ids)::uuid[])
ORDER BY w.id LIMIT sqlc.arg(page_limit);

-- name: CountActiveMemberships :one
SELECT count(*) FROM workspace_members m JOIN workspaces w ON w.id = m.workspace_id
WHERE m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL AND w.id = ANY(sqlc.arg(workspace_ids)::uuid[]);

-- name: GetAccessibleWorkspace :one
SELECT w.id, w.name, w.slug, w.task_prefix, w.branch_template, m.role, w.created_at, EXISTS (SELECT 1 FROM github_managed_workspaces g WHERE g.workspace_id = w.id) AS github_managed
FROM workspaces w JOIN workspace_members m ON m.workspace_id = w.id
WHERE w.id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(actor_id)
  AND m.removed_at IS NULL AND w.archived_at IS NULL;

-- name: LockAccessibleWorkspace :one
SELECT w.id, w.name, w.slug, w.task_prefix, w.branch_template, m.role, w.created_at, EXISTS (SELECT 1 FROM github_managed_workspaces g WHERE g.workspace_id = w.id) AS github_managed
FROM workspaces w JOIN workspace_members m ON m.workspace_id = w.id
WHERE w.id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(actor_id)
  AND m.removed_at IS NULL AND w.archived_at IS NULL
FOR NO KEY UPDATE OF w, m;

-- name: UpdateAccessibleWorkspace :one
UPDATE workspaces w SET name = COALESCE(sqlc.narg(name), w.name),
    branch_template = COALESCE(sqlc.narg(branch_template), w.branch_template), updated_at = now()
FROM workspace_members m
WHERE w.id = sqlc.arg(workspace_id) AND m.workspace_id = w.id AND m.user_id = sqlc.arg(actor_id)
  AND m.removed_at IS NULL AND m.role IN ('owner', 'admin') AND w.archived_at IS NULL
RETURNING w.id, w.name, w.slug, w.task_prefix, w.branch_template, m.role, w.created_at, EXISTS (SELECT 1 FROM github_managed_workspaces g WHERE g.workspace_id = w.id) AS github_managed;

-- name: ArchiveOwnedWorkspace :execrows
UPDATE workspaces w SET archived_at = now(), updated_at = now()
FROM workspace_members m
WHERE w.id = sqlc.arg(workspace_id) AND m.workspace_id = w.id AND m.user_id = sqlc.arg(actor_id)
  AND m.removed_at IS NULL AND m.role = 'owner' AND w.archived_at IS NULL;
