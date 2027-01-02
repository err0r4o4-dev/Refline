package branch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
)

var (
	errNotReady       = &apperr.Conflict{Code: "branch_not_ready", Message: "The branch is not available on GitHub"}
	errPullExists     = &apperr.Conflict{Code: "pull_request_exists", Message: "This branch already has an open pull request"}
	errPullNotOpen    = &apperr.Conflict{Code: "pull_request_not_open", Message: "This branch has no open pull request for its base branch"}
	errNothingToMerge = &apperr.Conflict{Code: "nothing_to_merge", Message: "The branch has no commits to merge"}
	errHeadChanged    = &apperr.Conflict{Code: "head_changed", Message: "The branch has new commits. Review the changes again"}
	errMergeConflict  = &apperr.Conflict{Code: "merge_conflict", Message: "The branch has conflicts with its base branch"}
	errMergeability   = &apperr.Conflict{Code: "mergeability_unknown", Message: "GitHub is still checking for conflicts. Try again shortly"}
	errMethod         = &apperr.Conflict{Code: "merge_method_not_allowed", Message: "The repository does not allow this merge method"}
	errInProgress     = &apperr.Conflict{Code: "action_in_progress", Message: "Another operation on this branch has no confirmed result yet"}
	errPermission     = &apperr.Conflict{Code: "github_permission_required", Message: "GitHub denied access to pull requests. The Refline GitHub App may need an updated permission approval"}
)

// PullRequestProvider reads and changes pull requests with the acting user's token.
type PullRequestProvider interface {
	RefProvider
	PullRequest(ctx context.Context, token, owner, repo string, number int64) (repository.PullRequest, error)
	FindOpenPullRequest(ctx context.Context, token, owner, repo, head, base string) (repository.PullRequest, error)
	LatestPullRequest(ctx context.Context, token, owner, repo, head, base string) (repository.PullRequest, error)
	MergedPullRequest(ctx context.Context, token, owner, repo, head, base string, since time.Time) (repository.PullRequest, error)
	CreatePullRequest(ctx context.Context, token, owner, repo, head, base, title, body string) (repository.PullRequest, error)
	MergePullRequest(ctx context.Context, token, owner, repo string, number int64, method, headSHA, commitTitle, commitMessage string) (string, error)
	Compare(ctx context.Context, token, owner, repo, base, head string) (repository.Changes, error)
	PullRequestChanges(ctx context.Context, token, owner, repo string, number int64) (repository.Changes, error)
	MergeMethods(ctx context.Context, token, owner, repo string) ([]string, error)
	Checks(ctx context.Context, token, owner, repo, sha string) repository.Checks
	BranchInUse(ctx context.Context, token, owner, repo, branch string) (bool, error)
	BranchProtected(ctx context.Context, token, owner, repo, branch string) (bool, error)
	ContainsCommit(ctx context.Context, token, owner, repo, head, sha string) (bool, error)
	CommitExists(ctx context.Context, token, owner, repo, sha string) (bool, error)
	DeleteBranchRef(ctx context.Context, token, owner, repo, branch string) error
}

// MergeService opens and merges pull requests, and deletes and restores branches, for branches that Refline created.
type MergeService struct {
	pool        *pgxpool.Pool
	q           *sqlc.Queries
	access      CreationAccess
	provider    PullRequestProvider
	branches    *CreationService
	logger      *slog.Logger
	sharedLimit *middleware.SharedLimit
	notifier    *notify.Service
	settler     *settle.Service
}

func NewMergeService(pool *pgxpool.Pool, access CreationAccess, provider PullRequestProvider, logger *slog.Logger) *MergeService {
	return &MergeService{pool: pool, q: sqlc.New(pool), access: access, provider: provider, branches: NewCreationService(pool, access, provider, logger), logger: logger}
}

func (s *MergeService) WithSharedLimit(limit *middleware.SharedLimit) *MergeService {
	s.sharedLimit = limit
	return s
}

// WithNotifications sends due messages after a request. Without it, events are only stored.
func (s *MergeService) WithNotifications(notifier *notify.Service) *MergeService {
	s.notifier = notifier
	return s
}

// WithSettler moves the task after a request that stored a merge.
func (s *MergeService) WithSettler(settler *settle.Service) *MergeService {
	s.settler = settler
	return s
}

type Action struct {
	ID        uuid.UUID `json:"id"`
	Kind      string    `json:"kind"`
	Status    string    `json:"status"`
	ErrorCode *string   `json:"error_code"`
}

