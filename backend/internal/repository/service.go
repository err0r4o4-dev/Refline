// Package repository connects GitHub repositories to workspaces and checks access to them.
package repository

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/keylock"
	"refline/backend/internal/middleware"
)

const (
	// maxScanPages bounds the provider requests made for one API request.
	maxScanPages = 10
	parallel     = 8
)

// ErrStateChanged means the repository changed state while GitHub responded. A retry sees the new state.
var ErrStateChanged = &apperr.Conflict{Code: "repository_unavailable", Message: "Repository state changed. Refresh and try again"}

// errNoChange ends changeRepositories early because the change is already in place.
var errNoChange = errors.New("no change")

var errNotConnected = &apperr.Conflict{Code: "repository_unavailable", Message: "Repository is not connected"}
var errRepositoryBound = &apperr.Conflict{Code: "workspace_repository_bound", Message: "This workspace is already bound to a repository. Create a separate workspace for another repository."}

type Repository struct {
	ID            uuid.UUID `json:"id"`
	WorkspaceID   uuid.UUID `json:"workspace_id"`
	GitHubRepoID  string    `json:"github_repo_id"`
	OwnerName     string    `json:"owner_name"`
	RepoName      string    `json:"repo_name"`
	DefaultBranch *string   `json:"default_branch"`
	State         string    `json:"state"`
	HTMLURL       string    `json:"html_url"`
}

type Candidate struct {
	GitHubRepoID         string  `json:"github_repo_id"`
	GitHubInstallationID string  `json:"github_installation_id"`
	OwnerName            string  `json:"owner_name"`
	RepoName             string  `json:"repo_name"`
	HTMLURL              string  `json:"html_url"`
	DefaultBranch        *string `json:"default_branch"`
}

type Page[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

type Service struct {
	pool     *pgxpool.Pool
	queries  *sqlc.Queries
	provider Provider
	tokens   TokenSource
	slug     string
	logger   *slog.Logger
	limit    middleware.UserLimit
	fresh    *freshness
	access   *accessCache
	// actors, rosters and reads keep parallel requests from repeating the same reconciliation, member synchronization or
	// repository access check.
	actors  keylock.Lock
	rosters keylock.Lock
	reads   keylock.Lock
	authors authorCache
}

func NewService(pool *pgxpool.Pool, provider Provider, tokens TokenSource, slug string, logger *slog.Logger) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), provider: provider, tokens: tokens, slug: slug, logger: logger, limit: middleware.UserLimit{Max: 120}, fresh: newFreshness(DefaultReconcileTTL), access: newAccessCache(DefaultReconcileTTL)}
}

// SetReconcileTTL changes how long a GitHub membership reconciliation and confirmed list access are reused.
// Zero reads GitHub on every request. Call it before the service handles requests.
func (s *Service) SetReconcileTTL(ttl time.Duration) {
	s.fresh, s.access = newFreshness(ttl), newAccessCache(ttl)
}

// ForgetWorkspace ends the reuse of every GitHub answer about a workspace that this process changed.
func (s *Service) ForgetWorkspace(workspace uuid.UUID) { s.forgetWorkspace(workspace) }

// forgetWorkspace ends the reuse of every GitHub answer about a workspace that this process changed.
func (s *Service) forgetWorkspace(workspace uuid.UUID) {
	s.fresh.forgetWorkspace(workspace)
	s.access.forgetWorkspace(workspace)
}

func htmlURL(owner, name string) string {
	return "https://github.com/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
}

func optionalText(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}

func merge(id, workspace uuid.UUID, state string, remote Remote) Repository {
	return Repository{ID: id, WorkspaceID: workspace, GitHubRepoID: strconv.FormatInt(remote.ID, 10), OwnerName: remote.Owner, RepoName: remote.Name,
		DefaultBranch: optionalText(remote.DefaultBranch), State: state, HTMLURL: htmlURL(remote.Owner, remote.Name)}
}

func canManage(role string) bool { return role == "owner" || role == "admin" }

func memberRole(ctx context.Context, q *sqlc.Queries, actor, workspace uuid.UUID) (string, error) {
	role, err := q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", apperr.ErrNotFound
	}
	return role, err
}

func requireManager(ctx context.Context, q *sqlc.Queries, actor, workspace uuid.UUID) error {
	role, err := memberRole(ctx, q, actor, workspace)
	if err != nil {
		return err
	}
	if !canManage(role) {
		return apperr.ErrForbidden
	}
	return nil
}

// Lookup returns the repository only when GitHub confirms that the same repository is readable by the token's user.
// The numeric ID detects a different repository that took over the name.
func Lookup(ctx context.Context, provider Provider, token string, githubID int64, owner, name string) (Remote, error) {
	remote, err := provider.Repository(ctx, token, owner, name)
	if apperr.NoAccess(err) || (err == nil && (remote.ID != githubID || remote.Permission < Pull)) {
		return Remote{}, apperr.ErrNotFound
	}
	return remote, err
}

type reference struct {
	id          uuid.UUID
	githubID    int64
	owner, name string
}

