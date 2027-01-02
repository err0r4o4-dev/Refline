package branch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
)

var (
	errKey  = &apperr.Conflict{Code: "idempotency_mismatch", Message: "The idempotency key belongs to another request"}
	errName = &apperr.Conflict{Code: "branch_reserved", Message: "This branch name already has a recorded operation"}
	errBase = &apperr.Conflict{Code: "base_branch_unavailable", Message: "Choose an existing base branch"}
)

type RefProvider interface {
	BranchRef(context.Context, string, string, string, string) (string, error)
	CreateBranchRef(context.Context, string, string, string, string, string) (string, error)
	// Limited reports whether requests with this token are paused after a rate limit.
	Limited(token string) bool
}

type CreationAccess interface {
	UsableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
	ReadableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
	BranchTarget(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, bool) (repository.BranchTarget, error)
	Proofs(context.Context, uuid.UUID, uuid.UUID, []uuid.UUID, bool) (map[uuid.UUID]repository.Proof, error, error)
}

type CreationService struct {
	pool        *pgxpool.Pool
	q           *sqlc.Queries
	access      CreationAccess
	provider    RefProvider
	logger      *slog.Logger
	sharedLimit *middleware.SharedLimit
}

func NewCreationService(pool *pgxpool.Pool, access CreationAccess, provider RefProvider, logger *slog.Logger) *CreationService {
	return &CreationService{pool: pool, q: sqlc.New(pool), access: access, provider: provider, logger: logger}
}

func (s *CreationService) WithSharedLimit(limit *middleware.SharedLimit) *CreationService {
	s.sharedLimit = limit
	return s
}

type CreateInput struct {
	RepositoryID uuid.UUID  `json:"repository_id"`
	BaseBranch   string     `json:"base_branch"`
	BranchName   string     `json:"branch_name"`
	SuggestionID *uuid.UUID `json:"suggestion_id,omitempty"`
}

type Operation struct {
	ID           uuid.UUID `json:"id"`
	WorkspaceID  uuid.UUID `json:"workspace_id"`
	TaskID       uuid.UUID `json:"task_id"`
	RepositoryID uuid.UUID `json:"repository_id"`
	BaseBranch   string    `json:"base_branch"`
	BaseSHA      *string   `json:"base_sha"`
	BranchName   string    `json:"branch_name"`
	Status       string    `json:"status"`
	RemoteSHA    *string   `json:"remote_sha"`
	HasCommits   bool      `json:"has_commits"`
	// HasNewCommits means that commits were pushed after the merge of PullRequest.
	HasNewCommits bool `json:"has_new_commits"`
	// MergedAt is the time at which Refline found a merge without a pull request.
	MergedAt  *time.Time `json:"merged_at"`
	HTMLURL   *string    `json:"html_url"`
	ErrorCode *string    `json:"error_code"`
	CreatedBy uuid.UUID  `json:"created_by"`
	CreatedAt time.Time  `json:"created_at"`
	UpdatedAt time.Time  `json:"updated_at"`
	// PullRequest is the open pull request of the branch, or else a merged one, or else the newest.
	PullRequest *PullRequestView `json:"pull_request"`
	DeletedAt   *time.Time       `json:"deleted_at"`
	// RestorableSHA is the commit at which a deleted branch can be restored, if it is certain.
	RestorableSHA *string `json:"restorable_sha"`
	// TaskArchived means that the branch cannot be changed here until its task is restored.
	TaskArchived bool `json:"task_archived"`
}

