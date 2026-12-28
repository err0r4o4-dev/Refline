package repository

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/workspace"
)

type Collaborator struct {
	ID         int64
	Username   string
	AvatarURL  string
	Permission Permission
}

type collaboratorProvider interface {
	Collaborators(context.Context, string, string, string, int) ([]Collaborator, bool, error)
}

func githubWorkspaceRole(permission Permission) string {
	switch permission {
	case Admin:
		return "admin"
	case Push:
		return "member"
	case Pull:
		return "viewer"
	default:
		return ""
	}
}

func (s *Service) collaborators(ctx context.Context, token string, remote Remote) ([]Collaborator, error) {
	provider, ok := s.provider.(collaboratorProvider)
	if !ok {
		return nil, apperr.ProviderUnavailable
	}
	var result []Collaborator
	for page := 1; page <= maxScanPages; page++ {
		items, more, err := provider.Collaborators(ctx, token, remote.Owner, remote.Name, page)
		if err != nil {
			return nil, err
		}
		for _, item := range items {
			if item.ID <= 0 || item.Username == "" || !utf8.ValidString(item.Username) || utf8.RuneCountInString(item.Username) > 100 || strings.ContainsRune(item.Username, 0) || githubWorkspaceRole(item.Permission) == "" {
				return nil, apperr.ProviderUnavailable
			}
			result = append(result, item)
		}
		if !more {
			return result, nil
		}
	}
	return nil, &apperr.Conflict{Code: "collaborator_list_too_large", Message: "The repository has too many collaborators to synchronize safely"}
}

// strongestGrants keeps each GitHub user's strongest permission across the connected repositories.
func strongestGrants(roster []Collaborator) map[int64]Collaborator {
	strongest := map[int64]Collaborator{}
	for _, item := range roster {
		if previous, ok := strongest[item.ID]; !ok || previous.Permission < item.Permission {
			strongest[item.ID] = item
		}
	}
	return strongest
}

type repoCollaborators struct {
	repositoryID uuid.UUID
	items        []Collaborator
}

func flattenRoster(byRepo []repoCollaborators) []Collaborator {
	var all []Collaborator
	for _, entry := range byRepo {
		all = append(all, entry.items...)
	}
	return all
}

type pendingGrant struct {
	invitationID uuid.UUID
	role         string
}

func neededPermission(requested string) Permission {
	if requested == "push" {
		return Push
	}
	return Pull
}

// satisfiedInvitations returns pending unexpired invitations whose inviter can still grant the role and whose
// requested repository permissions are all met by the given GitHub collaborator permissions.
func satisfiedInvitations(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID, githubUserID pgtype.Int8, accessByRepo map[uuid.UUID]map[int64]Permission) (map[int64]pendingGrant, error) {
	rows, err := q.ListPendingManagedInvitations(ctx, sqlc.ListPendingManagedInvitationsParams{WorkspaceID: workspaceID, GithubUserID: githubUserID})
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	type group struct {
		userID int64
		role   string
		ok     bool
	}
	byID := map[uuid.UUID]*group{}
	order := make([]uuid.UUID, 0)
	for _, row := range rows {
		g, exists := byID[row.ID]
		if !exists {
			g = &group{userID: row.GithubUserID, role: row.Role, ok: true}
			byID[row.ID] = g
			order = append(order, row.ID)
		}
		if !row.Usable || accessByRepo[row.RepositoryID][row.GithubUserID] < neededPermission(row.RequestedPermission) {
			g.ok = false
		}
	}
	result := map[int64]pendingGrant{}
	for _, id := range order {
		if g := byID[id]; g.ok {
			result[g.userID] = pendingGrant{invitationID: id, role: g.role}
		}
	}
	return result, nil
}