type ActionResult struct {
	Action Action    `json:"action"`
	Branch Operation `json:"branch"`
}

func actionView(row sqlc.BranchAction) Action {
	return Action{ID: row.ID, Kind: row.Kind, Status: row.Status, ErrorCode: textPointer(row.ErrorCode)}
}

// denied explains a refusal of a pull request call. Repository access has already been confirmed at that point.
func denied(err error) error {
	if apperr.NoAccess(err) {
		return errPermission
	}
	return err
}

// subject is a branch that the actor may read, together with the evidence for that access.
type subject struct {
	actor  uuid.UUID
	row    sqlc.Branch
	task   sqlc.Task
	proofs map[uuid.UUID]repository.Proof
	target repository.BranchTarget
}

func (b *subject) owner() string { return b.target.Remote.Owner }
func (b *subject) repo() string  { return b.target.Remote.Name }

// matches reports whether the pull request merges this branch into its recorded base.
func (b *subject) matches(pull repository.PullRequest) bool {
	return pull.HeadBranch == b.row.BranchName && pull.BaseBranch == b.row.BaseBranch && pull.HeadRepositoryID == b.target.Remote.ID
}

func (s *MergeService) load(ctx context.Context, actor, id uuid.UUID) (*subject, error) {
	row, err := s.q.FindMemberBranch(ctx, sqlc.FindMemberBranchParams{ActorID: actor, BranchID: id})
	if err != nil {
		return nil, notFound(err)
	}
	task, err := s.q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: row.WorkspaceID, ID: row.TaskID})
	if err != nil {
		return nil, notFound(err)
	}
	target, err := s.access.BranchTarget(ctx, actor, row.WorkspaceID, row.RepositoryID, false)
	if err != nil {
		return nil, err
	}
	b := &subject{actor: actor, row: row, task: task, target: target, proofs: map[uuid.UUID]repository.Proof{row.RepositoryID: target.Proof}}
	if task.RepositoryID != row.RepositoryID {
		proof, err := s.access.ReadableInstallation(ctx, actor, row.WorkspaceID, task.RepositoryID)
		if err != nil {
			return nil, err
		}
		b.proofs[task.RepositoryID] = proof
	}
	return b, nil
}

// loadWritable also requires a role and push access that allow changes.
func (s *MergeService) loadWritable(ctx context.Context, actor, id uuid.UUID) (*subject, error) {
	b, err := s.load(ctx, actor, id)
	if err != nil {
		return nil, err
	}
	role, err := s.q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: b.row.WorkspaceID, UserID: actor})
	if err != nil {
		return nil, notFound(err)
	}
	if !writeRole(role) || b.target.Remote.Permission < repository.Push {
		return nil, apperr.ErrForbidden
	}
	return b, nil
}

// usable checks the task and the access to its repositories.
func (b *subject) usable() error {
	if b.task.ArchivedAt.Valid {
		return errChanged
	}
	for _, proof := range b.proofs {
		if !proof.Active() {
			return repository.ErrStateChanged
		}
	}
	return nil
}

// ready checks the local state that every change of an existing branch needs.
func (b *subject) ready() error {
	if err := b.usable(); err != nil {
		return err
	}
	if b.row.Status != "created" || b.row.DeletedAt.Valid {
		return errNotReady
	}
	return nil
}

// recheck reads the actor's access again, immediately before an attempt is reserved.
func (s *MergeService) recheck(ctx context.Context, actor uuid.UUID, b *subject) error {
	repository.ForgetLookups(ctx)
	current, err := s.access.BranchTarget(ctx, actor, b.row.WorkspaceID, b.row.RepositoryID, true)
	if err != nil {
		return err
	}
	if current.Proof != b.target.Proof || current.Remote.ID != b.target.Remote.ID || current.Remote.Owner != b.target.Remote.Owner || current.Remote.Name != b.target.Remote.Name {
		return repository.ErrStateChanged
	}
	b.target = current
	if b.task.RepositoryID != b.row.RepositoryID {
		proof, err := s.access.ReadableInstallation(ctx, actor, b.row.WorkspaceID, b.task.RepositoryID)
		if err != nil {
			return err
		}
		if proof != b.proofs[b.task.RepositoryID] {
			return repository.ErrStateChanged
		}
	}
	return nil
}

func (s *MergeService) current(ctx context.Context, q *sqlc.Queries, row sqlc.Branch) (*sqlc.PullRequest, error) {
	pulls, err := pullRequests(ctx, q, row.WorkspaceID, row.ID)
	if err != nil {
		return nil, err
	}
	if pull, ok := pulls[row.ID]; ok {
		return &pull, nil
	}
	return nil, nil
}

