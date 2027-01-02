package branch

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/ai"
	"refline/backend/internal/apperr"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

var (
	ErrQuota    = errors.New("AI usage limit reached")
	ErrDisabled = errors.New("AI naming unavailable")
	errChanged  = &apperr.Conflict{Code: "branch_context_changed", Message: "Task or naming settings changed. Refresh and try again"}
)

type Provider interface {
	Suggest(context.Context, ai.Input) (string, error)
}
type RepositoryAccess interface {
	UsableInstallation(context.Context, uuid.UUID, uuid.UUID, uuid.UUID) (repository.Proof, error)
}

type Service struct {
	pool             *pgxpool.Pool
	q                *sqlc.Queries
	access           RepositoryAccess
	provider         Provider
	model            string
	dailyLimit       int32
	globalDailyLimit int32
	logger           *slog.Logger
}

func NewService(pool *pgxpool.Pool, access RepositoryAccess, provider Provider, model string, dailyLimit int32, logger *slog.Logger) *Service {
	return &Service{pool: pool, q: sqlc.New(pool), access: access, provider: provider, model: model, dailyLimit: dailyLimit, logger: logger}
}

// WithGlobalLimit configures shared quotas before registering the service.
func (s *Service) WithGlobalLimit(limit int32) *Service {
	s.globalDailyLimit = limit
	return s
}

const (
	maxExcludeNames = 20
	maxAvoidNames   = 25
)

type Input struct {
	RepositoryID uuid.UUID `json:"repository_id"`
	BaseBranch   string    `json:"base_branch"`
	Type         string    `json:"type,omitempty"`
	ExcludeNames []string  `json:"exclude_names,omitempty"`
}

func validExcludeNames(names []string) bool {
	if len(names) > maxExcludeNames {
		return false
	}
	seen := make(map[string]struct{}, len(names))
	for _, name := range names {
		if workspace.ValidateManualBranchName(name) != nil {
			return false
		}
		if _, duplicate := seen[name]; duplicate {
			return false
		}
		seen[name] = struct{}{}
	}
	return true
}

func buildAvoidNames(excluded, used []string) ([]string, map[string]struct{}) {
	avoidSet := make(map[string]struct{}, len(excluded)+len(used))
	avoidNames := make([]string, 0, min(len(excluded)+len(used), maxAvoidNames))
	add := func(raw string) {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" {
			return
		}
		if _, exists := avoidSet[name]; exists {
			return
		}
		avoidSet[name] = struct{}{}
		if len(avoidNames) < maxAvoidNames {
			avoidNames = append(avoidNames, name)
		}
	}
	for _, name := range excluded {
		add(name)
	}
	for _, name := range used {
		add(name)
	}
	if len(avoidNames) == 0 {
		return nil, avoidSet
	}
	return avoidNames, avoidSet
}

func isAvoidedName(name string, avoidSet map[string]struct{}) bool {
	_, exists := avoidSet[strings.ToLower(strings.TrimSpace(name))]
	return exists
}

func prependUnique(first string, names []string, limit int) []string {
	first = strings.ToLower(strings.TrimSpace(first))
	if first == "" {
		return names
	}
	result := make([]string, 0, min(len(names)+1, limit))
	result = append(result, first)
	for _, name := range names {
		if name == first {
			continue
		}
		if len(result) >= limit {
			break
		}
		result = append(result, name)
	}
	return result
}

type Suggestion struct {
	ID           uuid.UUID `json:"id"`
	TaskID       uuid.UUID `json:"task_id"`
	RepositoryID uuid.UUID `json:"repository_id"`
	BaseBranch   string    `json:"base_branch"`
	BranchName   string    `json:"branch_name"`
	Model        string    `json:"model"`
	CreatedAt    time.Time `json:"created_at"`
}

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	return err
}

func writeRole(role string) bool { return role == "owner" || role == "admin" || role == "member" }

// lockContext rechecks the task and repository proofs under the same lock order as task writes.
func lockContext(ctx context.Context, q *sqlc.Queries, actor uuid.UUID, original sqlc.Task, proofs map[uuid.UUID]repository.Proof) (sqlc.LockAccessibleWorkspaceRow, error) {
	space, err := q.LockAccessibleWorkspace(ctx, sqlc.LockAccessibleWorkspaceParams{WorkspaceID: original.WorkspaceID, ActorID: actor})
	if err != nil {
		return space, notFound(err)
	}
	if !writeRole(space.Role) {
		return space, apperr.ErrForbidden
	}
	ids := make([]uuid.UUID, 0, len(proofs))
	for id := range proofs {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return slices.Compare(a[:], b[:]) })
	for _, id := range ids {
		current, err := q.LockTaskRepository(ctx, sqlc.LockTaskRepositoryParams{WorkspaceID: original.WorkspaceID, ID: id})
		if err != nil {
			return space, notFound(err)
		}
		if current.GithubInstallationID != proofs[id].Installation {
			return space, apperr.ErrNotFound
		}
		if current.State != "active" || current.State != proofs[id].State {
			return space, repository.ErrStateChanged
		}
	}
	current, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: original.WorkspaceID, ID: original.ID})
	if err != nil {
		return space, notFound(err)
	}
	if current.Version != original.Version || current.RepositoryID != original.RepositoryID || current.ArchivedAt.Valid {
		return space, errChanged
	}
	return space, nil
}