func syncRoster(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID, byRepo []repoCollaborators) error {
	accessByRepo := make(map[uuid.UUID]map[int64]Permission, len(byRepo))
	for _, entry := range byRepo {
		perms := make(map[int64]Permission, len(entry.items))
		for _, item := range entry.items {
			if previous, ok := perms[item.ID]; !ok || previous < item.Permission {
				perms[item.ID] = item.Permission
			}
		}
		accessByRepo[entry.repositoryID] = perms
	}
	strongest := strongestGrants(flattenRoster(byRepo))
	grants, err := satisfiedInvitations(ctx, q, workspaceID, pgtype.Int8{}, accessByRepo)
	if err != nil {
		return err
	}
	users := sqlc.UpsertUsersParams{Ids: []uuid.UUID{}, GithubIds: []int64{}, Usernames: []string{}, AvatarUrls: []string{}}
	for _, item := range strongest {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		avatar := ""
		if parsed, err := url.Parse(item.AvatarURL); err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil && len(item.AvatarURL) <= 2048 {
			avatar = item.AvatarURL
		}
		users.Ids = append(users.Ids, id)
		users.GithubIds = append(users.GithubIds, item.ID)
		users.Usernames = append(users.Usernames, item.Username)
		users.AvatarUrls = append(users.AvatarUrls, avatar)
	}
	rows, err := q.UpsertUsers(ctx, users)
	if err != nil {
		return err
	}
	members := sqlc.UpsertGitHubMembersParams{
		WorkspaceID: workspaceID,
		UserIds:     make([]uuid.UUID, 0, len(rows)),
		Roles:       make([]string, 0, len(rows)),
		Customized:  make([]bool, 0, len(rows)),
	}
	for _, row := range rows {
		role := githubWorkspaceRole(strongest[row.GithubID].Permission)
		customized := false
		if grant, ok := grants[row.GithubID]; ok {
			changed, err := q.CompleteManagedInvitation(ctx, grant.invitationID)
			if err != nil {
				return err
			}
			if changed > 0 {
				role = grant.role
				customized = true
				if err := activity.Record(ctx, q, activity.Entry{
					Workspace: workspaceID, Actor: row.ID, Action: "member.joined", ResourceType: "member", Resource: row.ID,
					Outcome: "success", Metadata: map[string]string{"username": strongest[row.GithubID].Username, "role": grant.role},
				}); err != nil {
					return err
				}
			}
		}
		members.UserIds = append(members.UserIds, row.ID)
		members.Roles = append(members.Roles, role)
		members.Customized = append(members.Customized, customized)
	}
	if err := q.UpsertGitHubMembers(ctx, members); err != nil {
		return err
	}
	return q.RemoveMissingGitHubMembers(ctx, sqlc.RemoveMissingGitHubMembersParams{WorkspaceID: workspaceID, PresentIds: members.UserIds})
}

type ManagedCreateInput struct {
	workspace.CreateInput
	GitHubRepoID         string `json:"github_repo_id"`
	GitHubInstallationID string `json:"github_installation_id"`
}

