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

-- name: GetActorMembershipBasis :one
SELECT u.github_id, u.username,
    COALESCE(m.role, '')::text AS role,
    COALESCE(m.role_customized, false)::boolean AS role_customized,
    EXISTS (
        SELECT 1 FROM invitations i
        WHERE i.workspace_id = sqlc.arg(workspace_id) AND i.github_user_id = u.github_id
          AND i.status = 'pending' AND i.expires_at > statement_timestamp()
    )::boolean AS has_pending_invitation
FROM users u
LEFT JOIN workspace_members m ON m.workspace_id = sqlc.arg(workspace_id) AND m.user_id = u.id AND m.removed_at IS NULL
JOIN workspaces w ON w.id = sqlc.arg(workspace_id) AND w.archived_at IS NULL
WHERE u.id = sqlc.arg(actor_id);

-- name: UpsertGitHubMember :exec
INSERT INTO workspace_members (workspace_id, user_id, role, role_customized)
VALUES ($1, $2, $3, $4)
ON CONFLICT (workspace_id, user_id) DO UPDATE SET
    role = CASE
        WHEN EXCLUDED.role_customized THEN EXCLUDED.role
        WHEN workspace_members.removed_at IS NULL AND workspace_members.role_customized THEN workspace_members.role
        ELSE EXCLUDED.role
    END,
    role_customized = CASE
        WHEN EXCLUDED.role_customized THEN true
        WHEN workspace_members.removed_at IS NULL THEN workspace_members.role_customized
        ELSE false
    END,
    joined_at = CASE WHEN workspace_members.removed_at IS NULL THEN workspace_members.joined_at ELSE now() END,
    removed_at = NULL
WHERE workspace_members.role <> 'owner';

-- name: UpsertGitHubMembers :exec
INSERT INTO workspace_members (workspace_id, user_id, role, role_customized)
SELECT sqlc.arg(workspace_id), r.user_id, r.role, r.role_customized
FROM (
    SELECT unnest(sqlc.arg(user_ids)::uuid[]) AS user_id,
        unnest(sqlc.arg(roles)::text[]) AS role,
        unnest(sqlc.arg(customized)::boolean[]) AS role_customized
) r
ORDER BY r.user_id
ON CONFLICT (workspace_id, user_id) DO UPDATE SET
    role = CASE
        WHEN EXCLUDED.role_customized THEN EXCLUDED.role
        WHEN workspace_members.removed_at IS NULL AND workspace_members.role_customized THEN workspace_members.role
        ELSE EXCLUDED.role
    END,
    role_customized = CASE
        WHEN EXCLUDED.role_customized THEN true
        WHEN workspace_members.removed_at IS NULL THEN workspace_members.role_customized
        ELSE false
    END,
    joined_at = CASE WHEN workspace_members.removed_at IS NULL THEN workspace_members.joined_at ELSE now() END,
    removed_at = NULL
WHERE workspace_members.role <> 'owner';

-- name: RemoveGitHubMember :exec
UPDATE workspace_members SET removed_at = now(), role_customized = false
WHERE workspace_id = $1 AND user_id = $2 AND role <> 'owner' AND removed_at IS NULL;

-- name: RemoveMissingGitHubMembers :exec
UPDATE workspace_members SET removed_at = now(), role_customized = false
WHERE workspace_id = sqlc.arg(workspace_id) AND role <> 'owner' AND removed_at IS NULL
AND NOT (user_id = ANY(sqlc.arg(present_ids)::uuid[]));

-- name: ResetCustomizedRoles :exec
UPDATE workspace_members SET role_customized = false
WHERE workspace_id = $1 AND role <> 'owner' AND role_customized;

-- name: ListPendingManagedInvitations :many
SELECT i.id, i.github_user_id, i.role, ir.repository_id, ir.requested_permission,
    (r.state = 'active' AND gi.state = 'active')::boolean AS usable
FROM invitations i
JOIN workspace_members inviter ON inviter.workspace_id = i.workspace_id AND inviter.user_id = i.invited_by AND inviter.removed_at IS NULL
JOIN invitation_repositories ir ON ir.workspace_id = i.workspace_id AND ir.invitation_id = i.id
JOIN repositories r ON r.workspace_id = ir.workspace_id AND r.id = ir.repository_id
JOIN github_installations gi ON gi.workspace_id = r.workspace_id AND gi.id = r.installation_id
WHERE i.workspace_id = sqlc.arg(workspace_id)
  AND (sqlc.narg(github_user_id)::bigint IS NULL OR i.github_user_id = sqlc.narg(github_user_id)::bigint)
  AND i.status = 'pending' AND i.expires_at > statement_timestamp()
  AND (inviter.role = 'owner' OR (inviter.role = 'admin' AND i.role IN ('member', 'viewer')))
ORDER BY i.id, ir.repository_id;

-- name: CompleteManagedInvitation :execrows
WITH granted AS (
    UPDATE invitation_repositories ir SET state = 'granted', updated_at = now()
    FROM invitations i
    WHERE ir.invitation_id = i.id AND i.id = $1 AND i.status = 'pending' AND i.expires_at > statement_timestamp()
)
UPDATE invitations SET status = 'accepted', updated_at = now()
WHERE invitations.id = $1 AND invitations.status = 'pending' AND invitations.expires_at > statement_timestamp();

-- name: MarkUserSignedIn :exec
UPDATE users SET has_signed_in = true WHERE id = $1;

-- name: ListActiveMemberStates :many
SELECT u.id AS user_id, u.github_id, u.username, m.role, m.role_customized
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