func (s *Service) Suggest(ctx context.Context, actor, taskID uuid.UUID, input Input) (Suggestion, error) {
	if input.RepositoryID.Version() != 7 || !branchrule.ValidBranchName(input.BaseBranch) || (input.Type != "" && !workspace.ValidBranchType(input.Type)) || !validExcludeNames(input.ExcludeNames) {
		return Suggestion{}, apperr.ErrInvalid
	}
	row, err := s.q.FindMemberTask(ctx, sqlc.FindMemberTaskParams{ActorID: actor, TaskID: taskID})
	if err != nil {
		return Suggestion{}, notFound(err)
	}
	proofs := map[uuid.UUID]repository.Proof{}
	for _, id := range []uuid.UUID{row.RepositoryID, input.RepositoryID} {
		if _, exists := proofs[id]; exists {
			continue
		}
		proof, err := s.access.UsableInstallation(ctx, actor, row.WorkspaceID, id)
		if err != nil {
			return Suggestion{}, err
		}
		proofs[id] = proof
	}
	role, err := s.q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: row.WorkspaceID, UserID: actor})
	if err != nil {
		return Suggestion{}, notFound(err)
	}
	if !writeRole(role) {
		return Suggestion{}, apperr.ErrForbidden
	}
	if row.ArchivedAt.Valid {
		return Suggestion{}, errChanged
	}
	if s.provider == nil || s.dailyLimit <= 0 {
		return Suggestion{}, ErrDisabled
	}
	requestID, err := uuid.NewV7()
	if err != nil {
		return Suggestion{}, err
	}
	naming, usedNames, err := s.reserve(ctx, actor, row, proofs, requestID)
	if err != nil {
		return Suggestion{}, err
	}
	avoidNames, avoidSet := buildAvoidNames(input.ExcludeNames, usedNames)
	aiInput := ai.Input{
		Title:       row.Title,
		Description: row.Description,
		TaskNumber:  row.TaskNumber,
		Type:        input.Type,
		Priority:    row.Priority,
		Template:    workspace.ProposalTemplate,
		AvoidNames:  avoidNames,
	}
	for _, used := range slices.Concat(input.ExcludeNames, usedNames) {
		avoidSet[strings.ToLower(naming.Strip(used))] = struct{}{}
	}
	// The model proposes a type and slug. It may repeat the task number, so remove that before the template adds it.
	propose := func(request ai.Input) (proposal, name string, err error) {
		reply, err := s.provider.Suggest(ctx, request)
		if err != nil {
			return "", "", err
		}
		proposal = naming.Strip(reply)
		if workspace.ValidateBranchName(workspace.ProposalTemplate, input.Type, row.TaskNumber, proposal) != nil {
			return "", "", ai.ErrInvalidResponse
		}
		kind, slug, _ := strings.Cut(proposal, "/")
		name = naming.Render(kind, slug)
		if workspace.ValidateTaskBranchName(naming.DisplayID(), name) != nil {
			return "", "", ai.ErrInvalidResponse
		}
		return proposal, name, nil
	}
	avoided := func(proposal, name string) bool {
		return isAvoidedName(proposal, avoidSet) || isAvoidedName(name, avoidSet)
	}
	proposal, name, providerErr := propose(aiInput)
	if providerErr == nil {
		if avoided(proposal, name) {
			if ctx.Err() != nil {
				providerErr = ai.ErrInvalidResponse
			} else {
				retryInput := aiInput
				retryInput.AvoidNames = prependUnique(proposal, avoidNames, maxAvoidNames)
				retryInput.Retry = true
				proposal, name, providerErr = propose(retryInput)
				if providerErr == nil && avoided(proposal, name) {
					providerErr = ai.ErrInvalidResponse
				}
			}
		}
	}
	// Preserve the accounted request even if the browser disconnected during the call.
	finishCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer cancel()
	if providerErr != nil {
		var rateLimit *ai.RateLimitError
		if errors.As(providerErr, &rateLimit) {
			if _, err := s.q.FinishRateLimitedAIRequest(finishCtx, sqlc.FinishRateLimitedAIRequestParams{
				ID: requestID, WorkspaceID: row.WorkspaceID,
				RetryAfter: pgtype.Timestamptz{Time: rateLimit.RetryAt, Valid: true},
			}); err != nil {
				return Suggestion{}, err
			}
			return Suggestion{}, providerErr
		}
		status := "failed"
		if errors.Is(providerErr, ai.ErrUnknown) {
			status = "unknown"
		}
		if _, err := s.q.FinishAIRequest(finishCtx, sqlc.FinishAIRequestParams{ID: requestID, WorkspaceID: row.WorkspaceID, Status: status}); err != nil {
			return Suggestion{}, err
		}
		return Suggestion{}, providerErr
	}
	result, err := s.save(finishCtx, actor, row, proofs, requestID, naming.Template, input, name)
	if err != nil {
		// If the save transaction did not commit, retain a failed reservation; a committed success is unaffected.
		_, finishErr := s.q.FinishAIRequest(finishCtx, sqlc.FinishAIRequestParams{ID: requestID, WorkspaceID: row.WorkspaceID, Status: "failed"})
		if finishErr != nil {
			return Suggestion{}, finishErr
		}
	}
	return result, err
}