func nullableText(value string) pgtype.Text { return pgtype.Text{String: value, Valid: value != ""} }
func textPointer(value pgtype.Text) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
func branchView(row sqlc.Branch, archived bool, owner, repo string, pulls map[uuid.UUID]sqlc.PullRequest) Operation {
	item := Operation{ID: row.ID, WorkspaceID: row.WorkspaceID, TaskID: row.TaskID, RepositoryID: row.RepositoryID, BaseBranch: row.BaseBranch, BaseSHA: &row.BaseSha, BranchName: row.BranchName, Status: row.Status, RemoteSHA: textPointer(row.RemoteSha), HasCommits: row.HasCommits, ErrorCode: textPointer(row.ErrorCode), CreatedBy: row.CreatedBy, CreatedAt: row.CreatedAt.UTC(), UpdatedAt: row.UpdatedAt.UTC(), TaskArchived: archived}
	if row.Status == "created" && !row.DeletedAt.Valid {
		parts := strings.Split(row.BranchName, "/")
		for i := range parts {
			parts[i] = url.PathEscape(parts[i])
		}
		link := "https://github.com/" + url.PathEscape(owner) + "/" + url.PathEscape(repo) + "/tree/" + strings.Join(parts, "/")
		item.HTMLURL = &link
	}
	if pull, ok := pulls[row.ID]; ok {
		item.PullRequest = pullRequestView(pull, owner, repo)
		item.HasNewCommits = pull.NewWorkAt.Valid && !row.DeletedAt.Valid
	}
	if row.MergedAt.Valid {
		at := row.MergedAt.Time.UTC()
		item.MergedAt = &at
	}
	if row.DeletedAt.Valid {
		at := row.DeletedAt.Time.UTC()
		item.DeletedAt, item.RestorableSHA = &at, textPointer(row.DeletedSha)
	}
	return item
}

func fingerprint(actor, task uuid.UUID, input CreateInput) []byte {
	body, _ := json.Marshal(struct {
		Actor, Task uuid.UUID
		Input       CreateInput
	}{actor, task, input})
	sum := sha256.Sum256(body)
	return sum[:]
}

func validSHA(sha string) bool {
	_, err := hex.DecodeString(sha)
	return err == nil && len(sha) == 40 && sha == strings.ToLower(sha)
}

func (s *CreationService) existing(ctx context.Context, actor, taskID uuid.UUID, row sqlc.Branch, hash []byte) (Operation, bool, error) {
	if row.CreatedBy != actor {
		return Operation{}, false, apperr.ErrNotFound
	}
	item, err := s.Get(ctx, actor, row.ID)
	if err != nil {
		return Operation{}, false, err
	}
	if row.TaskID != taskID || !bytes.Equal(row.RequestFingerprint, hash) {
		return Operation{}, false, errKey
	}
	return item, false, nil
}

