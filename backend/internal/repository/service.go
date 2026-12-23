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
	// actors and rosters keep parallel requests from repeating the same reconciliation or member synchronization.
	actors  keylock.Lock
	rosters keylock.Lock
	authors authorCache
}

func NewService(pool *pgxpool.Pool, provider Provider, tokens TokenSource, slug string, logger *slog.Logger) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), provider: provider, tokens: tokens, slug: slug, logger: logger, limit: middleware.UserLimit{Max: 120}, fresh: newFreshness(DefaultReconcileTTL)}
}

// SetReconcileTTL changes how long a GitHub membership reconciliation is reused. Zero reconciles on every request.
// Call it before the service handles requests.
func (s *Service) SetReconcileTTL(ttl time.Duration) { s.fresh = newFreshness(ttl) }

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

// Readable implements activity.Access.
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
func LookupInstallation(ctx context.Context, provider Provider, token string, installation, githubID int64) (Remote, error) {
	installations, err := provider.Installations(ctx, token)
	if err != nil {
		return Remote{}, err
	}
	if !slices.Contains(installations, installation) {
		return Remote{}, apperr.ErrNotFound
	}
	found, err := scanInstallation(ctx, provider, token, installation, []int64{githubID})
	if remote, ok := found[githubID]; ok {
		return remote, nil
	}
	if err != nil {
		return Remote{}, err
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
	references := make([]reference, 0, len(rows))
	for _, row := range rows {
		references = append(references, reference{row.ID, row.GithubRepoID, row.OwnerName, row.RepoName})
	}
	remotes, err := s.readable(ctx, actor, references)
	if err != nil {
		return Page[Repository]{}, err
	}
	managed, err := s.queries.IsGitHubManaged(ctx, workspace)
	if err != nil {
		return Page[Repository]{}, err
	}
	if managed {
		ids := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			ids = append(ids, row.ID)
		}
		allowed, err := s.ReadableBranchRepositories(ctx, actor, workspace, ids)
		if err != nil {
			return Page[Repository]{}, err
		}
		for id := range remotes {
			if !allowed[id] {
				delete(remotes, id)
			}
		}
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
	wanted := map[int64][]int64{}
	for _, row := range rows {
		if row.State == "active" || allowInactive {
			wanted[row.GithubInstallationID] = append(wanted[row.GithubInstallationID], row.GithubRepoID)
		}
	}
	if len(wanted) == 0 {
		return proofs, nil, nil
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return nil, nil, err
	}
	installations, err := s.provider.Installations(ctx, token)
	if err != nil {
		return nil, nil, err
	}
	// GitHub repository IDs are global, but the proof is for the stored installation only.
	type key struct{ installation, repository int64 }
	readable := map[key]bool{}
	var mutex sync.Mutex
	group, scanCtx := errgroup.WithContext(ctx)
	group.SetLimit(parallel)
	for installation, repositories := range wanted {
		if !slices.Contains(installations, installation) {
			continue
		}
		group.Go(func() error {
			found, err := scanInstallation(scanCtx, s.provider, token, installation, repositories)
			if errors.Is(err, auth.ErrGitHubAuthorization) {
				return err
			}
			mutex.Lock()
			defer mutex.Unlock()
			if err != nil && failed == nil {
				failed = err
			}
			for id := range found {
				readable[key{installation, id}] = true
			}
			return nil
		})
	}
	if err := group.Wait(); err != nil {
		return nil, nil, err
	}
	for _, row := range rows {
		if readable[key{row.GithubInstallationID, row.GithubRepoID}] {
			proofs[row.ID] = Proof{Installation: row.GithubInstallationID, State: row.State}
		}
	}
	return proofs, failed, nil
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
// and a page can be short while a cursor is returned.
func (s *Service) Branches(ctx context.Context, actor, id uuid.UUID, limit int, cursor, query string) (Page[RemoteBranch], error) {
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
		s.attachAuthors(ctx, current.token, remote, page.Items)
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
		branches, more, err := s.provider.Branches(ctx, current.token, remote.Owner, remote.Name, at.page)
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