func (s *Service) reserve(ctx context.Context, actor uuid.UUID, row sqlc.Task, proofs map[uuid.UUID]repository.Proof, requestID uuid.UUID) (workspace.TaskNaming, []string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return workspace.TaskNaming{}, nil, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	space, err := lockContext(ctx, q, actor, row, proofs)
	if err != nil {
		return workspace.TaskNaming{}, nil, err
	}
	if workspace.ValidateNamingTemplate(space.BranchTemplate) != nil {
		return workspace.TaskNaming{}, nil, &apperr.Conflict{Code: "invalid_naming_template", Message: "Update the workspace branch naming template before generating a name"}
	}
	if s.globalDailyLimit > 0 {
		// Separate statements acquire the lock before reading the current committed count.
		if err := q.LockGlobalAIQuota(ctx); err != nil {
			return workspace.TaskNaming{}, nil, err
		}
		if err := q.ExpireAIReservations(ctx); err != nil {
			return workspace.TaskNaming{}, nil, err
		}
		allowed, err := q.CheckGlobalAIQuota(ctx, sqlc.CheckGlobalAIQuotaParams{GlobalLimit: s.globalDailyLimit, ActorID: actor, TaskID: row.ID})
		if err != nil {
			return workspace.TaskNaming{}, nil, err
		}
		if !allowed.Valid || !allowed.Bool {
			return workspace.TaskNaming{}, nil, ErrQuota
		}
	}
	count, err := q.ReserveAIRequest(ctx, sqlc.ReserveAIRequestParams{ID: requestID, WorkspaceID: row.WorkspaceID, TaskID: row.ID, ActorID: actor, Model: s.model, DailyLimit: s.dailyLimit})
	if err != nil {
		return workspace.TaskNaming{}, nil, err
	}
	if count == 0 {
		return workspace.TaskNaming{}, nil, ErrQuota
	}
	usedNames, err := q.ListTaskUsedBranchNames(ctx, sqlc.ListTaskUsedBranchNamesParams{WorkspaceID: row.WorkspaceID, TaskID: row.ID})
	if err != nil {
		return workspace.TaskNaming{}, nil, err
	}
	naming, err := taskNaming(ctx, q, row, space.TaskPrefix, space.BranchTemplate)
	if err != nil {
		return workspace.TaskNaming{}, nil, err
	}
	return naming, usedNames, tx.Commit(ctx)
}

func (s *Service) save(ctx context.Context, actor uuid.UUID, row sqlc.Task, proofs map[uuid.UUID]repository.Proof, requestID uuid.UUID, template string, input Input, name string) (Suggestion, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Suggestion{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	space, err := lockContext(ctx, q, actor, row, proofs)
	if err != nil {
		return Suggestion{}, err
	}
	if space.BranchTemplate != template {
		return Suggestion{}, errChanged
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Suggestion{}, err
	}
	result, err := q.InsertBranchSuggestion(ctx, sqlc.InsertBranchSuggestionParams{ID: id, WorkspaceID: row.WorkspaceID, TaskID: row.ID, RepositoryID: input.RepositoryID, BaseBranch: input.BaseBranch, BranchName: name, Model: s.model, CreatedBy: actor})
	if err != nil {
		return Suggestion{}, err
	}
	count, err := q.FinishAIRequest(ctx, sqlc.FinishAIRequestParams{ID: requestID, WorkspaceID: row.WorkspaceID, Status: "success"})
	if err != nil {
		return Suggestion{}, err
	}
	if count != 1 {
		return Suggestion{}, errors.New("AI reservation unavailable")
	}
	if err := tx.Commit(ctx); err != nil {
		return Suggestion{}, err
	}
	return Suggestion{ID: result.ID, TaskID: result.TaskID, RepositoryID: result.RepositoryID, BaseBranch: result.BaseBranch, BranchName: result.BranchName, Model: result.Model, CreatedAt: result.CreatedAt.UTC()}, nil
}