func (s *Service) readable(ctx context.Context, actor uuid.UUID, references []reference) (map[uuid.UUID]Remote, error) {
	found := make(map[uuid.UUID]Remote, len(references))
	if len(references) == 0 {
		return found, nil
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return nil, err
	}
	var mutex sync.Mutex
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(parallel)
	for _, ref := range references {
		group.Go(func() error {
			remote, err := Lookup(ctx, s.provider, token, ref.githubID, ref.owner, ref.name)
			if errors.Is(err, apperr.ErrNotFound) {
				return nil
			}
			if err != nil {
				return err
			}
			mutex.Lock()
			defer mutex.Unlock()
			found[ref.id] = remote
			return nil
		})
	}
	err = group.Wait()
	return found, err
}

// ReadableActivity checks repository events and branch events of one activity page.
func (s *Service) ReadableActivity(ctx context.Context, actor, workspace uuid.UUID, repositories, branchRepositories []uuid.UUID) (readable, branchReadable map[uuid.UUID]bool, err error) {
	if len(repositories) == 0 && len(branchRepositories) == 0 {
		return nil, nil, nil
	}
	managed, err := s.queries.IsGitHubManaged(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}
	if managed {
		// Both kinds of events need the same check here, so one check covers them.
		ids := slices.Clone(repositories)
		for _, id := range branchRepositories {
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		readable, err = s.ReadableBranchRepositories(ctx, actor, workspace, ids)
		return readable, readable, err
	}
	var readableErr, branchErr error
	var checks sync.WaitGroup
	checks.Go(func() { readable, readableErr = s.Readable(ctx, actor, workspace, repositories) })
	checks.Go(func() {
		branchReadable, branchErr = s.ReadableBranchRepositories(ctx, actor, workspace, branchRepositories)
	})
	checks.Wait()
	if readableErr != nil {
		return nil, nil, readableErr
	}
	if branchErr != nil {
		return nil, nil, branchErr
	}
	return readable, branchReadable, nil
}

// Readable reports which repositories the actor can currently read on GitHub.
func (s *Service) Readable(ctx context.Context, actor, workspace uuid.UUID, repositories []uuid.UUID) (map[uuid.UUID]bool, error) {
	managed, err := s.queries.IsGitHubManaged(ctx, workspace)
	if err != nil {
		return nil, err
	}
	if managed {
		return s.ReadableBranchRepositories(ctx, actor, workspace, repositories)
	}
	rows, err := s.queries.ListRepositoriesByID(ctx, sqlc.ListRepositoriesByIDParams{WorkspaceID: workspace, RepositoryIds: repositories})
	if err != nil {
		return nil, err
	}
	references := make([]reference, 0, len(rows))
	for _, row := range rows {
		references = append(references, reference{row.ID, row.GithubRepoID, row.OwnerName, row.RepoName})
	}
	remotes, err := s.readable(ctx, actor, references)
	if err != nil {
		return nil, err
	}
	result := make(map[uuid.UUID]bool, len(remotes))
	for id := range remotes {
		result[id] = true
	}
	return result, nil
}

// ReadableBranchRepositories additionally verifies the stored installation for branch history.
func (s *Service) ReadableBranchRepositories(ctx context.Context, actor, workspace uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	proofs, failed, err := s.Proofs(ctx, actor, workspace, ids, true)
	if err != nil {
		return nil, err
	}
	if failed != nil {
		return nil, failed
	}
	rows, err := s.queries.ListRepositoriesByID(ctx, sqlc.ListRepositoriesByIDParams{WorkspaceID: workspace, RepositoryIds: ids})
	if err != nil {
		return nil, err
	}
	result := map[uuid.UUID]bool{}
	for _, row := range rows {
		proof, ok := proofs[row.ID]
		result[row.ID] = ok && proof.Installation == row.GithubInstallationID && proof.State == row.State
	}
	return result, nil
}

func (s *Service) InstallationURL(ctx context.Context, actor, workspace uuid.UUID) (string, error) {
	if err := requireManager(ctx, s.queries, actor, workspace); err != nil {
		return "", err
	}
	return "https://github.com/apps/" + s.slug + "/installations/new", nil
}

// position addresses an item inside a provider page. Installation is zero for branch listings.
type position struct {
	installation int64
	page, offset int
}

func parsePosition(cursor string) (position, error) {
	if cursor == "" {
		return position{page: 1}, nil
	}
	var p position
	if _, err := fmt.Sscanf(cursor, "%d.%d.%d", &p.installation, &p.page, &p.offset); err != nil || p.String() != cursor ||
		p.installation < 0 || p.page < 1 || p.page > 100000 || p.offset < 0 || p.offset >= PageSize {
		return position{}, apperr.ErrInvalid
	}
	return p, nil
}

func (p position) String() string {
	return fmt.Sprintf("%d.%d.%d", p.installation, p.page, p.offset)
}

// Available lists repositories from every installation the actor can access, excluding those already connected.
// A page can be short or empty while a cursor is returned.
func (s *Service) Available(ctx context.Context, actor, workspace uuid.UUID, limit int, cursor string) (Page[Candidate], error) {
	at, err := parsePosition(cursor)
	if err != nil {
		return Page[Candidate]{}, err
	}
	managed := workspace == uuid.Nil
	var connected, bound []int64
	if workspace != uuid.Nil {
		if err := requireManager(ctx, s.queries, actor, workspace); err != nil {
			return Page[Candidate]{}, err
		}
		managed, err = s.queries.IsGitHubManaged(ctx, workspace)
		if err != nil {
			return Page[Candidate]{}, err
		}
		connected, err = s.queries.ListUsableGitHubRepositoryIDs(ctx, workspace)
		if err != nil {
			return Page[Candidate]{}, err
		}
		bound, err = s.queries.ListBoundGitHubRepositoryIDs(ctx, workspace)
	}
	if err != nil {
		return Page[Candidate]{}, err
	}
	if len(bound) > 0 && len(bound) == len(connected) {
		return Page[Candidate]{Items: []Candidate{}}, nil
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return Page[Candidate]{}, err
	}
	installations, err := s.provider.Installations(ctx, token)
	if errors.Is(err, apperr.ProviderDenied) {
		return Page[Candidate]{}, apperr.ProviderDiscoveryDenied
	}
	if err != nil {
		return Page[Candidate]{}, err
	}
	slices.Sort(installations)
	page := Page[Candidate]{Items: []Candidate{}}
	finish := func() (Page[Candidate], error) {
		if workspace != uuid.Nil {
			if err := requireManager(ctx, s.queries, actor, workspace); err != nil {
				return Page[Candidate]{}, err
			}
			current, err := s.queries.ListBoundGitHubRepositoryIDs(ctx, workspace)
			if err != nil {
				return Page[Candidate]{}, err
			}
			if len(current) > 0 {
				page.Items = slices.DeleteFunc(page.Items, func(candidate Candidate) bool {
					id, _ := strconv.ParseInt(candidate.GitHubRepoID, 10, 64)
					return !slices.Contains(current, id)
				})
			}
		}
		return page, nil
	}
	index, exact := slices.BinarySearch(installations, at.installation)
	if !exact {
		at.page, at.offset = 1, 0
	}
	for scanned := 0; index < len(installations); scanned++ {
		at.installation = installations[index]
		if scanned == maxScanPages {
			next := at.String()
			page.NextCursor = &next
			return finish()
		}
		remotes, more, err := s.provider.InstallationRepositories(ctx, token, at.installation, at.page)
		if err != nil && !apperr.NoAccess(err) {
			return Page[Candidate]{}, err
		}
		for ; at.offset < len(remotes); at.offset++ {
			remote := remotes[at.offset]
			if remote.Permission < Pull || (managed && remote.Permission < Admin) || slices.Contains(connected, remote.ID) || (len(bound) > 0 && !slices.Contains(bound, remote.ID)) {
				continue
			}
			if len(page.Items) == limit {
				next := at.String()
				page.NextCursor = &next
				return finish()
			}
			page.Items = append(page.Items, Candidate{
				GitHubRepoID: strconv.FormatInt(remote.ID, 10), GitHubInstallationID: strconv.FormatInt(at.installation, 10),
				OwnerName: remote.Owner, RepoName: remote.Name, HTMLURL: htmlURL(remote.Owner, remote.Name), DefaultBranch: optionalText(remote.DefaultBranch),
			})
		}
		at.offset = 0
		if more {
			at.page++
		} else {
			at.page = 1
			index++
		}
	}
	return finish()
}

// LookupInstallation proves with the actor's own token that an unsuspended installation still contains the repository.
// It lists the installations and scans the stored one at the same time. The scan counts only when the list confirms it.
func LookupInstallation(ctx context.Context, provider Provider, token string, installation, githubID int64) (Remote, error) {
	scanCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var found map[int64]Remote
	var scanErr error
	var scan sync.WaitGroup
	scan.Go(func() { found, scanErr = scanInstallation(scanCtx, provider, token, installation, []int64{githubID}) })
	installations, err := provider.Installations(ctx, token)
	listed := err == nil && slices.Contains(installations, installation)
	if !listed {
		cancel() // the scan cannot count
	}
	scan.Wait()
	if err != nil {
		return Remote{}, err
	}
	if !listed {
		return Remote{}, apperr.ErrNotFound
	}
	if remote, ok := found[githubID]; ok {
		return remote, nil
	}
	if scanErr != nil {
		return Remote{}, scanErr
	}
	return Remote{}, apperr.ErrNotFound
}

// scanInstallation finds the wanted repositories that the actor has explicit access to in one installation.
// Repositories found before an error are still proven, so it returns both.
func scanInstallation(ctx context.Context, provider Provider, token string, installation int64, wanted []int64) (map[int64]Remote, error) {
	found := make(map[int64]Remote, len(wanted))
	for page := 1; page <= maxScanPages; page++ {
		remotes, more, err := provider.InstallationRepositories(ctx, token, installation, page)
		if apperr.NoAccess(err) {
			return found, nil
		}
		if err != nil {
			return found, err
		}
		for _, remote := range remotes {
			if remote.Permission >= Pull && slices.Contains(wanted, remote.ID) {
				found[remote.ID] = remote
			}
		}
		if !more || len(found) == len(wanted) {
			return found, nil
		}
	}
	return found, &apperr.Conflict{Code: "installation_too_large", Message: "Limit the GitHub App installation to selected repositories and try again"}
}

// LookupInstalled checks both the stable repository identity and current App installation access.
func LookupInstalled(ctx context.Context, provider Provider, token string, installation, githubID int64, owner, name string) (Remote, error) {
	provider = memoized(provider)
	var remote, installed Remote
	var remoteErr, installedErr error
	var reads sync.WaitGroup
	reads.Go(func() { remote, remoteErr = Lookup(ctx, provider, token, githubID, owner, name) })
	reads.Go(func() { installed, installedErr = LookupInstallation(ctx, provider, token, installation, githubID) })
	reads.Wait()
	if remoteErr != nil {
		return Remote{}, remoteErr
	}
	if installedErr != nil {
		return Remote{}, installedErr
	}
	installed.Permission = min(installed.Permission, remote.Permission)
	return installed, nil
}

func (s *Service) Connect(ctx context.Context, actor, workspace uuid.UUID, installation, githubID int64) (Repository, error) {
	if err := requireManager(ctx, s.queries, actor, workspace); err != nil {
		return Repository{}, err
	}
	if err := checkRepositoryBinding(ctx, s.queries, workspace, githubID); err != nil {
		return Repository{}, err
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return Repository{}, err
	}
	remote, err := LookupInstallation(ctx, s.provider, token, installation, githubID)
	if err != nil {
		return Repository{}, err
	}
	installationID, err := uuid.NewV7()
	if err != nil {
		return Repository{}, err
	}
	repositoryID, err := uuid.NewV7()
	if err != nil {
		return Repository{}, err
	}
	var row sqlc.Repository
	connect := func(q *sqlc.Queries) (managed bool, err error) {
		if err := checkRepositoryBinding(ctx, q, workspace, githubID); err != nil {
			return false, err
		}
		if managed, err = q.IsGitHubManaged(ctx, workspace); err != nil {
			return false, err
		}
		if managed && remote.Permission < Admin {
			return false, apperr.ErrForbidden
		}
		if _, err := q.GetUsableRepositoryID(ctx, sqlc.GetUsableRepositoryIDParams{WorkspaceID: workspace, GithubRepoID: githubID}); err == nil {
			return false, &apperr.Conflict{Code: "already_connected", Message: "Repository is already connected"}
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return false, err
		}
		storedInstallation, err := q.UpsertInstallation(ctx, sqlc.UpsertInstallationParams{ID: installationID, WorkspaceID: workspace, GithubInstallationID: installation})
		if err != nil {
			return false, err
		}
		row, err = q.UpsertRepository(ctx, sqlc.UpsertRepositoryParams{ID: repositoryID, WorkspaceID: workspace, InstallationID: storedInstallation, GithubRepoID: githubID,
			OwnerName: remote.Owner, RepoName: remote.Name, DefaultBranch: pgtype.Text{String: remote.DefaultBranch, Valid: remote.DefaultBranch != ""}})
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23514" && pgErr.ConstraintName == "workspace_repository_binding" {
			return false, errRepositoryBound
		}
		return managed, err
	}
	if err := s.changeRepositories(ctx, actor, workspace, token, connect, func(q *sqlc.Queries) error {
		return record(ctx, q, actor, workspace, row.ID, "repository.connected", remote)
	}); err != nil {
		return Repository{}, err
	}
	return merge(row.ID, workspace, row.State, remote), nil
}