// Create claims a single durable attempt before the create-only provider call.
// The bool reports whether this request reserved the operation.
func (s *CreationService) Create(ctx context.Context, actor, taskID, key uuid.UUID, input CreateInput) (Operation, bool, error) {
	if key == uuid.Nil || input.RepositoryID.Version() != 7 || !branchrule.ValidBranchName(input.BaseBranch) || !branchrule.ValidBranchName(input.BranchName) || len(input.BranchName) > 128 || (input.SuggestionID != nil && input.SuggestionID.Version() != 7) {
		return Operation{}, false, apperr.ErrInvalid
	}
	ctx = repository.WithLookupMemo(ctx)
	row, err := s.q.FindMemberTask(ctx, sqlc.FindMemberTaskParams{TaskID: taskID, ActorID: actor})
	if err != nil {
		return Operation{}, false, notFound(err)
	}
	space, err := s.q.GetAccessibleWorkspace(ctx, sqlc.GetAccessibleWorkspaceParams{WorkspaceID: row.WorkspaceID, ActorID: actor})
	if err != nil {
		return Operation{}, false, notFound(err)
	}
	primaryProof, err := s.access.ReadableInstallation(ctx, actor, row.WorkspaceID, row.RepositoryID)
	if err != nil {
		return Operation{}, false, err
	}
	if !writeRole(space.Role) {
		return Operation{}, false, apperr.ErrForbidden
	}
	hash := fingerprint(actor, taskID, input)
	previous, err := s.q.GetBranchByKey(ctx, sqlc.GetBranchByKeyParams{WorkspaceID: row.WorkspaceID, IdempotencyKey: key})
	if err == nil {
		return s.existing(ctx, actor, taskID, previous, hash)
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Operation{}, false, err
	}
	if row.ArchivedAt.Valid {
		return Operation{}, false, errChanged
	}
	if !primaryProof.Active() {
		return Operation{}, false, repository.ErrStateChanged
	}
	if validTaskName(space.TaskPrefix, row, input.BranchName) != nil {
		return Operation{}, false, apperr.ErrInvalid
	}
	target, err := s.access.BranchTarget(ctx, actor, row.WorkspaceID, input.RepositoryID, true)
	if err != nil {
		return Operation{}, false, err
	}
	if err := branchrule.Check(ctx, s.q, row.WorkspaceID, input.RepositoryID, actor, input.BaseBranch, branchrule.Base); err != nil {
		return Operation{}, false, err
	}
	proofs := map[uuid.UUID]repository.Proof{row.RepositoryID: primaryProof, input.RepositoryID: target.Proof}
	remote := target.Remote
	baseSHA, err := s.provider.BranchRef(ctx, target.Token, remote.Owner, remote.Name, input.BaseBranch)
	if errors.Is(err, apperr.ProviderNotFound) {
		return Operation{}, false, errBase
	}
	if err != nil {
		return Operation{}, false, err
	}
	if !validSHA(baseSHA) {
		return Operation{}, false, apperr.ProviderUnavailable
	}
	_, err = s.provider.BranchRef(ctx, target.Token, remote.Owner, remote.Name, input.BranchName)
	preexisting := err == nil
	if err != nil && !errors.Is(err, apperr.ProviderNotFound) {
		return Operation{}, false, err
	}
	// The ref reads may take time. Refresh effective push permission and repository identity immediately before claiming the attempt.
	repository.ForgetLookups(ctx)
	current, err := s.access.BranchTarget(ctx, actor, row.WorkspaceID, input.RepositoryID, true)
	if err != nil {
		return Operation{}, false, err
	}
	if current.Proof != target.Proof || current.Remote.ID != remote.ID || current.Remote.Owner != remote.Owner || current.Remote.Name != remote.Name {
		return Operation{}, false, repository.ErrStateChanged
	}
	target = current
	if row.RepositoryID != input.RepositoryID {
		proof, err := s.access.UsableInstallation(ctx, actor, row.WorkspaceID, row.RepositoryID)
		if err != nil {
			return Operation{}, false, err
		}
		if proof != primaryProof {
			return Operation{}, false, repository.ErrStateChanged
		}
	}
	// An attempt keeps its name for good, so do not start one that would be refused.
	if s.provider.Limited(target.Token) {
		return Operation{}, false, apperr.ProviderRateLimited
	}
	reservation, fresh, err := s.reserve(ctx, actor, row, proofs, key, input, hash, baseSHA)
	if err != nil {
		return Operation{}, false, err
	}
	if !fresh {
		return s.existing(ctx, actor, taskID, reservation, hash)
	}
	status, code, sha := "conflict", "branch_exists", ""
	if !preexisting {
		sha, err = s.provider.CreateBranchRef(ctx, target.Token, remote.Owner, remote.Name, input.BranchName, baseSHA)
		switch {
		case err == nil && sha == baseSHA:
			status, code = "created", ""
		case apperr.Refused(err):
			status, code, sha = "failed", "github_rejected", ""
			if errors.Is(err, apperr.ProviderRejected) {
				if _, lookupErr := s.provider.BranchRef(ctx, target.Token, remote.Owner, remote.Name, input.BranchName); lookupErr == nil {
					status, code = "conflict", "branch_exists"
				}
			}
		default:
			status, code, sha = "unknown", "github_outcome_unknown", ""
		}
	}
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	finished, err := s.finish(finishCtx, reservation, status, code, sha)
	if err != nil {
		return Operation{}, true, err
	}
	// Confirm local authorization again after the provider call before disclosing the outcome.
	if err = s.checkReadContext(finishCtx, actor, row, proofs); err != nil {
		return Operation{}, true, err
	}
	return branchView(finished, row.ArchivedAt.Valid, remote.Owner, remote.Name, nil), true, nil
}