// refresh reads the latest pull request from GitHub, unless it is merged, and records what changed there.
// A closed one is read too, because GitHub can reopen it or move it back to the recorded base.
// A deleted branch keeps what was recorded, because its name can belong to a new branch by now.
// The remote result can be closed or belong to another base; only state says whether it can be merged here.
// Both results always describe the pull request that is current after the change.
func (s *MergeService) refresh(ctx context.Context, b *subject) (*repository.PullRequest, *sqlc.PullRequest, error) {
	stored, err := s.current(ctx, s.q, b.row)
	if err != nil || stored == nil || stored.State == "merged" || b.row.DeletedAt.Valid {
		return nil, stored, err
	}
	remote, err := s.provider.PullRequest(ctx, b.target.Token, b.owner(), b.repo(), stored.Number)
	if err != nil {
		return nil, nil, denied(err)
	}
	if state := b.state(remote); state != stored.State || remote.HeadSHA != stored.HeadSha {
		if _, _, err := s.record(ctx, b, nil, outcome{pull: &remote}); err != nil {
			return nil, nil, err
		}
		if stored, err = s.current(ctx, s.q, b.row); err != nil {
			return nil, nil, err
		}
		if stored != nil && stored.Number != remote.Number {
			return s.refresh(ctx, b)
		}
	}
	return &remote, stored, nil
}

// mergeable checks that GitHub can merge the reviewed head into the recorded base.
func (b *subject) mergeable(pull *repository.PullRequest, head string) error {
	switch {
	case pull == nil || b.state(*pull) != "open":
		return errPullNotOpen
	case pull.HeadSHA != head:
		return errHeadChanged
	case pull.Mergeable == nil:
		return errMergeability
	case !*pull.Mergeable:
		return errMergeConflict
	}
	return nil
}

// state maps GitHub's report to a stored state. A pull request that was moved to another base no longer
// belongs to this branch and base, so it counts as closed.
func (b *subject) state(pull repository.PullRequest) string {
	switch {
	case !b.matches(pull):
		return "closed"
	case pull.Merged:
		return "merged"
	case pull.Open:
		return "open"
	}
	return "closed"
}

func fingerprintAction(actor, id uuid.UUID, kind string, values ...string) []byte {
	body, _ := json.Marshal(struct {
		Actor, Branch uuid.UUID
		Kind          string
		Values        []string
	}{actor, id, kind, values})
	sum := sha256.Sum256(body)
	return sum[:]
}

// replay returns the recorded result for a repeated request. found is false for a new key.
func (s *MergeService) replay(ctx context.Context, actor uuid.UUID, b *subject, key uuid.UUID, hash []byte) (result ActionResult, found bool, err error) {
	params := sqlc.GetBranchActionByKeyParams{WorkspaceID: b.row.WorkspaceID, IdempotencyKey: key}
	action, err := s.q.GetBranchActionByKey(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActionResult{}, false, nil
	}
	if err != nil {
		return ActionResult{}, true, err
	}
	if action.RequestedBy != actor {
		return ActionResult{}, true, apperr.ErrNotFound
	}
	if action.BranchID != b.row.ID || !bytes.Equal(action.RequestFingerprint, hash) {
		return ActionResult{}, true, errKey
	}
	if err := s.reconcile(ctx, b); err != nil {
		return ActionResult{}, true, err
	}
	if action, err = s.q.GetBranchActionByKey(ctx, params); err != nil {
		return ActionResult{}, true, err
	}
	result, err = s.result(ctx, actor, b, action)
	return result, true, err
}

func (s *MergeService) result(ctx context.Context, actor uuid.UUID, b *subject, action sqlc.BranchAction) (ActionResult, error) {
	// Confirm local authorization again before disclosing the outcome.
	if err := s.branches.checkReadContext(ctx, actor, b.task, b.proofs); err != nil {
		return ActionResult{}, err
	}
	// Another request can have finished the action after this one read the branch.
	row, err := s.q.FindMemberBranch(ctx, sqlc.FindMemberBranchParams{ActorID: actor, BranchID: b.row.ID})
	if err != nil {
		return ActionResult{}, notFound(err)
	}
	b.row = row
	pulls, err := pullRequests(ctx, s.q, b.row.WorkspaceID, b.row.ID)
	if err != nil {
		return ActionResult{}, err
	}
	return ActionResult{Action: actionView(action), Branch: branchView(b.row, b.task.ArchivedAt.Valid, b.owner(), b.repo(), pulls)}, nil
}