func checkRepositoryBinding(ctx context.Context, q *sqlc.Queries, workspace uuid.UUID, githubID int64) error {
	bound, err := q.ListBoundGitHubRepositoryIDs(ctx, workspace)
	if err != nil {
		return err
	}
	if len(bound) > 0 && !slices.Contains(bound, githubID) {
		return errRepositoryBound
	}
	return nil
}

func record(ctx context.Context, q *sqlc.Queries, actor, workspace, id uuid.UUID, action string, remote Remote) error {
	return activity.Record(ctx, q, activity.Entry{Workspace: workspace, Actor: actor, Action: action, ResourceType: "repository",
		Resource: id, Repository: id, Outcome: "success", Metadata: map[string]string{"repository": remote.Owner + "/" + remote.Name}})
}

// List returns connected repositories that the actor can read on GitHub. A page can be short while a cursor is returned.
func (s *Service) List(ctx context.Context, actor, workspace uuid.UUID, limit int, after pgtype.UUID) (Page[Repository], error) {
	if _, err := memberRole(ctx, s.queries, actor, workspace); err != nil {
		return Page[Repository]{}, err
	}
	rows, err := s.queries.ListMemberRepositories(ctx, sqlc.ListMemberRepositoriesParams{WorkspaceID: workspace, ActorID: actor, AfterID: after, PageLimit: int32(limit + 1)})
	if err != nil {
		return Page[Repository]{}, err
	}
	page := Page[Repository]{Items: []Repository{}}
	if len(rows) > limit {
		rows = rows[:limit]
		next := rows[limit-1].ID.String()
		page.NextCursor = &next
	}
	managed, err := s.queries.IsGitHubManaged(ctx, workspace)
	if err != nil {
		return Page[Repository]{}, err
	}
	var remotes map[uuid.UUID]Remote
	if managed {
		remotes, err = s.managedRemotes(ctx, actor, workspace, rows)
	} else {
		references := make([]reference, 0, len(rows))
		for _, row := range rows {
			references = append(references, reference{row.ID, row.GithubRepoID, row.OwnerName, row.RepoName})
		}
		remotes, err = s.readable(ctx, actor, references)
		if err == nil {
			// The direct check is not enough when GitHub began to manage the workspace in the meantime.
			managed, err = s.queries.IsGitHubManaged(ctx, workspace)
			if err == nil && managed {
				err = ErrStateChanged
			}
		}
	}
	if err != nil {
		return Page[Repository]{}, err
	}
	if _, err := memberRole(ctx, s.queries, actor, workspace); err != nil {
		return Page[Repository]{}, err
	}
	for _, row := range rows {
		if remote, ok := remotes[row.ID]; ok {
			page.Items = append(page.Items, merge(row.ID, row.WorkspaceID, row.State, remote))
		}
	}
	return page, nil
}

