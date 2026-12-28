package branch

import (
	"context"
	"net/http"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

// NameStart is the part of the next branch name that the workspace template sets.
type NameStart struct {
	Prefix string `json:"prefix"`
}

func validTaskName(prefix string, task sqlc.Task, name string) error {
	return workspace.ValidateTaskBranchName(workspace.TaskNaming{Prefix: prefix, Number: task.TaskNumber}.DisplayID(), name)
}

func taskNaming(ctx context.Context, q *sqlc.Queries, task sqlc.Task, prefix, template string) (workspace.TaskNaming, error) {
	sequence, err := q.NextBranchSequence(ctx, sqlc.NextBranchSequenceParams{WorkspaceID: task.WorkspaceID, TaskID: task.ID})
	return workspace.TaskNaming{Template: template, Prefix: prefix, Number: task.TaskNumber, Sequence: sequence}, err
}

// NameStart does not reserve the sequence. Another person can get the same one, but never the same full name.
func (s *CreationService) NameStart(ctx context.Context, actor, taskID uuid.UUID) (NameStart, error) {
	task, err := s.q.FindMemberTask(ctx, sqlc.FindMemberTaskParams{ActorID: actor, TaskID: taskID})
	if err != nil {
		return NameStart{}, notFound(err)
	}
	proof, err := s.access.ReadableInstallation(ctx, actor, task.WorkspaceID, task.RepositoryID)
	if err != nil {
		return NameStart{}, err
	}
	tx, q, err := s.snapshot(ctx, actor, task.WorkspaceID)
	if err != nil {
		return NameStart{}, err
	}
	defer tx.Rollback(ctx)
	valid, err := currentProofs(ctx, q, task.WorkspaceID, map[uuid.UUID]repository.Proof{task.RepositoryID: proof})
	if err != nil {
		return NameStart{}, err
	}
	if len(valid) != 1 {
		return NameStart{}, apperr.ErrNotFound
	}
	space, err := q.GetAccessibleWorkspace(ctx, sqlc.GetAccessibleWorkspaceParams{WorkspaceID: task.WorkspaceID, ActorID: actor})
	if err != nil {
		return NameStart{}, notFound(err)
	}
	naming, err := taskNaming(ctx, q, task, space.TaskPrefix, space.BranchTemplate)
	if err != nil {
		return NameStart{}, err
	}
	return NameStart{Prefix: naming.Start(task.TaskType.String)}, tx.Commit(ctx)
}

func (s *CreationService) nameHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	result, err := s.NameStart(r.Context(), actor, id)
	return 200, result, err
}
