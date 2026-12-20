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

func syncRoster(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID, roster []Collaborator) error {
	strongest := strongestGrants(roster)
	present := make([]uuid.UUID, 0, len(strongest))
	for _, item := range strongest {
		id, err := uuid.NewV7()
		if err != nil {
			return err
		}
		avatar := pgtype.Text{}
		if parsed, err := url.Parse(item.AvatarURL); err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil && len(item.AvatarURL) <= 2048 {
			avatar = pgtype.Text{String: item.AvatarURL, Valid: true}
		}
		user, err := q.UpsertUser(ctx, sqlc.UpsertUserParams{ID: id, GithubID: item.ID, Username: item.Username, AvatarUrl: avatar})
		if err != nil {
			return err
		}
		if err := q.UpsertGitHubMember(ctx, sqlc.UpsertGitHubMemberParams{WorkspaceID: workspaceID, UserID: user.ID, Role: githubWorkspaceRole(item.Permission)}); err != nil {
			return err
		}
		present = append(present, user.ID)
	}
	return q.RemoveMissingGitHubMembers(ctx, sqlc.RemoveMissingGitHubMembersParams{WorkspaceID: workspaceID, PresentIds: present})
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
	if err := syncRoster(ctx, q, workspaceID, roster); err != nil {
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
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	if _, err := q.LockWorkspace(ctx, workspaceID); errors.Is(err, pgx.ErrNoRows) {
		return false, apperr.ErrNotFound
	} else if err != nil {
		return false, err
	}
	if err := requireManager(ctx, q, actor, workspaceID); err != nil {
		return false, err
	}
	// The epoch is read before any GitHub call. A webhook that bumps it during the import leaves the roster stale.
	// A second manager who waited for the lock finds the first manager's import current and does not repeat it.
	state, current, err := rosterCurrent(ctx, q, workspaceID)
	if err != nil {
		return false, err
	}
	if onlyIfStale && current {
		return true, nil
	}
	if err := s.syncConnectedRoster(ctx, q, workspaceID, token); err != nil {
		return false, err
	}
	if err := q.MarkRosterSynced(ctx, sqlc.MarkRosterSyncedParams{WorkspaceID: workspaceID, Epoch: state.MembershipEpoch}); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}
	s.fresh.forgetWorkspace(workspaceID)
	return false, nil
}

func (s *Service) syncConnectedRoster(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID, token string) error {
	roster, err := s.connectedRoster(ctx, q, workspaceID, token)
	if err != nil {
		return err
	}
	return syncRoster(ctx, q, workspaceID, roster)
}

// connectedRoster reads the complete collaborator roster after proving administration access to every connected repository.
func (s *Service) connectedRoster(ctx context.Context, q *sqlc.Queries, workspaceID uuid.UUID, token string) ([]Collaborator, error) {
	repos, err := q.ManagedRepositories(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	var roster []Collaborator
	for _, ref := range repos {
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
		roster = append(roster, items...)
	}
	current, err := q.ManagedRepositories(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	if !slices.Equal(repos, current) {
		return nil, ErrStateChanged
	}
	return roster, nil
}

// ReconcileActor refreshes current GitHub-derived membership before a protected request.
// Never use a public Repository GET as evidence of explicit membership.
func (s *Service) ReconcileActor(ctx context.Context, actor uuid.UUID, discover bool) error {
	rows, err := s.queries.ManagedWorkspacesForActor(ctx, sqlc.ManagedWorkspacesForActorParams{Discover: discover, ActorID: actor})
	if err != nil || len(rows) == 0 {
		return err
	}
	workspaces := make([]workspaceEpoch, 0, len(rows))
	for _, row := range rows {
		workspaces = append(workspaces, workspaceEpoch{ID: row.WorkspaceID, Epoch: row.MembershipEpoch})
	}
	// A reconciliation is reused for DefaultReconcileTTL, so ordinary requests do not call GitHub or take the workspace lock.
	// A webhook that bumps the workspace's membership epoch ends that reuse in every server instance at once.
	// Failures are never cached: after the TTL a GitHub outage fails the request closed, as before.
	due := s.fresh.due(actor, workspaces)
	if len(due) == 0 {
		return nil
	}
	// The start time and generations are taken before any GitHub read. A workspace change after this point, even one that
	// lands before the first workspace is processed, then keeps this result from being reused, and the reused age is never
	// younger than the data it describes.
	started := s.fresh.clock()
	generations := make(map[uuid.UUID]uint64, len(due))
	for _, item := range due {
		generations[item.ID] = s.fresh.generation(item.ID)
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return err
	}
	installations, err := s.provider.Installations(ctx, token)
	if err != nil {
		return err
	}
	for _, item := range due {
		if err := s.reconcileWorkspace(ctx, actor, item.ID, token, installations); err != nil {
			return err
		}
		s.fresh.mark(actor, item.ID, generations[item.ID], item.Epoch, started)
	}
	return nil
}

func (s *Service) reconcileWorkspace(ctx context.Context, actor, workspaceID uuid.UUID, token string, installations []int64) error {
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
	current, err := q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspaceID, UserID: actor})
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if current == "owner" {
		return nil
	}
	refs, err := q.ManagedRepositories(ctx, workspaceID)
	if err != nil {
		return err
	}
	wanted := map[int64][]int64{}
	for _, ref := range refs {
		if slices.Contains(installations, ref.GithubInstallationID) {
			wanted[ref.GithubInstallationID] = append(wanted[ref.GithubInstallationID], ref.GithubRepoID)
		}
	}
	strongest := None
	for installation, repositoryIDs := range wanted {
		found, err := scanInstallation(ctx, s.provider, token, installation, repositoryIDs)
		if err != nil {
			return err
		}
		for _, remote := range found {
			strongest = max(strongest, remote.Permission)
		}
	}
	verified, err := q.ManagedRepositories(ctx, workspaceID)
	if err != nil {
		return err
	}
	if !slices.Equal(refs, verified) {
		return ErrStateChanged
	}
	if strongest == None {
		if err := q.RemoveGitHubMember(ctx, sqlc.RemoveGitHubMemberParams{WorkspaceID: workspaceID, UserID: actor}); err != nil {
			return err
		}
	} else if err := q.UpsertGitHubMember(ctx, sqlc.UpsertGitHubMemberParams{WorkspaceID: workspaceID, UserID: actor, Role: githubWorkspaceRole(strongest)}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) RequireGitHubMembership(authenticate func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return authenticate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			discover := r.Method == http.MethodGet && r.URL.Path == "/api/v1/workspaces"
			if err := s.ReconcileActor(r.Context(), auth.ProfileFromContext(r.Context()).User.ID, discover); err != nil {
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
		protected.Use(middleware.Timeout(requestTimeout), authenticate)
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
	if managed, err := q.IsGitHubManaged(ctx, workspaceID); err != nil {
		return ManagementPreview{}, err
	} else if managed {
		return ManagementPreview{}, &apperr.Conflict{Code: "already_github_managed", Message: "Workspace membership is already managed by GitHub"}
	}
	repos, err := q.ManagedRepositories(ctx, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	if len(repos) == 0 {
		return ManagementPreview{}, &apperr.Conflict{Code: "repository_required", Message: "Connect a repository before enabling GitHub management"}
	}
	roster, err := s.connectedRoster(ctx, q, workspaceID, token)
	if err != nil {
		return ManagementPreview{}, err
	}
	members, err := q.ListActiveMemberStates(ctx, workspaceID)
	if err != nil {
		return ManagementPreview{}, err
	}
	preview := planManagement(members, strongestGrants(roster))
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
	s.fresh.forgetWorkspace(workspaceID)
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