type attempt struct {
	kind, method, sha string
	pull              *sqlc.PullRequest
	key               uuid.UUID
	hash              []byte
}

// permitted checks the branch rule of a merge or a deletion. Opening a pull request and restoring have none.
func (b *subject) permitted(ctx context.Context, q *sqlc.Queries, actor uuid.UUID, kind string) error {
	switch kind {
	case "merge":
		return branchrule.Check(ctx, q, b.row.WorkspaceID, b.row.RepositoryID, actor, b.row.BaseBranch, branchrule.Merge)
	case "delete":
		return branchrule.Check(ctx, q, b.row.WorkspaceID, b.row.RepositoryID, actor, b.row.BranchName, branchrule.Delete)
	}
	return nil
}

// reserve claims the single active attempt on the branch before the provider call.
func (s *MergeService) reserve(ctx context.Context, actor uuid.UUID, b *subject, a attempt) (sqlc.BranchAction, bool, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return sqlc.BranchAction{}, false, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.BranchAction{}, false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	if _, err := lockContext(ctx, q, actor, b.task, b.proofs); err != nil {
		return sqlc.BranchAction{}, false, err
	}
	// The rules can have changed since the first check. The lock keeps them as they are now.
	if err := b.permitted(ctx, q, actor, a.kind); err != nil {
		return sqlc.BranchAction{}, false, err
	}
	row, err := q.LockBranch(ctx, sqlc.LockBranchParams{WorkspaceID: b.row.WorkspaceID, ID: b.row.ID})
	if err != nil {
		return sqlc.BranchAction{}, false, notFound(err)
	}
	if a.kind == "restore" {
		if err := (&subject{row: row}).restorable(a.sha); err != nil {
			return sqlc.BranchAction{}, false, err
		}
	} else if row.Status != "created" || row.DeletedAt.Valid {
		return sqlc.BranchAction{}, false, errNotReady
	}
	switch a.kind {
	case "restore":
	case "delete":
		pull, err := s.merged(ctx, q, row)
		if err != nil {
			return sqlc.BranchAction{}, false, err
		}
		if (pull == nil) != (a.pull == nil) || (pull != nil && pull.ID != a.pull.ID) {
			return sqlc.BranchAction{}, false, repository.ErrStateChanged
		}
	default:
		stored, err := s.current(ctx, q, row)
		if err != nil {
			return sqlc.BranchAction{}, false, err
		}
		if a.pull != nil && (stored == nil || stored.ID != a.pull.ID || stored.State != "open") {
			return sqlc.BranchAction{}, false, errPullNotOpen
		}
		if a.pull == nil && stored != nil && stored.State == "open" {
			return sqlc.BranchAction{}, false, errPullExists
		}
	}
	var pullID pgtype.UUID
	if a.pull != nil {
		pullID = pgtype.UUID{Bytes: a.pull.ID, Valid: true}
	}
	action, err := q.ReserveBranchAction(ctx, sqlc.ReserveBranchActionParams{ID: id, WorkspaceID: row.WorkspaceID, BranchID: row.ID, PullRequestID: pullID, Kind: a.kind,
		ExpectedSha: nullableText(a.sha), Method: nullableText(a.method), IdempotencyKey: a.key, RequestFingerprint: a.hash, RequestedBy: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		action, err = q.GetBranchActionByKey(ctx, sqlc.GetBranchActionByKeyParams{WorkspaceID: row.WorkspaceID, IdempotencyKey: a.key})
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.BranchAction{}, false, errInProgress
		}
		return action, false, err
	}
	if err != nil {
		return sqlc.BranchAction{}, false, err
	}
	if a.kind == "restore" {
		err = q.ClaimBranchRestore(ctx, sqlc.ClaimBranchRestoreParams{WorkspaceID: row.WorkspaceID, ID: row.ID})
		var failure *pgconn.PgError
		if errors.As(err, &failure) && failure.ConstraintName == "branches_active_name_idx" {
			err = errName
		}
	}
	if err != nil {
		return sqlc.BranchAction{}, false, err
	}
	return action, true, tx.Commit(ctx)
}

// outcome is what a provider call or a later reading of GitHub established.
type outcome struct {
	status, code string // Empty when no action finished.
	pull         *repository.PullRequest
	mergedBy     uuid.UUID // Set when this service performed the merge itself.
	// deletedSHA is set only by the request that deleted the branch. A deletion confirmed later can have missed a push.
	deletedSHA string
	landed     bool // Set when a deletion after a merge without a pull request lost no commits.
	pushed     bool // Set when a restored branch already has newer commits.
}

