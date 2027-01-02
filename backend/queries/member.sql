-- name: ListMembers :many
SELECT m.workspace_id, m.role, m.joined_at, u.id, u.github_id, u.username, u.avatar_url, u.has_signed_in
FROM workspace_members m JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = sqlc.arg(workspace_id) AND m.removed_at IS NULL
  AND (sqlc.narg(after_id)::uuid IS NULL OR m.user_id > sqlc.narg(after_id)::uuid)
ORDER BY m.user_id LIMIT sqlc.arg(page_limit);

-- name: GetMember :one
SELECT m.workspace_id, m.role, m.joined_at, u.id, u.github_id, u.username, u.avatar_url, u.has_signed_in
FROM workspace_members m JOIN users u ON u.id = m.user_id JOIN workspaces w ON w.id = m.workspace_id
WHERE m.workspace_id = $1 AND m.user_id = $2 AND m.removed_at IS NULL AND w.archived_at IS NULL;

-- name: IsActiveGitHubMember :one
SELECT EXISTS (SELECT 1 FROM workspace_members m JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = $1 AND u.github_id = $2 AND m.removed_at IS NULL);

-- name: UpdateMemberRole :exec
UPDATE workspace_members SET role = $3, role_customized = true WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL AND role <> 'owner';

-- name: RemoveMember :exec
UPDATE workspace_members SET removed_at = now(), role_customized = false WHERE workspace_id = $1 AND user_id = $2 AND removed_at IS NULL AND role <> 'owner';

-- name: AddMember :execrows
INSERT INTO workspace_members (workspace_id, user_id, role, role_customized) VALUES ($1, $2, $3, true)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role, role_customized = true, joined_at = now(), removed_at = NULL
WHERE workspace_members.removed_at IS NOT NULL;

-- name: EnsureInvitedUser :one
INSERT INTO users (id, github_id, username) VALUES ($1, $2, $3)
ON CONFLICT (github_id) DO UPDATE SET username = EXCLUDED.username, updated_at = now()
RETURNING id;

-- name: UpsertInvitedMember :execrows
INSERT INTO workspace_members (workspace_id, user_id, role, role_customized) VALUES ($1, $2, $3, true)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET
    role = EXCLUDED.role,
    role_customized = true,
    joined_at = CASE WHEN workspace_members.removed_at IS NULL THEN workspace_members.joined_at ELSE now() END,
    removed_at = NULL
WHERE workspace_members.role <> 'owner';

-- name: ListConnectedRepositories :many
SELECT r.id, r.github_repo_id, r.owner_name, r.repo_name, i.github_installation_id,
    (r.state = 'active' AND i.state = 'active')::boolean AS usable
FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE r.workspace_id = $1 AND r.state <> 'disconnected'
ORDER BY r.id;

-- name: ExpireInvitations :exec
UPDATE invitations SET status = 'expired', updated_at = now()
WHERE workspace_id = $1 AND github_user_id = $2 AND status = 'pending' AND expires_at <= now();

-- name: InsertInvitation :exec
INSERT INTO invitations (id, workspace_id, github_user_id, github_username, role, invited_by, idempotency_key, request_fingerprint, created_at, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now() + INTERVAL '168 hours');

-- name: InsertInvitationRepository :exec
INSERT INTO invitation_repositories (workspace_id, invitation_id, repository_id, requested_permission) VALUES ($1, $2, $3, $4);

-- name: GetInvitationByKey :one
SELECT id, invited_by, role, request_fingerprint FROM invitations WHERE workspace_id = $1 AND idempotency_key = $2;

-- name: GetInvitation :one
SELECT i.id, i.workspace_id, i.github_user_id, i.github_username, i.role, i.invited_by, i.expires_at, i.created_at,
    (CASE WHEN i.status = 'pending' AND i.expires_at <= statement_timestamp() THEN 'expired' ELSE i.status END)::text AS status
FROM invitations i JOIN workspaces w ON w.id = i.workspace_id WHERE i.id = $1 AND w.archived_at IS NULL;

-- name: LockInvitation :one
SELECT id, workspace_id, github_user_id, github_username, role, invited_by, expires_at, created_at,
    (CASE WHEN status = 'pending' AND expires_at <= statement_timestamp() THEN 'expired' ELSE status END)::text AS status