func (s *Service) CreateManaged(ctx context.Context, actor uuid.UUID, input workspace.CreateInput, installation, githubID int64) (workspace.Workspace, error) {
	if actor == uuid.Nil || input.Validate() != nil || installation <= 0 || githubID <= 0 {
		return workspace.Workspace{}, apperr.ErrInvalid
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return workspace.Workspace{}, err
	}
	remote, err := LookupInstallation(ctx, s.provider, token, installation, githubID)
	if err != nil {
		return workspace.Workspace{}, err
	}
	if remote.Permission < Admin {
		return workspace.Workspace{}, apperr.ErrForbidden
	}
	roster, err := s.collaborators(ctx, token, remote)
	if err != nil {
		return workspace.Workspace{}, err
	}
	workspaceID, err := uuid.NewV7()
	if err != nil {
		return workspace.Workspace{}, err
	}
	installationID, err := uuid.NewV7()
	if err != nil {
		return workspace.Workspace{}, err
	}
	repositoryID, err := uuid.NewV7()
	if err != nil {
		return workspace.Workspace{}, err
	}
	prefix := "REF"
	if input.TaskPrefix != nil {
		prefix = *input.TaskPrefix
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return workspace.Workspace{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	row, err := q.InsertWorkspace(ctx, sqlc.InsertWorkspaceParams{ID: workspaceID, Name: strings.TrimSpace(input.Name), Slug: input.Slug, TaskPrefix: prefix, BranchTemplate: workspace.DefaultTemplate})
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "workspaces_slug_key" {
			return workspace.Workspace{}, &apperr.Conflict{Code: "conflict", Message: "Workspace slug already exists"}
		}
		return workspace.Workspace{}, err
	}
	if err := q.InsertOwnerMembership(ctx, sqlc.InsertOwnerMembershipParams{WorkspaceID: workspaceID, UserID: actor}); err != nil {
		return workspace.Workspace{}, err
	}
	if err := q.EnableGitHubMembership(ctx, workspaceID); err != nil {
		return workspace.Workspace{}, err
	}
	installationID, err = q.UpsertInstallation(ctx, sqlc.UpsertInstallationParams{ID: installationID, WorkspaceID: workspaceID, GithubInstallationID: installation})
	if err != nil {
		return workspace.Workspace{}, err
	}
	repo, err := q.UpsertRepository(ctx, sqlc.UpsertRepositoryParams{ID: repositoryID, WorkspaceID: workspaceID, InstallationID: installationID, GithubRepoID: githubID, OwnerName: remote.Owner, RepoName: remote.Name, DefaultBranch: pgtype.Text{String: remote.DefaultBranch, Valid: remote.DefaultBranch != ""}})
	if err != nil {
		return workspace.Workspace{}, err
	}
	if err := syncRoster(ctx, q, workspaceID, []repoCollaborators{{repositoryID: repo.ID, items: roster}}); err != nil {
		return workspace.Workspace{}, err
	}
	if err := workspace.RecordCreated(ctx, q, actor, workspaceID); err != nil {
		return workspace.Workspace{}, err
	}
	if err := record(ctx, q, actor, workspaceID, repo.ID, "repository.connected", remote); err != nil {
		return workspace.Workspace{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return workspace.Workspace{}, err
	}
	return workspace.Workspace{ID: row.ID, Name: row.Name, Slug: row.Slug, TaskPrefix: row.TaskPrefix, BranchTemplate: row.BranchTemplate, Role: "owner", CreatedAt: row.CreatedAt.UTC(), GitHubManaged: true}, nil
}

// MaxRosterAge bounds how long an imported roster is trusted without a webhook, which covers events GitHub never delivered.
const MaxRosterAge = 10 * time.Minute

// rosterCurrent reports whether the last import started from the current epoch and is younger than MaxRosterAge.
func rosterCurrent(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID) (sqlc.GetRosterStateRow, bool, error) {
	state, err := q.GetRosterState(ctx, sqlc.GetRosterStateParams{MaxAgeSeconds: MaxRosterAge.Seconds(), WorkspaceID: workspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return state, false, apperr.ErrForbidden // the workspace stopped being GitHub-managed
	}
	return state, err == nil && state.RosterSyncedEpoch == state.MembershipEpoch && state.RosterRecent.Bool, err
}

// SyncMembers imports a complete roster only after proving administration access to every connected repository.
// With onlyIfStale it does nothing, and does not call GitHub, when the roster was imported at the current membership
// epoch within MaxRosterAge; skipped then reports true.
func (s *Service) SyncMembers(ctx context.Context, actor, workspaceID uuid.UUID, onlyIfStale bool) (skipped bool, err error) {
	if err := requireManager(ctx, s.queries, actor, workspaceID); err != nil {
		return false, err
	}
	managed, err := s.queries.IsGitHubManaged(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	if !managed {
		return false, apperr.ErrForbidden
	}
	if onlyIfStale {
		if _, current, err := rosterCurrent(ctx, s.queries, workspaceID); err != nil || current {
			return err == nil, err
		}
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return false, err
	}
	// A second manager who waited here finds the first manager's import current and does not repeat it.
	unlock, err := s.rosters.Lock(ctx, workspaceID)
	if err != nil {
		return false, err
	}
	defer unlock()
	for range membershipAttempts {
		if skipped, err = s.importRoster(ctx, actor, workspaceID, token, onlyIfStale); !errors.Is(err, errMembershipMoved) {
			return skipped, err
		}
	}
	return false, ErrStateChanged
}

// membershipAttempts bounds how often GitHub is read again because the membership changed during the read.
const membershipAttempts = 3

// errMembershipMoved means that the membership changed while GitHub responded, so its answer may be older than that change.
var errMembershipMoved = errors.New("membership changed during a GitHub read")

// importRoster reads the roster without holding a database connection. It writes only when the state it started from is unchanged.
func (s *Service) importRoster(ctx context.Context, actor, workspaceID uuid.UUID, token string, onlyIfStale bool) (skipped bool, err error) {
	// The epoch is read before any GitHub call. A webhook that bumps it during the import makes the roster outdated.
	before, current, err := readRosterBasis(ctx, s.queries, workspaceID)
	if err != nil {
		return false, err
	}
	if onlyIfStale && current {
		return true, nil
	}
	roster, err := s.connectedRoster(ctx, before.repositories, token)
	if err != nil {
		return false, err
	}
	err = s.changeWorkspace(ctx, actor, workspaceID, func(q *sqlc.Queries) error {
		now, current, err := readRosterBasis(ctx, q, workspaceID)
		if err != nil {
			return err
		}
		if onlyIfStale && current {
			skipped = true
			return nil
		}
		if !slices.Equal(before.repositories, now.repositories) {
			return ErrStateChanged
		}
		if !before.equal(now) {
			return errMembershipMoved
		}
		if err := syncRoster(ctx, q, workspaceID, roster); err != nil {
			return err
		}
		return q.MarkRosterSynced(ctx, sqlc.MarkRosterSyncedParams{WorkspaceID: workspaceID, Epoch: before.epoch})
	})
	return skipped && err == nil, err
}

// changeWorkspace runs a short change under the workspace lock after confirming that the actor still manages the workspace.
// The change must not call GitHub, because it holds a pooled connection.
func (s *Service) changeWorkspace(ctx context.Context, actor, workspaceID uuid.UUID, change func(*sqlc.Queries) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	if _, err := q.LockWorkspace(ctx, workspaceID); errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	} else if err != nil {
		return err
	}
	if err := requireManager(ctx, q, actor, workspaceID); err != nil {
		return err
	}
	if err := change(q); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	s.forgetWorkspace(workspaceID)
	return nil
}

// rosterBasis is the state that a roster read from GitHub applies to.
type rosterBasis struct {
	repositories []sqlc.ManagedRepositoriesRow
	members      []sqlc.ListActiveMemberStatesRow
	epoch        int64 // a webhook reports a change on GitHub only here
	syncedAt     pgtype.Timestamptz
}

// readRosterBasis also reports whether the last import is current, as rosterCurrent does.
func readRosterBasis(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID) (basis rosterBasis, current bool, err error) {
	state, current, err := rosterCurrent(ctx, q, workspaceID)
	if err != nil {
		return basis, false, err
	}
	basis.epoch, basis.syncedAt = state.MembershipEpoch, state.RosterSyncedAt
	if basis.repositories, err = q.ManagedRepositories(ctx, workspaceID); err != nil {
		return basis, false, err
	}
	basis.members, err = q.ListActiveMemberStates(ctx, workspaceID)
	return basis, current, err
}

func (b rosterBasis) equal(other rosterBasis) bool {
	return b.epoch == other.epoch && b.syncedAt == other.syncedAt && slices.Equal(b.repositories, other.repositories) && slices.Equal(b.members, other.members)
}

// changeRepositories applies a change to the connected repositories and, when GitHub manages the workspace, imports the
// roster that results from it. The first transaction only shows which repositories remain and is rolled back. The roster
// is then read without a connection, and the change is applied again on the same basis. A newer basis starts over.
func (s *Service) changeRepositories(ctx context.Context, actor, workspaceID uuid.UUID, token string, change func(*sqlc.Queries) (managed bool, err error), record func(*sqlc.Queries) error) error {
	var basis *rosterBasis
	var roster []repoCollaborators
	errPlanned := errors.New("planned")
	attempt := func(q *sqlc.Queries) error {
		managed, err := change(q)
		if err != nil {
			return err
		}
		if managed {
			now, _, err := readRosterBasis(ctx, q, workspaceID)
			if err != nil {
				return err
			}
			if basis == nil {
				basis = &now
				return errPlanned
			}
			if !basis.equal(now) {
				return errMembershipMoved
			}
			if err := syncRoster(ctx, q, workspaceID, roster); err != nil {
				return err
			}
		}
		return record(q)
	}
	for range membershipAttempts {
		basis = nil
		err := s.changeWorkspace(ctx, actor, workspaceID, attempt)
		if !errors.Is(err, errPlanned) {
			return err
		}
		if roster, err = s.connectedRoster(ctx, basis.repositories, token); err != nil {
			return err
		}
		if err = s.changeWorkspace(ctx, actor, workspaceID, attempt); !errors.Is(err, errMembershipMoved) {
			return err
		}
	}
	return ErrStateChanged
}

// connectedRoster reads the complete collaborator roster after proving administration access to every given repository.
// Callers must recheck the repositories before they apply it.
func (s *Service) connectedRoster(ctx context.Context, repositories []sqlc.ManagedRepositoriesRow, token string) ([]repoCollaborators, error) {
	roster := make([]repoCollaborators, 0, len(repositories))
	for _, ref := range repositories {
		remote, err := LookupInstalled(ctx, s.provider, token, ref.GithubInstallationID, ref.GithubRepoID, ref.OwnerName, ref.RepoName)
		if err != nil {
			return nil, err
		}
		if remote.Permission < Admin {
			return nil, apperr.ErrForbidden
		}
		items, err := s.collaborators(ctx, token, remote)
		if err != nil {
			return nil, err
		}
		roster = append(roster, repoCollaborators{repositoryID: ref.ID, items: items})
	}
	return roster, nil
}

// unverified is a workspace whose membership could not be checked, with the reason.
type unverified struct {
	workspace uuid.UUID
	err       error
}

// ReconcileActor refreshes current GitHub-derived membership before a protected request. It fails when any workspace
// could not be checked. RequireGitHubMembership instead withholds only those workspaces.
func (s *Service) ReconcileActor(ctx context.Context, actor uuid.UUID, discover bool) error {
	failed, err := s.reconcileActor(ctx, actor, discover)
	if err == nil && len(failed) > 0 {
		return failed[0].err
	}
	return err
}

func (s *Service) dueWorkspaces(ctx context.Context, actor uuid.UUID, discover bool) ([]workspaceEpoch, error) {
	rows, err := s.queries.ManagedWorkspacesForActor(ctx, sqlc.ManagedWorkspacesForActorParams{Discover: discover, ActorID: actor})
	if err != nil {
		return nil, err
	}
	workspaces := make([]workspaceEpoch, 0, len(rows))
	for _, row := range rows {
		workspaces = append(workspaces, workspaceEpoch{ID: row.WorkspaceID, Epoch: row.MembershipEpoch})
	}
	return s.fresh.due(actor, workspaces), nil
}

// reconcileActor returns the workspaces that could not be verified. An error means that nothing was verified.
// Never use a public Repository GET as evidence of explicit membership.
func (s *Service) reconcileActor(ctx context.Context, actor uuid.UUID, discover bool) ([]unverified, error) {
	// A reconciliation is reused for DefaultReconcileTTL, so ordinary requests do not call GitHub or take the workspace lock.
	// A webhook that bumps the workspace's membership epoch ends that reuse in every server instance at once.
	// Failures are never cached: after the TTL a GitHub outage fails the request closed, as before.
	due, err := s.dueWorkspaces(ctx, actor, discover)
	if err != nil || len(due) == 0 {
		return nil, err
	}
	// Parallel requests of one page load wait here for the first one and then usually find nothing left to do.
	unlock, err := s.actors.Lock(ctx, actor)
	if err != nil {
		return nil, err
	}
	defer unlock()
	if due, err = s.dueWorkspaces(ctx, actor, discover); err != nil || len(due) == 0 {
		return nil, err
	}
	// The start time and generations are taken before any GitHub read. A workspace change after this point, even one that
	// lands before the first workspace is processed, then keeps this result from being reused, and the reused age is never
	// younger than the data it describes.
	started := s.fresh.clock()
	generations := make(map[uuid.UUID]uint64, len(due))
	ids := make([]uuid.UUID, 0, len(due))
	for _, item := range due {
		generations[item.ID] = s.fresh.generation(item.ID)
		ids = append(ids, item.ID)
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return nil, err
	}
	installations, err := s.provider.Installations(ctx, token)
	if err != nil {
		return nil, err
	}
	if installations == nil {
		installations = []int64{}
	}
	reachable, err := s.queries.ReachableManagedWorkspaces(ctx, sqlc.ReachableManagedWorkspacesParams{WorkspaceIds: ids, ActorID: actor, InstallationIds: installations})
	if err != nil {
		return nil, err
	}
	// Workspaces in one installation share its scan, so every basis is read before the first scan. A basis read later
	// could already hold a revocation that the scan does not, and the recheck would then accept the older answer.
	concerned := make(map[uuid.UUID]membershipBasis, len(reachable))
	for _, id := range reachable {
		if concerned[id], err = readMembershipBasis(ctx, s.queries, actor, id); err != nil {
			return nil, err
		}
	}
	var failed []unverified
	scans := WithLookupMemo(ctx)
	for _, item := range due {
		// Without membership or a matching installation there is nothing to grant or revoke.
		if basis, ok := concerned[item.ID]; ok {
			err := s.reconcileWorkspace(scans, actor, item.ID, token, installations, basis)
			if err != nil && (ctx.Err() != nil || errors.Is(err, auth.ErrGitHubAuthorization) || errors.Is(err, apperr.ProviderRateLimited)) {
				return nil, err // no other workspace can be checked either
			}
			if err != nil {
				failed = append(failed, unverified{item.ID, err})
				continue
			}
		}
		s.fresh.mark(actor, item.ID, generations[item.ID], item.Epoch, started)
	}
	return failed, nil
}

// membershipBasis is the state that an actor's GitHub permissions apply to.
type membershipBasis struct {
	managed              bool   // false when GitHub no longer manages the workspace
	githubID             int64
	username             string
	role                 string // empty without an active membership
	roleCustomized       bool
	hasPendingInvitation bool
	repositories         []sqlc.ManagedRepositoriesRow
	epoch                int64 // a webhook reports a change on GitHub only here
	syncedAt             pgtype.Timestamptz
}

func (b membershipBasis) equal(other membershipBasis) bool {
	return b.managed == other.managed && b.githubID == other.githubID && b.role == other.role &&
		b.roleCustomized == other.roleCustomized && b.hasPendingInvitation == other.hasPendingInvitation &&
		b.epoch == other.epoch && b.syncedAt == other.syncedAt && slices.Equal(b.repositories, other.repositories)
}

func readMembershipBasis(ctx context.Context, q *sqlc.Queries, actor, workspaceID uuid.UUID) (basis membershipBasis, err error) {
	state, err := q.GetRosterState(ctx, sqlc.GetRosterStateParams{MaxAgeSeconds: MaxRosterAge.Seconds(), WorkspaceID: workspaceID})
	if errors.Is(err, pgx.ErrNoRows) {
		return basis, nil
	}
	if err != nil {
		return basis, err
	}
	actorBasis, err := q.GetActorMembershipBasis(ctx, sqlc.GetActorMembershipBasisParams{WorkspaceID: workspaceID, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return basis, nil
	}
	if err != nil {
		return basis, err
	}
	basis.managed, basis.epoch, basis.syncedAt = true, state.MembershipEpoch, state.RosterSyncedAt
	basis.githubID, basis.username, basis.role, basis.roleCustomized, basis.hasPendingInvitation = actorBasis.GithubID, actorBasis.Username, actorBasis.Role, actorBasis.RoleCustomized, actorBasis.HasPendingInvitation
	basis.repositories, err = q.ManagedRepositories(ctx, workspaceID)
	return basis, err
}

// reconcileWorkspace checks one workspace. The basis must be older than every GitHub answer that the context remembers.
func (s *Service) reconcileWorkspace(ctx context.Context, actor, workspaceID uuid.UUID, token string, installations []int64, before membershipBasis) error {
	for attempt := 1; ; attempt++ {
		err := s.reconcileOnce(ctx, actor, workspaceID, token, installations, before)
		if !errors.Is(err, errMembershipMoved) {
			return err
		}
		if attempt == membershipAttempts {
			return ErrStateChanged
		}
		// Start over in the same order: forget the older answers, read the basis, then read GitHub.
		ForgetLookups(ctx)
		if before, err = readMembershipBasis(ctx, s.queries, actor, workspaceID); err != nil {
			return err
		}
		if installations, err = s.provider.Installations(ctx, token); err != nil {
			return err
		}
	}
}

// reconcileOnce scans GitHub without holding a database connection. It writes only when the state it started from is unchanged.
func (s *Service) reconcileOnce(ctx context.Context, actor, workspaceID uuid.UUID, token string, installations []int64, before membershipBasis) error {
	if !before.managed || before.role == "owner" {
		return nil
	}
	wanted := map[int64][]int64{}
	repoByGitHubID := make(map[int64]uuid.UUID, len(before.repositories))
	for _, ref := range before.repositories {
		repoByGitHubID[ref.GithubRepoID] = ref.ID
		if slices.Contains(installations, ref.GithubInstallationID) {
			wanted[ref.GithubInstallationID] = append(wanted[ref.GithubInstallationID], ref.GithubRepoID)
		}
	}
	strongest := None
	accessByRepo := make(map[uuid.UUID]map[int64]Permission, len(before.repositories))
	for installation, repositoryIDs := range wanted {
		found, err := scanInstallation(ctx, memoized(s.provider), token, installation, repositoryIDs)
		if err != nil {
			return err
		}
		for _, remote := range found {
			strongest = max(strongest, remote.Permission)
			if repoID, ok := repoByGitHubID[remote.ID]; ok {
				accessByRepo[repoID] = map[int64]Permission{before.githubID: remote.Permission}
			}
		}
	}
	unchanged := func(q *sqlc.Queries) error {
		now, err := readMembershipBasis(ctx, q, actor, workspaceID)
		if err != nil {
			return err
		}
		if !before.equal(now) {
			return errMembershipMoved
		}
		return nil
	}
	githubRole := githubWorkspaceRole(strongest)
	wantedRole := githubRole
	if githubRole != "" && before.role != "" && before.roleCustomized {
		wantedRole = before.role
	}
	if wantedRole == before.role && (!before.hasPendingInvitation || githubRole == "") {
		return unchanged(s.queries) // nothing to write, so no transaction or lock is needed
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	if _, err := q.LockWorkspace(ctx, workspaceID); errors.Is(err, pgx.ErrNoRows) {
		return nil
	} else if err != nil {
		return err
	}
	if err := unchanged(q); err != nil {
		return err
	}
	if githubRole == "" {
		err = q.RemoveGitHubMember(ctx, sqlc.RemoveGitHubMemberParams{WorkspaceID: workspaceID, UserID: actor})
	} else {
		upsertRole, customized := githubRole, false
		if before.hasPendingInvitation {
			grants, err := satisfiedInvitations(ctx, q, workspaceID, pgtype.Int8{Int64: before.githubID, Valid: true}, accessByRepo)
			if err != nil {
				return err
			}
			if grant, ok := grants[before.githubID]; ok {
				changed, err := q.CompleteManagedInvitation(ctx, grant.invitationID)
				if err != nil {
					return err
				}
				if changed > 0 {
					upsertRole, customized = grant.role, true
					if err := activity.Record(ctx, q, activity.Entry{
						Workspace: workspaceID, Actor: actor, Action: "member.joined", ResourceType: "member", Resource: actor,
						Outcome: "success", Metadata: map[string]string{"username": before.username, "role": grant.role},
					}); err != nil {
						return err
					}
				}
			}
		}
		err = q.UpsertGitHubMember(ctx, sqlc.UpsertGitHubMemberParams{WorkspaceID: workspaceID, UserID: actor, Role: upsertRole, RoleCustomized: customized})
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// withoutWorkspace lists protected routes that use no existing workspace, so an unverified one does not affect them.
var withoutWorkspace = map[string]bool{
	"POST /api/v1/workspaces":                        true,
	"GET /api/v1/workspaces/github/repositories":     true,
	"GET /api/v1/workspaces/github/installation-url": true,
	"GET /api/v1/invitations":                        true,
}

// blocking returns the failure that applies to this request. A request whose workspace cannot be determined is blocked,
// and so is an ID in a workspace of others. Otherwise the response would tell which IDs exist.
func (s *Service) blocking(r *http.Request, actor uuid.UUID, failed []unverified) error {
	route := chi.RouteContext(r.Context())
	if route == nil {
		return failed[0].err
	}
	if withoutWorkspace[r.Method+" "+route.RoutePattern()] {
		return nil
	}
	target, err := middleware.ParseID(route.URLParam("workspace_id"))
	if err != nil {
		for i, name := range route.URLParams.Keys {
			id, parseErr := middleware.ParseID(route.URLParams.Values[i])
			if name == "*" || parseErr != nil {
				continue
			}
			if target, err = s.queries.WorkspaceOfResource(r.Context(), sqlc.WorkspaceOfResourceParams{ActorID: actor, ID: id}); err == nil {
				break
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
		}
	}
	if err != nil {
		return failed[0].err
	}
	for _, item := range failed {
		if item.workspace == target {
			return item.err
		}
	}
	return nil
}

func (s *Service) RequireGitHubMembership(authenticate func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			discover := r.Method == http.MethodGet && r.URL.Path == "/api/v1/workspaces"
			actor := auth.ProfileFromContext(r.Context()).User.ID
			failed, err := s.reconcileActor(r.Context(), actor, discover)
			if err == nil && len(failed) > 0 {
				if discover {
					withheld := make([]uuid.UUID, 0, len(failed))
					for _, item := range failed {
						withheld = append(withheld, item.workspace)
					}
					s.logger.Warn("workspace list is incomplete", "unverified", len(failed), "error_class", middleware.ErrorClass(failed[0].err))
					r = r.WithContext(workspace.WithWithheld(r.Context(), withheld))
				} else {
					err = s.blocking(r, actor, failed)
				}
			}
			if err != nil {
				apperr.Write(s.logger, w, "github_membership", err)
				return
			}
			next.ServeHTTP(w, r)
		}))
	}
}

// RegisterManagedCreation preserves the public workspace creation route for the repository-first contract.
func (s *Service) RegisterManagedCreation(r chi.Router, authenticate func(http.Handler) http.Handler) {
	r.Group(func(protected chi.Router) {
		protected.Use(middleware.Timeout(requestTimeout), middleware.CountUser(&s.limit, &s.limit), authenticate)
		protected.Post("/api/v1/workspaces", s.onboardingHTTP)
	})
}

// MemberChange describes what enabling GitHub management does to one existing non-owner member.
type MemberChange struct {
	UserID   uuid.UUID `json:"user_id"`
	Username string    `json:"username"`
	Role     string    `json:"role"`
	NewRole  *string   `json:"new_role"`
}

// AddedMember is a collaborator who is not an active member yet. Applying adds them, or reinstates a removed member.
type AddedMember struct {
	Username string `json:"username"`
	NewRole  string `json:"new_role"`
}

// ManagementPreview lists who loses access, changes role or joins when the owner enables GitHub management.
type ManagementPreview struct {
	Applied bool           `json:"applied"`
	Removed []MemberChange `json:"removed"`
	Changed []MemberChange `json:"changed"`
	Added   []AddedMember  `json:"added"`
	// PendingInvitations counts open invitations. Applying revokes them locally because GitHub decides membership afterwards;
	// invitations already sent to GitHub are not withdrawn there.
	PendingInvitations int `json:"pending_invitations"`
	// SentInvitations counts pending invitations that may be live on GitHub. They stay there until someone cancels them.
	SentInvitations int `json:"sent_invitations"`
}

// manageableRepositories returns the connected repositories of a workspace that can still opt in to GitHub management.
func manageableRepositories(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID) ([]sqlc.ManagedRepositoriesRow, error) {
	if managed, err := q.IsGitHubManaged(ctx, workspaceID); err != nil {
		return nil, err
	} else if managed {
		return nil, &apperr.Conflict{Code: "already_github_managed", Message: "Workspace membership is already managed by GitHub"}
	}
	repos, err := q.ManagedRepositories(ctx, workspaceID)
	if err == nil && len(repos) == 0 {
		return nil, &apperr.Conflict{Code: "repository_required", Message: "Connect a repository before enabling GitHub management"}
	}
	return repos, err
}

// EnableGitHubManagement lets an owner opt an existing workspace into GitHub-managed membership.
// With apply false it only reports the members who would lose access or change role.
func (s *Service) EnableGitHubManagement(ctx context.Context, actor, workspaceID uuid.UUID, apply bool) (ManagementPreview, error) {
	role, err := memberRole(ctx, s.queries, actor, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	if role != "owner" {
		return ManagementPreview{}, apperr.ErrForbidden
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return ManagementPreview{}, err
	}
	repos, err := manageableRepositories(ctx, s.queries, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	roster, err := s.connectedRoster(ctx, repos, token)
	if err != nil {
		return ManagementPreview{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ManagementPreview{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	if _, err := q.LockWorkspace(ctx, workspaceID); errors.Is(err, pgx.ErrNoRows) {
		return ManagementPreview{}, apperr.ErrNotFound
	} else if err != nil {
		return ManagementPreview{}, err
	}
	if role, err := memberRole(ctx, q, actor, workspaceID); err != nil {
		return ManagementPreview{}, err
	} else if role != "owner" {
		return ManagementPreview{}, apperr.ErrForbidden
	}
	if current, err := manageableRepositories(ctx, q, workspaceID); err != nil {
		return ManagementPreview{}, err
	} else if !slices.Equal(repos, current) {
		return ManagementPreview{}, ErrStateChanged
	}
	members, err := q.ListActiveMemberStates(ctx, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	preview := planManagement(members, strongestGrants(flattenRoster(roster)))
	open, err := q.CountOpenInvitations(ctx, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	preview.PendingInvitations = int(open)
	sent, err := q.CountInvitationsSentToGitHub(ctx, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	preview.SentInvitations = int(sent)
	if !apply {
		return preview, nil
	}
	if err := q.EnableGitHubMembership(ctx, workspaceID); err != nil {
		return ManagementPreview{}, err
	}
	if err := q.ResetCustomizedRoles(ctx, workspaceID); err != nil {
		return ManagementPreview{}, err
	}
	if err := syncRoster(ctx, q, workspaceID, roster); err != nil {
		return ManagementPreview{}, err
	}
	if err := q.RevokeUnattemptedInvitationRepositories(ctx, workspaceID); err != nil {
		return ManagementPreview{}, err
	}
	revoked, err := q.RevokeWorkspaceInvitations(ctx, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "workspace.github_management_enabled", ResourceType: "workspace", Resource: workspaceID, Outcome: "success",
		Metadata: map[string]string{"removed": strconv.Itoa(len(preview.Removed)), "changed": strconv.Itoa(len(preview.Changed)), "added": strconv.Itoa(len(preview.Added)), "invitations_revoked": strconv.FormatInt(revoked, 10)}}); err != nil {
		return ManagementPreview{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return ManagementPreview{}, err
	}
	s.forgetWorkspace(workspaceID)
	preview.Applied = true
	return preview, nil
}

func planManagement(members []sqlc.ListActiveMemberStatesRow, grants map[int64]Collaborator) ManagementPreview {
	preview := ManagementPreview{Removed: []MemberChange{}, Changed: []MemberChange{}, Added: []AddedMember{}}
	active := map[int64]bool{}
	for _, member := range members {
		active[member.GithubID] = true
		if member.Role == "owner" {
			continue // owners are never changed by synchronization
		}
		change := MemberChange{UserID: member.UserID, Username: member.Username, Role: member.Role}
		grant, ok := grants[member.GithubID]
		if !ok {
			preview.Removed = append(preview.Removed, change)
			continue
		}
		if wanted := githubWorkspaceRole(grant.Permission); wanted != member.Role {
			change.NewRole = &wanted
			preview.Changed = append(preview.Changed, change)
		}
	}
	for id, grant := range grants {
		if !active[id] {
			preview.Added = append(preview.Added, AddedMember{Username: grant.Username, NewRole: githubWorkspaceRole(grant.Permission)})
		}
	}
	slices.SortFunc(preview.Added, func(a, b AddedMember) int { return strings.Compare(a.Username, b.Username) })
	return preview
}