// record stores the pull request, the action's result and their activity in one transaction.
// The branch lock serializes writers, so a merge is recorded once.
func (s *MergeService) record(ctx context.Context, b *subject, action *sqlc.BranchAction, o outcome) (*sqlc.BranchAction, *sqlc.PullRequest, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	if b.row, err = q.LockBranch(ctx, sqlc.LockBranchParams{WorkspaceID: b.row.WorkspaceID, ID: b.row.ID}); err != nil {
		return nil, nil, err
	}
	var stored *sqlc.PullRequest
	if o.pull != nil {
		if stored, err = savePull(ctx, q, b, *o.pull, o.mergedBy); err != nil {
			return nil, nil, err
		}
	}
	if action != nil && action.Kind == "open_pr" && o.status == "succeeded" && stored == nil {
		// GitHub reopened a pull request of an earlier branch with the same name.
		o.status, o.code = "failed", errInUse.Code
	}
	if action == nil || o.status == "" {
		return nil, stored, tx.Commit(ctx)
	}
	params := sqlc.FinishBranchActionParams{WorkspaceID: action.WorkspaceID, ID: action.ID, Status: o.status, ErrorCode: nullableText(o.code)}
	if stored != nil {
		params.PullRequestID = pgtype.UUID{Bytes: stored.ID, Valid: true}
	}
	finished, err := q.FinishBranchAction(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		// Another request already recorded a final result.
		finished, err = q.GetBranchActionByKey(ctx, sqlc.GetBranchActionByKeyParams{WorkspaceID: action.WorkspaceID, IdempotencyKey: action.IdempotencyKey})
		if err != nil {
			return nil, nil, err
		}
		return &finished, stored, tx.Commit(ctx)
	}
	if err != nil {
		return nil, nil, err
	}
	switch {
	case finished.Kind == "open_pr" && finished.Status == "succeeded" && stored != nil:
		err = b.recordActivity(ctx, q, finished.RequestedBy, "branch.pr_opened", "success", stored.Number)
	case finished.Kind == "merge" && finished.Status == "failed":
		err = b.recordActivity(ctx, q, finished.RequestedBy, "branch.merge_failed", "failure", 0)
	case finished.Kind == "delete" && finished.Status == "succeeded":
		name := "branch.deleted"
		if !finished.PullRequestID.Valid && !o.landed {
			name = "branch.deleted_unmerged"
		}
		if b.row, err = q.MarkBranchDeleted(ctx, sqlc.MarkBranchDeletedParams{WorkspaceID: b.row.WorkspaceID, ID: b.row.ID, DeletedSha: nullableText(o.deletedSHA)}); err == nil {
			err = b.recordActivity(ctx, q, finished.RequestedBy, name, "success", 0)
		}
	case finished.Kind == "delete" && finished.Status == "failed":
		err = b.recordActivity(ctx, q, finished.RequestedBy, "branch.delete_failed", "failure", 0)
	case finished.Kind == "restore" && finished.Status != "unknown":
		name, result, restored := "branch.restore_failed", "failure", finished.Status == "succeeded"
		if restored {
			name, result = "branch.restored", "success"
		}
		if restored && !o.pushed {
			if err := q.ClearNewWork(ctx, sqlc.ClearNewWorkParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID, HeadSha: action.ExpectedSha.String}); err != nil {
				return nil, nil, err
			}
		}
		if b.row, err = q.FinishBranchRestore(ctx, sqlc.FinishBranchRestoreParams{WorkspaceID: b.row.WorkspaceID, ID: b.row.ID, Restored: restored}); err == nil {
			err = b.recordActivity(ctx, q, finished.RequestedBy, name, result, 0)
		}
	}
	if err != nil {
		return nil, nil, err
	}
	return &finished, stored, tx.Commit(ctx)
}

func (b *subject) recordActivity(ctx context.Context, q *sqlc.Queries, actor uuid.UUID, name, result string, number int64) error {
	metadata := map[string]string{"branch_name": b.row.BranchName, "base_branch": b.row.BaseBranch}
	if number > 0 {
		metadata["number"] = strconv.FormatInt(number, 10)
	}
	return activity.Record(ctx, q, activity.Entry{Workspace: b.row.WorkspaceID, Actor: actor, Action: name, ResourceType: "branch", Resource: b.row.ID, Repository: b.row.RepositoryID, Outcome: result, Metadata: metadata})
}

