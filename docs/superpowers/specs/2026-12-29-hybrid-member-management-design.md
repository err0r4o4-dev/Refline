# Hybrid member management in GitHub-managed workspaces

Status: Approach 1 (Hybrid) selected and authorized by the user on 2026-12-29.

## Intent

New workspaces are created as GitHub-managed (`github_managed = true`) so collaborators join automatically and read-access checks reuse a 60-second reconciliation cache. Previously, GitHub-managed workspaces disabled inviting members, changing workspace roles, and removing members in Refline (`403 Forbidden`), which also prevented setting `admin` or `viewer` workspace roles on personal GitHub repositories where GitHub grants only `push` collaborator access.

The user wants to add (invite) friends, remove friends, and change friends' roles directly from the Members page in Refline while preserving automatic GitHub collaborator synchronization. This extends R04.

## Approaches

| Approach | Trade-off | Decision |
| --- | --- | --- |
| 1. Hybrid: GitHub synchronization + Refline invitations, preserved role overrides, and GitHub-backed removal | Managers invite, change roles, and remove members from Refline. Personal repositories can assign `admin` and `viewer` roles in Refline without losing GitHub synchronization or 60-second read caches | **Chosen by the user** |
| 2. GitHub-direct only | No separate role state, but personal GitHub repositories cannot assign `admin` or `viewer` roles | Not chosen |
| 3. Manual workspace mode | Reuses legacy manual membership, but requires two-step acceptance, leaves GitHub access untouched on removal, and lacks managed list caching | Not chosen |

## Rules

| Case | Result |
| --- | --- |
| Owner or Admin invites a GitHub user (`POST /workspaces/{workspace_id}/invitations`) | Allowed in both manual and GitHub-managed workspaces (`owner` invites `admin`/`member`/`viewer`; `admin` invites `member`/`viewer`). Verifies live GitHub `admin` access on every selected repository and sends GitHub collaborator invitations. If all requested repositories already grant sufficient access in a GitHub-managed workspace, the member is added immediately with the invited role (`role_customized = true`) and the invitation becomes `accepted`. Otherwise, once the invitee accepts on GitHub, reconciliation, roster sync, or `POST /invitations/{invitation_id}/accept` joins them with the invited role (`role_customized = true`) and marks the invitation `accepted` |
| Owner or Admin changes a member's role (`PATCH /workspaces/{workspace_id}/members/{user_id}`) | Allowed in both manual and GitHub-managed workspaces (`owner` manages `admin`/`member`/`viewer`; `admin` manages `member`/`viewer`; `owner` cannot be changed). Sets `role_customized = true`, advances `membership_epoch` on managed workspaces, and records `member.role_changed`. Subsequent GitHub reconciliations and roster imports preserve the customized role while the user retains GitHub repository access |
| User loses GitHub access on all connected repositories | Reconciliation or roster import removes the membership (`removed_at = now()`, `role_customized = false`), regardless of `role_customized` |
| Owner or Admin removes a member (`DELETE /workspaces/{workspace_id}/members/{user_id}`) | In a manual workspace, removes Refline membership only. In a GitHub-managed workspace, verifies live GitHub `admin` access on every connected active repository without holding a database connection, revokes direct collaborator access on GitHub (`RemoveCollaborator`), refuses with `409 github_access_remains` if organization or team access still remains (`IsCollaborator`), then marks `removed_at = now()`, clears `role_customized`, advances `membership_epoch`, and records `member.removed` |
| Legacy manual workspace opts into GitHub management (`POST /workspaces/{workspace_id}/github-management`) | Clears pre-opt-in `role_customized` flags and applies the previewed GitHub-derived roles |
| Member or Viewer calls invite, revoke, role change, or remove | Sees no management controls. The API answers `403` |

## API and data

- Existing endpoints `POST /workspaces/{workspace_id}/invitations`, `DELETE /workspaces/{workspace_id}/invitations/{invitation_id}`, `GET /invitations`, `POST /invitations/{invitation_id}/accept`, `PATCH /workspaces/{workspace_id}/members/{user_id}`, and `DELETE /workspaces/{workspace_id}/members/{user_id}` operate on both manual and GitHub-managed workspaces.
- Migration `00026_hybrid_member_management.sql` adds `workspace_members.role_customized boolean NOT NULL DEFAULT false` with `CHECK (NOT role_customized OR role <> 'owner')`.
- In `InviteDialog`, single-repository GitHub-managed workspaces pre-select `push` (`Write`) access by default so personal GitHub repositories work without extra steps while allowing `pull` (`Read`) on organization repositories.

## Release

Migration 00026, then the API, then the frontend. Undo in the reverse order. Rolling back migration 00026 drops `role_customized`, so subsequent GitHub synchronizations derive non-owner roles from GitHub permissions again.
