-- name: EnableGitHubMembership :exec
INSERT INTO github_managed_workspaces (workspace_id) VALUES ($1) ON CONFLICT DO NOTHING;

-- name: IsGitHubManaged :one
SELECT EXISTS (SELECT 1 FROM github_managed_workspaces WHERE workspace_id = $1);

-- name: ManagedWorkspacesForActor :many
SELECT g.workspace_id, g.membership_epoch FROM github_managed_workspaces g
JOIN workspaces w ON w.id = g.workspace_id
WHERE w.archived_at IS NULL AND (sqlc.arg(discover)::boolean OR EXISTS (
    SELECT 1 FROM workspace_members m WHERE m.workspace_id = g.workspace_id AND m.user_id = sqlc.arg(actor_id)
)) ORDER BY g.workspace_id;

-- name: ReachableManagedWorkspaces :many
-- A workspace concerns the actor when they are an active member or can use an installation that serves its repositories.
SELECT g.workspace_id FROM github_managed_workspaces g
WHERE g.workspace_id = ANY(sqlc.arg(workspace_ids)::uuid[]) AND (EXISTS (
    SELECT 1 FROM workspace_members m WHERE m.workspace_id = g.workspace_id AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL
) OR EXISTS (
    SELECT 1 FROM github_installations i JOIN repositories r ON r.workspace_id = i.workspace_id AND r.installation_id = i.id
    WHERE i.workspace_id = g.workspace_id AND i.state = 'active' AND r.state = 'active'
      AND i.github_installation_id = ANY(sqlc.arg(installation_ids)::bigint[])
));

-- name: WorkspaceOfResource :one
-- Returns a workspace only to its active members and to the person an invitation is for.
SELECT r.workspace_id FROM (
    SELECT t.workspace_id FROM tasks t WHERE t.id = sqlc.arg(id)
    UNION ALL SELECT p.workspace_id FROM repositories p WHERE p.id = sqlc.arg(id)
    UNION ALL SELECT b.workspace_id FROM branches b WHERE b.id = sqlc.arg(id)
    UNION ALL SELECT i.workspace_id FROM invitations i WHERE i.id = sqlc.arg(id)
) r
WHERE EXISTS (
    SELECT 1 FROM workspace_members m WHERE m.workspace_id = r.workspace_id AND m.user_id = sqlc.arg(actor_id) AND m.removed_at IS NULL
) OR EXISTS (
    SELECT 1 FROM invitations v JOIN users u ON u.github_id = v.github_user_id WHERE v.id = sqlc.arg(id) AND u.id = sqlc.arg(actor_id)
)
LIMIT 1;

-- name: ManagedRepositories :many
SELECT r.id, r.github_repo_id, r.owner_name, r.repo_name, i.github_installation_id
FROM repositories r JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE r.workspace_id = $1 AND r.state = 'active' AND i.state = 'active'
ORDER BY r.id;

-- name: UpsertGitHubMember :exec
INSERT INTO workspace_members (workspace_id, user_id, role)
VALUES ($1, $2, $3)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role, removed_at = NULL
WHERE workspace_members.role <> 'owner';

-- name: UpsertGitHubMembers :exec
INSERT INTO workspace_members (workspace_id, user_id, role)
SELECT sqlc.arg(workspace_id), r.user_id, r.role
FROM (SELECT unnest(sqlc.arg(user_ids)::uuid[]) AS user_id, unnest(sqlc.arg(roles)::text[]) AS role) r
ORDER BY r.user_id
ON CONFLICT (workspace_id, user_id) DO UPDATE SET role = EXCLUDED.role, removed_at = NULL
WHERE workspace_members.role <> 'owner';

-- name: RemoveGitHubMember :exec
UPDATE workspace_members SET removed_at = now()
WHERE workspace_id = $1 AND user_id = $2 AND role <> 'owner' AND removed_at IS NULL;

-- name: RemoveMissingGitHubMembers :exec
UPDATE workspace_members SET removed_at = now()
WHERE workspace_id = sqlc.arg(workspace_id) AND role <> 'owner' AND removed_at IS NULL
AND NOT (user_id = ANY(sqlc.arg(present_ids)::uuid[]));

-- name: MarkUserSignedIn :exec
UPDATE users SET has_signed_in = true WHERE id = $1;

-- name: ListActiveMemberStates :many
SELECT u.id AS user_id, u.github_id, u.username, m.role
FROM workspace_members m JOIN users u ON u.id = m.user_id
WHERE m.workspace_id = $1 AND m.removed_at IS NULL
ORDER BY u.username;

-- name: CountOpenInvitations :one
SELECT count(*) FROM invitations WHERE workspace_id = $1 AND status = 'pending';

-- name: RevokeUnattemptedInvitationRepositories :exec
UPDATE invitation_repositories ir SET state = 'revoked', updated_at = now()
FROM invitations i
WHERE i.id = ir.invitation_id AND i.workspace_id = $1 AND i.status = 'pending'
  AND ir.state = 'pending' AND ir.attempted_at IS NULL;

-- name: RevokeWorkspaceInvitations :execrows
UPDATE invitations SET status = 'revoked', updated_at = now() WHERE workspace_id = $1 AND status = 'pending';

-- name: CountInvitationsSentToGitHub :one
SELECT count(*) FROM invitations i WHERE i.workspace_id = $1 AND i.status = 'pending' AND EXISTS (
    SELECT 1 FROM invitation_repositories ir WHERE ir.invitation_id = i.id AND ir.attempted_at IS NOT NULL AND ir.state IN ('pending', 'unknown'));

-- name: BumpMembershipEpoch :exec
WITH locked AS (
    SELECT workspace_id FROM github_managed_workspaces WHERE workspace_id = ANY(sqlc.arg(workspace_ids)::uuid[]) ORDER BY workspace_id FOR UPDATE
)
UPDATE github_managed_workspaces g SET membership_epoch = g.membership_epoch + 1 FROM locked WHERE g.workspace_id = locked.workspace_id;

-- name: WorkspacesForRepository :many
SELECT DISTINCT r.workspace_id FROM repositories r
JOIN github_installations i ON i.workspace_id = r.workspace_id AND i.id = r.installation_id
WHERE i.github_installation_id = $1 AND r.github_repo_id = $2
ORDER BY r.workspace_id;

-- name: GetRosterState :one
-- roster_recent compares against the database clock, so instances with different clocks agree on how old a sync is.
SELECT membership_epoch, roster_synced_epoch, roster_synced_at,
    (roster_synced_at IS NOT NULL AND roster_synced_at > now() - make_interval(secs => sqlc.arg(max_age_seconds)::float8)) AS roster_recent
FROM github_managed_workspaces WHERE workspace_id = sqlc.arg(workspace_id);

-- name: MarkRosterSynced :exec
UPDATE github_managed_workspaces SET roster_synced_epoch = GREATEST(roster_synced_epoch, sqlc.arg(epoch)::bigint), roster_synced_at = now()
WHERE workspace_id = sqlc.arg(workspace_id);