// clockTolerance covers the difference between GitHub's clock, which reports whole seconds, and the database's.
const clockTolerance = time.Minute

// ApplyEvent stores what a verified webhook reports about a pull request, for every workspace that tracks its branch.
// It uses the caller's transaction. Pull requests from forks and of branches that Refline did not create are ignored.
func ApplyEvent(ctx context.Context, q *sqlc.Queries, installation, repositoryID int64, pull repository.PullRequest) error {
	if pull.HeadRepositoryID != repositoryID {
		return nil
	}
	rows, err := q.LockBranchesForPullRequest(ctx, sqlc.LockBranchesForPullRequestParams{GithubInstallationID: installation, GithubRepoID: repositoryID, BranchName: pull.HeadBranch, PullCreatedAt: pull.CreatedAt.Add(clockTolerance)})
	if err != nil {
		return err
	}
	for _, row := range rows {
		b := &subject{row: row, target: repository.BranchTarget{Remote: repository.Remote{ID: repositoryID}}}
		if !b.matches(pull) {
			// Only a pull request that was moved away from the recorded base is of interest.
			_, err := q.GetPullRequestByNumber(ctx, sqlc.GetPullRequestByNumberParams{WorkspaceID: row.WorkspaceID, BranchID: row.ID, Number: pull.Number})
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
		}
		if _, err := savePull(ctx, q, b, pull, uuid.Nil); err != nil {
			return err
		}
	}
	return nil
}

// savePull applies GitHub's report to the stored pull request and records the first report of a merge as activity.
// The caller holds the branch lock. The result is nil when an outdated report concerns an unknown pull request, or when the pull request belongs to an earlier branch with the same name.
func savePull(ctx context.Context, q *sqlc.Queries, b *subject, pull repository.PullRequest, mergedBy uuid.UUID) (*sqlc.PullRequest, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	key := sqlc.GetPullRequestByNumberParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID, Number: pull.Number}
	previous, err := q.GetPullRequestByNumber(ctx, key)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	if previous.ID == uuid.Nil {
		if other, err := usedWhileDeleted(ctx, q, b, pull); other || err != nil {
			return nil, err
		}
	}
	params := sqlc.UpsertPullRequestParams{ID: id, WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID, RepositoryID: b.row.RepositoryID, Number: pull.Number,
		State: b.state(pull), HeadSha: pull.HeadSHA, ProviderUpdatedAt: pull.UpdatedAt}
	if params.State == "merged" {
		params.MergeSha, params.MergedAt = nullableText(pull.MergeSHA), pgtype.Timestamptz{Time: pull.MergedAt, Valid: true}
		if mergedBy == uuid.Nil && pull.MergedBy > 0 {
			mergedBy, err = q.FindMemberIDByGitHubID(ctx, sqlc.FindMemberIDByGitHubIDParams{WorkspaceID: b.row.WorkspaceID, GithubID: pull.MergedBy})
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return nil, err
			}
		}
		params.MergedBy = pgtype.UUID{Bytes: mergedBy, Valid: mergedBy != uuid.Nil}
	}
	if params.State == "open" {
		if err := q.CloseSupersededPullRequests(ctx, sqlc.CloseSupersededPullRequestsParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID, Number: pull.Number, ProviderUpdatedAt: pull.UpdatedAt}); err != nil {
			return nil, err
		}
		newer, err := q.HasOtherOpenPullRequest(ctx, sqlc.HasOtherOpenPullRequestParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID, Number: pull.Number})
		if err != nil {
			return nil, err
		}
		if newer && previous.ID == uuid.Nil {
			return nil, nil
		}
		if newer {
			return &previous, nil
		}
	}
	stored, err := q.UpsertPullRequest(ctx, params)
	if errors.Is(err, pgx.ErrNoRows) {
		stored, err = q.GetPullRequestByNumber(ctx, key)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return &stored, nil
	}
	if err != nil {
		return nil, err
	}
	if stored.State == "merged" && previous.State != "merged" {
		if err := b.recordActivity(ctx, q, uuid.UUID(stored.MergedBy.Bytes), "branch.merged", "success", stored.Number); err != nil {
			return nil, err
		}
		if err := notify.Enqueue(ctx, q, "merged", stored.ID); err != nil {
			return nil, err
		}
	}
	return &stored, nil
}