// managedRemotes returns the listed repositories that the actor can access through their stored installation.
// Repositories whose installation or state changed while GitHub responded are left out.
func (s *Service) managedRemotes(ctx context.Context, actor, workspace uuid.UUID, listed []sqlc.ListMemberRepositoriesRow) (map[uuid.UUID]Remote, error) {
	ids := make([]uuid.UUID, 0, len(listed))
	states := make(map[uuid.UUID]string, len(listed))
	for _, row := range listed {
		ids = append(ids, row.ID)
		states[row.ID] = row.State
	}
	params := sqlc.ListRepositoriesByIDParams{WorkspaceID: workspace, RepositoryIds: ids}
	rows, err := s.queries.ListRepositoriesByID(ctx, params)
	if err != nil {
		return nil, err
	}
	remotes, failed, err := s.installedRemotes(ctx, actor, workspace, rows)
	if err != nil {
		return nil, err
	}
	if failed != nil {
		return nil, failed
	}
	current, err := s.queries.ListRepositoriesByID(ctx, params)
	if err != nil {
		return nil, err
	}
	installations := make(map[uuid.UUID]int64, len(current))
	for _, row := range current {
		if row.State == states[row.ID] {
			installations[row.ID] = row.GithubInstallationID
		}
	}
	for _, row := range rows {
		if installation, ok := installations[row.ID]; !ok || installation != row.GithubInstallationID {
			delete(remotes, row.ID)
		}
	}
	return remotes, nil
}

