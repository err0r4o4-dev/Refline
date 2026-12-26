package branch

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
)

func (s *CreationService) snapshot(ctx context.Context, actor, workspace uuid.UUID) (pgx.Tx, *sqlc.Queries, error) {
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, nil, err
	}
	q := s.q.WithTx(tx)
	if _, err = q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: actor}); err != nil {
		tx.Rollback(context.WithoutCancel(ctx))
		return nil, nil, notFound(err)
	}
	return tx, q, nil
}

func currentProofs(ctx context.Context, q *sqlc.Queries, workspace uuid.UUID, proofs map[uuid.UUID]repository.Proof) (map[uuid.UUID]sqlc.ListRepositoriesByIDRow, error) {
	ids := make([]uuid.UUID, 0, len(proofs))
	for id := range proofs {
		ids = append(ids, id)
	}
	rows, err := q.ListRepositoriesByID(ctx, sqlc.ListRepositoriesByIDParams{WorkspaceID: workspace, RepositoryIds: ids})
	if err != nil {
		return nil, err
	}
	valid := map[uuid.UUID]sqlc.ListRepositoriesByIDRow{}
	for _, row := range rows {
		proof := proofs[row.ID]
		if proof.Installation == row.GithubInstallationID && proof.State == row.State {
			valid[row.ID] = row
		}
	}
	return valid, nil
}

func (s *CreationService) checkReadContext(ctx context.Context, actor uuid.UUID, task sqlc.Task, proofs map[uuid.UUID]repository.Proof) error {
	tx, q, err := s.snapshot(ctx, actor, task.WorkspaceID)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	current, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: task.WorkspaceID, ID: task.ID})
	if err != nil {
		return notFound(err)
	}
	valid, err := currentProofs(ctx, q, task.WorkspaceID, proofs)
	if err != nil {
		return err
	}
	if current.RepositoryID != task.RepositoryID || len(valid) != len(proofs) {
		return apperr.ErrNotFound
	}
	return tx.Commit(ctx)
}

func (s *CreationService) Get(ctx context.Context, actor, id uuid.UUID) (Operation, error) {
	row, err := s.q.FindMemberBranch(ctx, sqlc.FindMemberBranchParams{ActorID: actor, BranchID: id})
	if err != nil {
		return Operation{}, notFound(err)
	}
	task, err := s.q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: row.WorkspaceID, ID: row.TaskID})
	if err != nil {
		return Operation{}, notFound(err)
	}
	target, err := s.access.BranchTarget(ctx, actor, row.WorkspaceID, row.RepositoryID, false)
	if err != nil {
		return Operation{}, err
	}
	proofs := map[uuid.UUID]repository.Proof{row.RepositoryID: target.Proof}
	if task.RepositoryID != row.RepositoryID {
		proof, err := s.access.ReadableInstallation(ctx, actor, row.WorkspaceID, task.RepositoryID)
		if err != nil {
			return Operation{}, err
		}
		proofs[task.RepositoryID] = proof
	}
	if row.Status == "unknown" || (row.Status == "pending" && time.Since(row.AttemptedAt) > 30*time.Second) {
		_, lookupErr := s.provider.BranchRef(ctx, target.Token, target.Remote.Owner, target.Remote.Name, row.BranchName)
		code := "github_outcome_unknown"
		if lookupErr == nil {
			code = "ref_present_unconfirmed"
		} else if errors.Is(lookupErr, apperr.ProviderNotFound) {
			code = "ref_absent_unconfirmed"
		}
		if err = s.checkReadContext(ctx, actor, task, proofs); err != nil {
			return Operation{}, err
		}
		row, err = s.observe(ctx, row, code)
		if err != nil {
			return Operation{}, err
		}
	}
	if err = s.checkReadContext(ctx, actor, task, proofs); err != nil {
		return Operation{}, err
	}
	pulls, err := pullRequests(ctx, s.q, row.WorkspaceID, row.ID)
	if err != nil {
		return Operation{}, err
	}
	return branchView(row, task.ArchivedAt.Valid, target.Remote.Owner, target.Remote.Name, pulls), nil
}