// usedWhileDeleted reports whether the pull request belongs to another branch that had the name while this one was deleted.
// One that outlived the restore belongs to this branch, because GitHub has only one branch with the name. So does one for the
// restored commit: the branch was restored and merged on GitHub before Refline recorded the restore.
func usedWhileDeleted(ctx context.Context, q *sqlc.Queries, b *subject, pull repository.PullRequest) (bool, error) {
	if pull.Open {
		return false, nil
	}
	restored, err := q.RestoreAfterPullRequest(ctx, sqlc.RestoreAfterPullRequestParams{WorkspaceID: b.row.WorkspaceID, BranchID: b.row.ID, PullCreatedAt: pull.CreatedAt})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return pull.HeadSHA != restored.ExpectedSha.String && (!pull.Merged || pull.MergedAt.Before(restored.AttemptedAt)), nil
}

const maxMessageRunes = 4000

func validTitle(title string) bool {
	return title != "" && utf8.ValidString(title) && utf8.RuneCountInString(title) <= 256 && !strings.ContainsFunc(title, unicode.IsControl)
}

func normalizeBody(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	return strings.TrimSpace(value)
}

func validBody(body string) bool {
	return body != "" && utf8.ValidString(body) && utf8.RuneCountInString(body) <= maxMessageRunes && !strings.ContainsFunc(body, func(r rune) bool {
		return unicode.IsControl(r) && r != '\n' && r != '\t'
	})
}

// refusal maps a provider error to a final result, or to unknown when GitHub may have applied the change.
func refusal(err error) outcome {
	switch {
	case errors.Is(err, apperr.ProviderBlocked):
		return outcome{status: "failed", code: "merge_blocked"}
	case errors.Is(err, apperr.ProviderStale):
		return outcome{status: "failed", code: "head_changed"}
	case apperr.NoAccess(err):
		return outcome{status: "failed", code: "github_denied"}
	case apperr.Refused(err):
		return outcome{status: "failed", code: "github_rejected"}
	}
	return outcome{status: "unknown", code: "github_outcome_unknown"}
}