FROM invitations WHERE id = $1 FOR UPDATE;

-- name: SetInvitationStatus :exec
UPDATE invitations SET status = $2, updated_at = now() WHERE id = $1 AND status = 'pending';

-- name: ListWorkspaceInvitations :many
SELECT id, workspace_id, github_user_id, github_username, role, invited_by, expires_at, created_at,
    (CASE WHEN status = 'pending' AND expires_at <= statement_timestamp() THEN 'expired' ELSE status END)::text AS status
FROM invitations WHERE workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC LIMIT sqlc.arg(page_limit);

-- name: ListTargetInvitations :many
SELECT i.id, i.workspace_id, i.github_user_id, i.github_username, i.role, i.invited_by, i.expires_at, i.created_at, i.status
FROM invitations i JOIN workspaces w ON w.id = i.workspace_id
WHERE i.github_user_id = sqlc.arg(github_user_id) AND i.status = 'pending' AND i.expires_at > statement_timestamp() AND w.archived_at IS NULL
  AND (sqlc.narg(before_id)::uuid IS NULL OR i.id < sqlc.narg(before_id)::uuid)
ORDER BY i.id DESC LIMIT sqlc.arg(page_limit);

-- name: ListInvitationRepositories :many
SELECT ir.invitation_id, ir.repository_id, ir.requested_permission, ir.provider_invitation_id, ir.state, ir.attempted_at,
    r.github_repo_id, r.owner_name, r.repo_name, i.github_installation_id,
    (r.state = 'active' AND i.state = 'active')::boolean AS usable
FROM invitation_repositories ir
JOIN repositories r ON r.workspace_id = ir.workspace_id AND r.id = ir.repository_id
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE ir.invitation_id = ANY(sqlc.arg(invitation_ids)::uuid[]) ORDER BY ir.invitation_id, ir.repository_id;

-- name: LockInvitationRepositories :many
SELECT ir.repository_id, i.github_installation_id, (r.state = 'active' AND i.state = 'active')::boolean AS usable
FROM invitation_repositories ir
JOIN repositories r ON r.workspace_id = ir.workspace_id AND r.id = ir.repository_id
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE ir.invitation_id = $1 ORDER BY ir.repository_id FOR SHARE OF r, i;

-- name: ReserveInvitationAttempt :execrows
UPDATE invitation_repositories ir SET attempted_at = now(), updated_at = now()
FROM invitations i WHERE i.id = ir.invitation_id AND ir.invitation_id = $1 AND ir.repository_id = $2
  AND ir.attempted_at IS NULL AND ir.state = 'pending' AND i.status = 'pending' AND i.expires_at > now();

-- name: SetInvitationRepository :exec
UPDATE invitation_repositories SET state = sqlc.arg(state), updated_at = now(),
    provider_invitation_id = COALESCE(sqlc.narg(provider_invitation_id), provider_invitation_id)
WHERE invitation_id = sqlc.arg(invitation_id) AND repository_id = sqlc.arg(repository_id);

-- name: RevokeUnattemptedRepositories :exec
UPDATE invitation_repositories SET state = 'revoked', updated_at = now()
WHERE invitation_id = $1 AND state = 'pending' AND attempted_at IS NULL;

-- name: InsertActivity :exec
INSERT INTO activity_logs (id, workspace_id, actor_id, action, resource_type, resource_id, repository_id, outcome, metadata)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9);

-- name: ListActivity :many
SELECT id, workspace_id, actor_id, action, resource_type, resource_id, repository_id, outcome, metadata, created_at
FROM activity_logs WHERE workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.narg(resource_type)::text IS NULL OR resource_type = sqlc.narg(resource_type)::text)
  AND (sqlc.arg(include_invitations)::boolean OR resource_type <> 'invitation')
  AND (sqlc.narg(before_id)::uuid IS NULL OR id < sqlc.narg(before_id)::uuid)
ORDER BY id DESC LIMIT sqlc.arg(page_limit);

-- name: ActivityTasks :many
-- A deleted task cannot be opened any more, so it is left out.
SELECT id, repository_id FROM tasks
WHERE workspace_id = sqlc.arg(workspace_id) AND id = ANY(sqlc.arg(task_ids)::uuid[]) AND deleted_at IS NULL;