func (s *CreationService) reserve(ctx context.Context, actor uuid.UUID, task sqlc.Task, proofs map[uuid.UUID]repository.Proof, key uuid.UUID, input CreateInput, hash []byte, sha string) (sqlc.Branch, bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.Branch{}, false, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	space, err := lockContext(ctx, q, actor, task, proofs)
	if err != nil {
		return sqlc.Branch{}, false, err
	}
	// The rules can have changed since the first check. The lock keeps them as they are now.
	if err := branchrule.Check(ctx, q, task.WorkspaceID, input.RepositoryID, actor, input.BaseBranch, branchrule.Base); err != nil {
		return sqlc.Branch{}, false, err
	}
	if validTaskName(space.TaskPrefix, task, input.BranchName) != nil {
		return sqlc.Branch{}, false, apperr.ErrInvalid
	}
	if input.SuggestionID != nil {
		matches, err := q.BranchSuggestionMatches(ctx, sqlc.BranchSuggestionMatchesParams{ID: *input.SuggestionID, WorkspaceID: task.WorkspaceID, TaskID: task.ID, RepositoryID: input.RepositoryID, BaseBranch: input.BaseBranch, BranchName: input.BranchName})
		if err != nil {
			return sqlc.Branch{}, false, err
		}
		if !matches {
			return sqlc.Branch{}, false, apperr.ErrInvalid
		}
	}
	id, err := uuid.NewV7()
	if err != nil {
		return sqlc.Branch{}, false, err
	}
	row, err := q.ReserveBranch(ctx, sqlc.ReserveBranchParams{ID: id, WorkspaceID: task.WorkspaceID, TaskID: task.ID, RepositoryID: input.RepositoryID, BaseBranch: input.BaseBranch, BaseSha: sha, BranchName: input.BranchName, IdempotencyKey: key, RequestFingerprint: hash, CreatedBy: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		row, err = q.GetBranchByKey(ctx, sqlc.GetBranchByKeyParams{WorkspaceID: task.WorkspaceID, IdempotencyKey: key})
		if errors.Is(err, pgx.ErrNoRows) {
			return sqlc.Branch{}, false, errName
		}
		if err != nil {
			return sqlc.Branch{}, false, err
		}
		return row, false, tx.Commit(ctx)
	}
	if err != nil {
		return sqlc.Branch{}, false, err
	}
	if err = recordBranch(ctx, q, row, "pending"); err != nil {
		return sqlc.Branch{}, false, err
	}
	return row, true, tx.Commit(ctx)
}

func recordBranch(ctx context.Context, q *sqlc.Queries, row sqlc.Branch, outcome string) error {
	return activity.Record(ctx, q, activity.Entry{Workspace: row.WorkspaceID, Actor: row.CreatedBy, Action: "branch." + row.Status, ResourceType: "branch", Resource: row.ID, Repository: row.RepositoryID, Outcome: outcome, Metadata: map[string]string{"status": row.Status, "branch_name": row.BranchName}})
}

func (s *CreationService) finish(ctx context.Context, row sqlc.Branch, status, code, sha string) (sqlc.Branch, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.Branch{}, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	result, err := q.FinishBranch(ctx, sqlc.FinishBranchParams{WorkspaceID: row.WorkspaceID, ID: row.ID, Status: status, ErrorCode: nullableText(code), RemoteSha: nullableText(sha)})
	if err != nil {
		return sqlc.Branch{}, err
	}
	outcome := "failure"
	if status == "created" {
		outcome = "success"
	}
	if status == "unknown" {
		outcome = "pending"
	}
	if err = recordBranch(ctx, q, result, outcome); err != nil {
		return sqlc.Branch{}, err
	}
	return result, tx.Commit(ctx)
}