// access is a connected repository that the actor may use through both workspace membership and GitHub.
type access struct {
	row    sqlc.GetMemberRepositoryRow
	remote Remote
	token  string
}

func (s *Service) memberRepository(ctx context.Context, actor, id uuid.UUID, manage bool) (sqlc.GetMemberRepositoryRow, error) {
	row, err := s.queries.GetMemberRepository(ctx, sqlc.GetMemberRepositoryParams{RepositoryID: id, ActorID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return row, apperr.ErrNotFound
	}
	if err != nil {
		return row, err
	}
	if manage && !canManage(row.Role) {
		return row, apperr.ErrForbidden
	}
	return row, nil
}

func (s *Service) authorize(ctx context.Context, actor, id uuid.UUID, manage bool) (access, error) {
	row, err := s.memberRepository(ctx, actor, id, manage)
	if err != nil {
		return access{}, err
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return access{}, err
	}
	managed, err := s.queries.IsGitHubManaged(ctx, row.WorkspaceID)
	if err != nil {
		return access{}, err
	}
	var remote Remote
	if managed {
		remote, err = LookupInstalled(ctx, s.provider, token, row.GithubInstallationID, row.GithubRepoID, row.OwnerName, row.RepoName)
	} else {
		remote, err = Lookup(ctx, s.provider, token, row.GithubRepoID, row.OwnerName, row.RepoName)
	}
	if err != nil {
		return access{}, err
	}
	row, err = s.memberRepository(ctx, actor, id, manage)
	if err != nil {
		return access{}, err
	}
	return access{row: row, remote: remote, token: token}, nil
}

func (s *Service) Get(ctx context.Context, actor, id uuid.UUID) (Repository, error) {
	current, err := s.authorize(ctx, actor, id, false)
	if err != nil {
		return Repository{}, err
	}
	return merge(id, current.row.WorkspaceID, current.row.State, current.remote), nil
}

// Proof is the local repository state under which GitHub access was confirmed.
// The caller rechecks it under its local transaction lock.
type Proof struct {
	CanWrite     bool
	Installation int64
	State        string
}

func (p Proof) Active() bool { return p.State == "active" }

// BranchTarget carries the current provider identity and user credential for a branch operation.
// Callers must recheck Proof under the workspace/repository lock before a mutation.
type BranchTarget struct {
	Proof  Proof
	Remote Remote
	Token  string
}

func (s *Service) BranchTarget(ctx context.Context, actor, workspace, id uuid.UUID, write bool) (BranchTarget, error) {
	row, err := s.memberRepository(ctx, actor, id, false)
	if err != nil {
		return BranchTarget{}, err
	}
	if row.WorkspaceID != workspace || (write && row.State != "active") {
		return BranchTarget{}, apperr.ErrNotFound
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return BranchTarget{}, err
	}
	remote, err := LookupInstalled(ctx, s.provider, token, row.GithubInstallationID, row.GithubRepoID, row.OwnerName, row.RepoName)
	if err != nil {
		return BranchTarget{}, err
	}
	if write && remote.Permission < Push {
		return BranchTarget{}, apperr.ErrForbidden
	}
	current, err := s.memberRepository(ctx, actor, id, false)
	if err != nil {
		return BranchTarget{}, err
	}
	if current.WorkspaceID != workspace || current.GithubInstallationID != row.GithubInstallationID || current.GithubRepoID != row.GithubRepoID || current.State != row.State {
		return BranchTarget{}, ErrStateChanged
	}
	return BranchTarget{Proof: Proof{Installation: current.GithubInstallationID, State: current.State}, Remote: remote, Token: token}, nil
}

// UsableInstallation proves current access to an active, connected repository.
func (s *Service) UsableInstallation(ctx context.Context, actor, workspace, id uuid.UUID) (Proof, error) {
	return s.prove(ctx, actor, workspace, id, false)
}

// ReadableInstallation also accepts an inactive repository. The GitHub check stays the same, so that
// disconnecting a public repository does not open its tasks to more people.
func (s *Service) ReadableInstallation(ctx context.Context, actor, workspace, id uuid.UUID) (Proof, error) {
	return s.prove(ctx, actor, workspace, id, true)
}

func (s *Service) prove(ctx context.Context, actor, workspace, id uuid.UUID, allowInactive bool) (Proof, error) {
	row, err := s.memberRepository(ctx, actor, id, false)
	if err != nil {
		return Proof{}, err
	}
	if row.WorkspaceID != workspace || (row.State != "active" && !allowInactive) {
		return Proof{}, apperr.ErrNotFound
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return Proof{}, err
	}
	remote, err := LookupInstalled(ctx, s.provider, token, row.GithubInstallationID, row.GithubRepoID, row.OwnerName, row.RepoName)
	if err != nil {
		return Proof{}, err
	}
	current, err := s.memberRepository(ctx, actor, id, false)
	if err != nil {
		return Proof{}, err
	}
	if current.State != row.State {
		return Proof{}, ErrStateChanged
	}
	if current.WorkspaceID != workspace || current.GithubInstallationID != row.GithubInstallationID || current.GithubRepoID != row.GithubRepoID {
		return Proof{}, apperr.ErrNotFound
	}
	managed, err := s.queries.IsGitHubManaged(ctx, workspace)
	if err != nil {
		return Proof{}, err
	}
	canWrite := !managed || remote.Permission >= Push
	if !allowInactive && !canWrite {
		return Proof{}, apperr.ErrForbidden
	}
	return Proof{Installation: current.GithubInstallationID, State: current.State, CanWrite: canWrite}, nil
}

// Proofs proves access to several repositories with one scan per installation. Repositories without access are
// left out. When an installation could not be checked, failed holds the reason and the other proofs are still valid.
// The caller must check workspace membership.
func (s *Service) Proofs(ctx context.Context, actor, workspace uuid.UUID, ids []uuid.UUID, allowInactive bool) (proofs map[uuid.UUID]Proof, failed, err error) {
	proofs = make(map[uuid.UUID]Proof, len(ids))
	if len(ids) == 0 {
		return proofs, nil, nil
	}
	rows, err := s.queries.ListRepositoriesByID(ctx, sqlc.ListRepositoriesByIDParams{WorkspaceID: workspace, RepositoryIds: ids})
	if err != nil {
		return nil, nil, err
	}
	if !allowInactive {
		rows = slices.DeleteFunc(rows, func(row sqlc.ListRepositoriesByIDRow) bool { return row.State != "active" })
	}
	remotes, failed, err := s.installedRemotes(ctx, actor, workspace, rows)
	if err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		if _, ok := remotes[row.ID]; ok {
			proofs[row.ID] = Proof{Installation: row.GithubInstallationID, State: row.State}
		}
	}
	return proofs, failed, nil
}

