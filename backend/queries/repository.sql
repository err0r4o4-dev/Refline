-- name: LockWorkspace :one
SELECT id FROM workspaces WHERE id = $1 AND archived_at IS NULL FOR NO KEY UPDATE;

-- name: GetActiveRole :one
SELECT m.role FROM workspace_members m JOIN workspaces w ON w.id = m.workspace_id
WHERE m.workspace_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL AND w.archived_at IS NULL;

-- name: UpsertInstallation :one
INSERT INTO github_installations (id, workspace_id, github_installation_id) VALUES ($1, $2, $3)
ON CONFLICT (workspace_id, github_installation_id) DO UPDATE SET state = 'active', updated_at = now()
RETURNING id;

-- name: UpsertRepository :one
INSERT INTO repositories (id, workspace_id, installation_id, github_repo_id, owner_name, repo_name, default_branch)
VALUES ($1, $2, $3, $4, $5, $6, $7)
ON CONFLICT (workspace_id, github_repo_id) DO UPDATE SET installation_id = EXCLUDED.installation_id, owner_name = EXCLUDED.owner_name,
    repo_name = EXCLUDED.repo_name, default_branch = EXCLUDED.default_branch, state = 'active', updated_at = now()
RETURNING *;

-- name: GetUsableRepositoryID :one
SELECT r.id FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE r.workspace_id = $1 AND r.github_repo_id = $2 AND r.state = 'active' AND i.state = 'active';

-- name: ListUsableGitHubRepositoryIDs :many
SELECT r.github_repo_id FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE r.workspace_id = $1 AND r.state = 'active' AND i.state = 'active';

-- name: ListBoundGitHubRepositoryIDs :many
SELECT github_repo_id FROM repositories WHERE workspace_id = $1 ORDER BY github_repo_id;

-- name: ListMemberRepositories :many
SELECT r.id, r.workspace_id, r.github_repo_id, r.owner_name, r.repo_name, r.default_branch,
    (CASE WHEN r.state = 'active' AND i.state <> 'active' THEN 'unavailable' ELSE r.state END)::text AS state
FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
JOIN workspace_members m ON m.workspace_id = r.workspace_id
JOIN workspaces w ON w.id = r.workspace_id
WHERE r.workspace_id = sqlc.arg(workspace_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL
  AND r.state <> 'disconnected'
  AND (sqlc.narg(after_id)::uuid IS NULL OR r.id > sqlc.narg(after_id)::uuid)
ORDER BY r.id LIMIT sqlc.arg(page_limit);

-- name: GetMemberRepository :one
SELECT r.id, r.workspace_id, r.github_repo_id, r.owner_name, r.repo_name, r.default_branch,
    (CASE WHEN r.state = 'active' AND i.state <> 'active' THEN 'unavailable' ELSE r.state END)::text AS state, m.role, i.github_installation_id
FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
JOIN workspace_members m ON m.workspace_id = r.workspace_id
JOIN workspaces w ON w.id = r.workspace_id
WHERE r.id = sqlc.arg(repository_id) AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL AND w.archived_at IS NULL;

-- name: ListRepositoriesByID :many
SELECT r.id, r.workspace_id, r.github_repo_id, r.owner_name, r.repo_name, r.default_branch,
    (CASE WHEN r.state = 'active' AND i.state <> 'active' THEN 'unavailable' ELSE r.state END)::text AS state, i.github_installation_id
FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE r.workspace_id = sqlc.arg(workspace_id) AND r.id = ANY(sqlc.arg(repository_ids)::uuid[]);

-- name: DisconnectRepository :one
UPDATE repositories SET state = 'disconnected', updated_at = now()
WHERE id = $1 AND workspace_id = $2 AND state <> 'disconnected' RETURNING id;

-- name: RecordDelivery :execrows
INSERT INTO github_webhook_deliveries (id, delivery_id, event_type) VALUES ($1, $2, $3) ON CONFLICT (delivery_id) DO NOTHING;

-- name: SetInstallationState :many
WITH locked AS (
    SELECT i.id, i.workspace_id FROM github_installations i WHERE i.github_installation_id = sqlc.arg(github_installation_id)
      AND i.state <> sqlc.arg(state)::text AND i.state <> 'disconnected' ORDER BY i.id FOR UPDATE
), changed AS (
    UPDATE github_installations i SET state = sqlc.arg(state)::text, updated_at = now() FROM locked WHERE i.id = locked.id
    RETURNING i.id, i.workspace_id
)
SELECT r.id, r.workspace_id, r.owner_name, r.repo_name FROM changed
JOIN repositories r ON r.workspace_id = changed.workspace_id AND r.installation_id = changed.id
WHERE r.state = 'active' ORDER BY r.id;

-- name: SetInstallationRepositoriesState :many
-- The lock excludes LockTaskRepository but not foreign-key checks, so a transaction that records activity does not wait.
WITH locked AS (
    SELECT r.id FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
    WHERE i.github_installation_id = sqlc.arg(github_installation_id) AND r.github_repo_id = ANY(sqlc.arg(github_repo_ids)::bigint[])
      AND r.state = sqlc.arg(from_state)::text ORDER BY r.id FOR NO KEY UPDATE OF r
)
UPDATE repositories r SET state = sqlc.arg(to_state)::text, updated_at = now() FROM locked WHERE r.id = locked.id
RETURNING r.id, r.workspace_id, r.owner_name, r.repo_name;

-- name: UpdateRepositoryMetadata :exec
UPDATE repositories r SET owner_name = sqlc.arg(owner_name), repo_name = sqlc.arg(repo_name), default_branch = sqlc.narg(default_branch), updated_at = now()
FROM github_installations i
WHERE i.workspace_id = r.workspace_id AND i.id = r.installation_id AND i.github_installation_id = sqlc.arg(github_installation_id)
  AND r.github_repo_id = sqlc.arg(github_repo_id);