// Open creates the pull request for a branch, or adopts one that is already open on GitHub.
// The bool reports whether this request made the attempt.
func (s *MergeService) Open(ctx context.Context, actor, id, key uuid.UUID, title, body string) (ActionResult, bool, error) {
	title = strings.TrimSpace(title)
	body = normalizeBody(body)
	if key == uuid.Nil || !validTitle(title) || !validBody(body) {
		return ActionResult{}, false, apperr.ErrInvalid
	}
	ctx = repository.WithLookupMemo(ctx)
	b, err := s.loadWritable(ctx, actor, id)
	if err != nil {
		return ActionResult{}, false, err
	}
	hash := fingerprintAction(actor, id, "open_pr", title, body)
	if result, found, err := s.replay(ctx, actor, b, key, hash); found || err != nil {
		return result, false, err
	}
	if err := b.ready(); err != nil {
		return ActionResult{}, false, err
	}
	if err := s.reconcile(ctx, b); err != nil {
		return ActionResult{}, false, err
	}
	open, _, err := s.refresh(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	if open != nil && b.state(*open) == "open" {
		return ActionResult{}, false, errPullExists
	}
	head, err := s.provider.BranchRef(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName)
	if errors.Is(err, apperr.ProviderNotFound) {
		return ActionResult{}, false, errNotReady
	}
	if err != nil {
		return ActionResult{}, false, err
	}
	existing, err := s.find(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	if existing == nil {
		changes, err := s.provider.Compare(ctx, b.target.Token, b.owner(), b.repo(), b.row.BaseBranch, head)
		if errors.Is(err, apperr.ProviderNotFound) {
			return ActionResult{}, false, errBase
		}
		if err != nil {
			return ActionResult{}, false, err
		}
		if changes.TotalCommits == 0 {
			return ActionResult{}, false, errNothingToMerge
		}
	}
	if err := s.recheck(ctx, actor, b); err != nil {
		return ActionResult{}, false, err
	}
	action, fresh, err := s.reserve(ctx, actor, b, attempt{kind: "open_pr", sha: head, key: key, hash: hash})
	if err != nil {
		return ActionResult{}, false, err
	}
	if !fresh {
		result, _, err := s.replay(ctx, actor, b, key, hash)
		return result, false, err
	}
	o := outcome{status: "succeeded", pull: existing}
	if existing == nil {
		created, err := s.provider.CreatePullRequest(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName, b.row.BaseBranch, title, body)
		switch {
		case err == nil && b.matches(created):
			o.pull = &created
		case err == nil:
			o = refusal(apperr.ProviderUnavailable)
		default:
			o = refusal(err)
			// GitHub also rejects the request when someone opened the same pull request in the meantime.
			if errors.Is(err, apperr.ProviderRejected) {
				if found, findErr := s.find(ctx, b); findErr == nil && found != nil {
					o = outcome{status: "succeeded", pull: found}
				}
			}
		}
	}
	return s.conclude(ctx, actor, b, action, o)
}

// find returns the open pull request for this branch and base, or nil.
func (s *MergeService) find(ctx context.Context, b *subject) (*repository.PullRequest, error) {
	pull, err := s.provider.FindOpenPullRequest(ctx, b.target.Token, b.owner(), b.repo(), b.row.BranchName, b.row.BaseBranch)
	if errors.Is(err, apperr.ProviderNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, denied(err)
	}
	if !b.matches(pull) {
		return nil, nil
	}
	return &pull, nil
}

// conclude records the outcome even when the client has gone away.
func (s *MergeService) conclude(ctx context.Context, actor uuid.UUID, b *subject, action sqlc.BranchAction, o outcome) (ActionResult, bool, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	finished, _, err := s.record(ctx, b, &action, o)
	if err != nil {
		return ActionResult{}, true, err
	}
	result, err := s.result(ctx, actor, b, *finished)
	return result, true, err
}

// Merge merges the reviewed head into the base branch. GitHub refuses the request if the head has moved.
func (s *MergeService) Merge(ctx context.Context, actor, id, key uuid.UUID, method, head, commitTitle, commitMessage string) (ActionResult, bool, error) {
	commitTitle = strings.TrimSpace(commitTitle)
	commitMessage = normalizeBody(commitMessage)
	if key == uuid.Nil || !validSHA(head) || !slices.Contains([]string{"merge", "squash", "rebase"}, method) {
		return ActionResult{}, false, apperr.ErrInvalid
	}
	if method == "rebase" {
		if commitTitle != "" || commitMessage != "" {
			return ActionResult{}, false, apperr.ErrInvalid
		}
	} else if !validTitle(commitTitle) || !validBody(commitMessage) {
		return ActionResult{}, false, apperr.ErrInvalid
	}
	ctx = repository.WithLookupMemo(ctx)
	b, err := s.loadWritable(ctx, actor, id)
	if err != nil {
		return ActionResult{}, false, err
	}
	hash := fingerprintAction(actor, id, "merge", method, head, commitTitle, commitMessage)
	if result, found, err := s.replay(ctx, actor, b, key, hash); found || err != nil {
		return result, false, err
	}
	if err := b.permitted(ctx, s.q, actor, "merge"); err != nil {
		return ActionResult{}, false, err
	}
	if err := b.ready(); err != nil {
		return ActionResult{}, false, err
	}
	if err := s.reconcile(ctx, b); err != nil {
		return ActionResult{}, false, err
	}
	pull, _, err := s.refresh(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	if err := b.mergeable(pull, head); err != nil {
		return ActionResult{}, false, err
	}
	methods, err := s.provider.MergeMethods(ctx, b.target.Token, b.owner(), b.repo())
	if err != nil {
		return ActionResult{}, false, err
	}
	if !slices.Contains(methods, method) {
		return ActionResult{}, false, errMethod
	}
	if err := s.recheck(ctx, actor, b); err != nil {
		return ActionResult{}, false, err
	}
	// GitHub checks the head when it merges, but not the base, so read the base again as late as possible.
	pull, stored, err := s.refresh(ctx, b)
	if err != nil {
		return ActionResult{}, false, err
	}
	if err := b.mergeable(pull, head); err != nil {
		return ActionResult{}, false, err
	}
	action, fresh, err := s.reserve(ctx, actor, b, attempt{kind: "merge", method: method, sha: head, pull: stored, key: key, hash: hash})
	if err != nil {
		return ActionResult{}, false, err
	}
	if !fresh {
		result, _, err := s.replay(ctx, actor, b, key, hash)
		return result, false, err
	}
	sha, err := s.provider.MergePullRequest(ctx, b.target.Token, b.owner(), b.repo(), pull.Number, method, head, commitTitle, commitMessage)
	if err != nil {
		return s.conclude(ctx, actor, b, action, refusal(err))
	}
	merged := *pull
	merged.Open, merged.Merged, merged.MergeSHA, merged.MergedAt = false, true, sha, time.Now().UTC()
	return s.conclude(ctx, actor, b, action, outcome{status: "succeeded", pull: &merged, mergedBy: actor})
}