// installedRemotes returns the given repositories that the actor can access through their stored installation.
// failed holds the reason when an installation could not be checked. The other results are still valid.
// Only lists may use it: in a managed workspace it reuses access that GitHub confirmed for at most DefaultReconcileTTL.
func (s *Service) installedRemotes(ctx context.Context, actor, workspace uuid.UUID, rows []sqlc.ListRepositoriesByIDRow) (remotes map[uuid.UUID]Remote, failed, err error) {
	if len(rows) == 0 {
		return map[uuid.UUID]Remote{}, nil, nil
	}
	defer func() {
		// An ended authorization proves nothing about any workspace of the user. Other failures may be temporary.
		if errors.Is(err, auth.ErrGitHubAuthorization) {
			s.access.forgetActor(actor)
		}
	}()
	epoch, managed, err := s.membershipEpoch(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}
	// The token is read even when the cache can answer, so a deleted authorization ends access at once.
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return nil, nil, err
	}
	if !managed {
		return s.scanRemotes(ctx, token, rows) // without an epoch nothing could end the reuse early
	}
	wanted := make([]accessRef, 0, len(rows))
	for _, row := range rows {
		wanted = append(wanted, accessRef{row.GithubInstallationID, row.GithubRepoID})
	}
	if known, ok := s.access.get(actor, workspace, epoch, wanted); ok {
		return remembered(rows, known), nil, nil
	}
	// Parallel requests of one page load wait here for the first one and then usually find its result.
	unlock, err := s.reads.Lock(ctx, actor)
	if err != nil {
		return nil, nil, err
	}
	unlock = sync.OnceFunc(unlock)
	defer unlock()
	// The start time, generation and epoch are taken in this order before GitHub is read. A change after any of them
	// then keeps the result from being reused.
	started, generation := s.access.clock(), s.access.generation(actor, workspace)
	// The authorization can end or be renewed during the wait.
	if token, err = s.tokens.GitHubToken(ctx, actor); err != nil {
		return nil, nil, err
	}
	epoch, managed, err = s.membershipEpoch(ctx, workspace)
	if err != nil {
		return nil, nil, err
	}
	if !managed {
		unlock() // an unmanaged workspace needs no lock
		return s.scanRemotes(ctx, token, rows)
	}
	if known, ok := s.access.get(actor, workspace, epoch, wanted); ok {
		return remembered(rows, known), nil, nil
	}
	remotes, failed, err = s.scanRemotes(ctx, token, rows)
	if err != nil {
		return nil, nil, err
	}
	confirmed := make(map[accessRef]Remote, len(remotes))
	var refused []accessRef
	for _, row := range rows {
		ref := accessRef{row.GithubInstallationID, row.GithubRepoID}
		if remote, ok := remotes[row.ID]; ok {
			confirmed[ref] = remote
		} else if failed == nil { // otherwise the repository may only be unchecked
			refused = append(refused, ref)
		}
	}
	s.access.put(actor, workspace, generation, epoch, started, confirmed, refused)
	return remotes, failed, nil
}