func (s *CreationService) observe(ctx context.Context, row sqlc.Branch, code string) (sqlc.Branch, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return sqlc.Branch{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	current, err := q.LockBranch(ctx, sqlc.LockBranchParams{ID: row.ID, WorkspaceID: row.WorkspaceID})
	if err != nil {
		return sqlc.Branch{}, err
	}
	observed, err := q.ObserveBranch(ctx, sqlc.ObserveBranchParams{ID: row.ID, WorkspaceID: row.WorkspaceID, ErrorCode: nullableText(code)})
	if errors.Is(err, pgx.ErrNoRows) {
		observed, err = current, nil
	} else if err == nil && current.Status == "pending" {
		err = recordBranch(ctx, q, observed, "pending")
	}
	if err != nil {
		return sqlc.Branch{}, err
	}
	return observed, tx.Commit(ctx)
}

func (s *CreationService) List(ctx context.Context, actor uuid.UUID, filter sqlc.ListBranchOperationsParams) (repository.Page[Operation], error) {
	page := repository.Page[Operation]{Items: []Operation{}}
	if _, err := s.q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: filter.WorkspaceID, UserID: actor}); err != nil {
		return page, notFound(err)
	}
	ids, err := s.q.ListWorkspaceRepositoryIDs(ctx, sqlc.ListWorkspaceRepositoryIDsParams{WorkspaceID: filter.WorkspaceID})
	if err != nil {
		return page, err
	}
	proofs, failed, err := s.access.Proofs(ctx, actor, filter.WorkspaceID, ids, true)
	if err != nil {
		return page, err
	}
	if failed != nil {
		return page, failed
	}
	tx, q, err := s.snapshot(ctx, actor, filter.WorkspaceID)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	valid, err := currentProofs(ctx, q, filter.WorkspaceID, proofs)
	if err != nil {
		return page, err
	}
	if filter.TaskID.Valid {
		task, err := q.GetWorkspaceTask(ctx, sqlc.GetWorkspaceTaskParams{WorkspaceID: filter.WorkspaceID, ID: uuid.UUID(filter.TaskID.Bytes)})
		if err != nil {
			return page, notFound(err)
		}
		if _, ok := valid[task.RepositoryID]; !ok {
			return page, apperr.ErrNotFound
		}
	}
	filter.ReadableIds = make([]uuid.UUID, 0, len(valid))
	for id := range valid {
		filter.ReadableIds = append(filter.ReadableIds, id)
	}
	limit := filter.PageLimit
	filter.PageLimit++
	rows, err := q.ListBranchOperations(ctx, filter)
	if err != nil {
		return page, err
	}
	if len(rows) > int(limit) {
		rows = rows[:limit]
		cursor := rows[len(rows)-1].Branch.ID.String()
		page.NextCursor = &cursor
	}
	branchIDs := make([]uuid.UUID, 0, len(rows))
	for _, row := range rows {
		branchIDs = append(branchIDs, row.Branch.ID)
	}
	pulls, err := pullRequests(ctx, q, filter.WorkspaceID, branchIDs...)
	if err != nil {
		return page, err
	}
	for _, row := range rows {
		repo := valid[row.Branch.RepositoryID]
		page.Items = append(page.Items, branchView(row.Branch, row.TaskArchived, repo.OwnerName, repo.RepoName, pulls))
	}
	return page, tx.Commit(ctx)
}

func (s *CreationService) ListTask(ctx context.Context, actor, taskID uuid.UUID, limit int, after pgtype.UUID) (repository.Page[Operation], error) {
	task, err := s.q.FindMemberTask(ctx, sqlc.FindMemberTaskParams{ActorID: actor, TaskID: taskID})
	if err != nil {
		return repository.Page[Operation]{}, notFound(err)
	}
	return s.List(ctx, actor, sqlc.ListBranchOperationsParams{WorkspaceID: task.WorkspaceID, TaskID: pgtype.UUID{Bytes: taskID, Valid: true}, PageLimit: int32(limit), AfterID: after})
}