// membershipEpoch reports managed as false when GitHub does not manage the workspace.
func (s *Service) membershipEpoch(ctx context.Context, workspace uuid.UUID) (epoch int64, managed bool, err error) {
	state, err := s.queries.GetRosterState(ctx, sqlc.GetRosterStateParams{MaxAgeSeconds: MaxRosterAge.Seconds(), WorkspaceID: workspace})
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	return state.MembershipEpoch, err == nil, err
}

func remembered(rows []sqlc.ListRepositoriesByIDRow, known map[accessRef]Remote) map[uuid.UUID]Remote {
	remotes := make(map[uuid.UUID]Remote, len(rows))
	for _, row := range rows {
		remotes[row.ID] = known[accessRef{row.GithubInstallationID, row.GithubRepoID}]
	}
	return remotes
}

// scanRemotes reads the access from GitHub for installedRemotes.
// The installation list and the scans run together, so a scan counts only when the list confirms its installation.
func (s *Service) scanRemotes(ctx context.Context, token string, rows []sqlc.ListRepositoriesByIDRow) (remotes map[uuid.UUID]Remote, failed, err error) {
	remotes = make(map[uuid.UUID]Remote, len(rows))
	// GitHub repository IDs are global, but the proof is for the stored installation only.
	type scan struct {
		ctx    context.Context
		cancel context.CancelFunc
		wanted []int64
		found  map[int64]Remote
		err    error
	}
	scans := map[int64]*scan{}
	for _, row := range rows {
		current := scans[row.GithubInstallationID]
		if current == nil {
			current = &scan{}
			current.ctx, current.cancel = context.WithCancel(ctx)
			defer current.cancel()
			scans[row.GithubInstallationID] = current
		}
		current.wanted = append(current.wanted, row.GithubRepoID)
	}
	var installations []int64
	var listErr error
	var list sync.WaitGroup
	list.Go(func() {
		installations, listErr = s.provider.Installations(ctx, token)
		for installation, current := range scans {
			if listErr != nil || !slices.Contains(installations, installation) {
				current.cancel() // its result cannot count
			}
		}
	})
	var group errgroup.Group
	group.SetLimit(parallel)
	for installation, current := range scans {
		group.Go(func() error {
			current.found, current.err = scanInstallation(current.ctx, s.provider, token, installation, current.wanted)
			return nil
		})
	}
	group.Wait()
	list.Wait()
	if listErr != nil {
		return nil, nil, listErr
	}
	for installation, current := range scans {
		if !slices.Contains(installations, installation) {
			delete(scans, installation)
			continue
		}
		if errors.Is(current.err, auth.ErrGitHubAuthorization) {
			return nil, nil, current.err
		}
		if failed == nil {
			failed = current.err
		}
	}
	for _, row := range rows {
		if current, listed := scans[row.GithubInstallationID]; listed {
			if remote, ok := current.found[row.GithubRepoID]; ok {
				remotes[row.ID] = remote
			}
		}
	}
	return remotes, failed, nil
}

func (s *Service) Disconnect(ctx context.Context, actor, id uuid.UUID) (Repository, error) {
	current, err := s.authorize(ctx, actor, id, true)
	if err != nil {
		return Repository{}, err
	}
	workspace := current.row.WorkspaceID
	result := merge(id, workspace, "disconnected", current.remote)
	disconnect := func(q *sqlc.Queries) (managed bool, err error) {
		if managed, err = q.IsGitHubManaged(ctx, workspace); err != nil {
			return false, err
		}
		if managed && current.remote.Permission < Admin {
			return false, apperr.ErrForbidden
		}
		if _, err := q.DisconnectRepository(ctx, sqlc.DisconnectRepositoryParams{ID: id, WorkspaceID: workspace}); errors.Is(err, pgx.ErrNoRows) {
			return false, errNoChange
		} else if err != nil {
			return false, err
		}
		if managed {
			// An empty roster would remove every non-owner member, so the last repository cannot be disconnected.
			if remaining, err := q.ManagedRepositories(ctx, workspace); err != nil {
				return false, err
			} else if len(remaining) == 0 {
				return false, &apperr.Conflict{Code: "repository_required", Message: "A GitHub-managed workspace needs at least one connected repository"}
			}
		}
		return managed, nil
	}
	err = s.changeRepositories(ctx, actor, workspace, current.token, disconnect, func(q *sqlc.Queries) error {
		return record(ctx, q, actor, workspace, id, "repository.disconnected", current.remote)
	})
	if err != nil && !errors.Is(err, errNoChange) {
		return Repository{}, err
	}
	return result, nil
}

// Branches lists existing branches whose name contains the query. GitHub has no substring search, so pages are scanned
// and a page can be short while a cursor is returned. protected lists only the branches that a GitHub rule covers, without
// their authors, because it only answers which names are protected.
func (s *Service) Branches(ctx context.Context, actor, id uuid.UUID, limit int, cursor, query string, protected bool) (Page[RemoteBranch], error) {
	at, err := parsePosition(cursor)
	if err != nil || at.installation != 0 {
		return Page[RemoteBranch]{}, apperr.ErrInvalid
	}
	ctx = WithLookupMemo(ctx) // authorize already read the installation for a managed workspace
	current, err := s.authorize(ctx, actor, id, false)
	if err != nil {
		return Page[RemoteBranch]{}, err
	}
	if current.row.State != "active" {
		return Page[RemoteBranch]{}, errNotConnected
	}
	remote, err := LookupInstallation(ctx, memoized(s.provider), current.token, current.row.GithubInstallationID, current.row.GithubRepoID)
	if err != nil {
		return Page[RemoteBranch]{}, err
	}
	query = strings.ToLower(query)
	page := Page[RemoteBranch]{Items: []RemoteBranch{}}
	finish := func() (Page[RemoteBranch], error) {
		if !protected {
			s.attachAuthors(ctx, current.token, remote, page.Items)
		}
		row, err := s.memberRepository(ctx, actor, id, false)
		if err != nil {
			return Page[RemoteBranch]{}, err
		}
		if row.State != "active" || row.GithubInstallationID != current.row.GithubInstallationID {
			return Page[RemoteBranch]{}, errNotConnected
		}
		return page, nil
	}
	for range maxScanPages {
		branches, more, err := s.provider.Branches(ctx, current.token, remote.Owner, remote.Name, at.page, protected)
		if apperr.NoAccess(err) {
			return Page[RemoteBranch]{}, apperr.ErrNotFound
		}
		if err != nil {
			return Page[RemoteBranch]{}, err
		}
		for ; at.offset < len(branches); at.offset++ {
			if !strings.Contains(strings.ToLower(branches[at.offset].Name), query) {
				continue
			}
			if len(page.Items) == limit {
				next := at.String()
				page.NextCursor = &next
				return finish()
			}
			page.Items = append(page.Items, branches[at.offset])
		}
		if !more {
			return finish()
		}
		at.page, at.offset = at.page+1, 0
	}
	next := at.String()
	page.NextCursor = &next
	return finish()
}

// attachAuthors adds the latest commit author to each branch. It is best effort and never fails the listing.
// Branches often share a commit and commits do not change, so each one is read once.
func (s *Service) attachAuthors(ctx context.Context, token string, remote Remote, items []RemoteBranch) {
	lookup, ok := s.provider.(CommitAuthors)
	if !ok {
		return
	}
	found := map[string]*CommitAuthor{}
	var missing []string
	for _, item := range items {
		if _, seen := found[item.SHA]; seen {
			continue
		}
		author, cached := s.authors.get(authorKey{remote.ID, item.SHA})
		found[item.SHA] = author
		if !cached {
			missing = append(missing, item.SHA)
		}
	}
	var mutex sync.Mutex
	var wg sync.WaitGroup
	slots := make(chan struct{}, parallel)
	for _, sha := range missing {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			author, err := lookup.CommitAuthor(ctx, token, remote.Owner, remote.Name, sha)
			if err != nil {
				return
			}
			s.authors.put(authorKey{remote.ID, sha}, author)
			mutex.Lock()
			defer mutex.Unlock()
			found[sha] = author
		})
	}
	wg.Wait()
	for i := range items {
		items[i].Author = found[items[i].SHA]
	}
}
