package task

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
)

type Label struct {
	ID          uuid.UUID `json:"id"`
	WorkspaceID uuid.UUID `json:"workspace_id"`
	Name        string    `json:"name"`
	Color       string    `json:"color"`
}

type LabelInput struct {
	Name  *string `json:"name"`
	Color *string `json:"color"`
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func (input LabelInput) validate(create bool) error {
	if (create && (input.Name == nil || input.Color == nil)) || (input.Name == nil && input.Color == nil) {
		return apperr.ErrInvalid
	}
	if input.Name != nil && (strings.TrimSpace(*input.Name) == "" || !validText(*input.Name, 60)) {
		return apperr.ErrInvalid
	}
	if input.Color != nil && !colorPattern.MatchString(*input.Color) {
		return apperr.ErrInvalid
	}
	return nil
}

func labelView(row sqlc.Label) Label {
	return Label{ID: row.ID, WorkspaceID: row.WorkspaceID, Name: row.Name, Color: row.Color}
}

func labelError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "labels_normalized_name_idx" {
		return &apperr.Conflict{Code: "label_exists", Message: "A label with this name already exists"}
	}
	return notFound(err)
}

func (s *Service) ListLabels(ctx context.Context, actor, workspace uuid.UUID, limit int, after pgtype.UUID) (repository.Page[Label], error) {
	page := repository.Page[Label]{Items: []Label{}}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return page, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	if _, err := lockWorkspace(ctx, q, actor, workspace, false); err != nil {
		return page, err
	}
	rows, err := q.ListLabels(ctx, sqlc.ListLabelsParams{WorkspaceID: workspace, AfterID: after, PageLimit: int32(limit + 1)})
	if err != nil {
		return page, err
	}
	if len(rows) > limit {
		rows = rows[:limit]
		cursor := rows[len(rows)-1].ID.String()
		page.NextCursor = &cursor
	}
	for _, row := range rows {
		page.Items = append(page.Items, labelView(row))
	}
	return page, tx.Commit(ctx)
}

func (s *Service) SaveLabel(ctx context.Context, actor, workspace, id uuid.UUID, input LabelInput) (Label, error) {
	create := id == uuid.Nil
	if err := input.validate(create); err != nil {
		return Label{}, err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return Label{}, err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	if _, err := lockWorkspace(ctx, q, actor, workspace, true); err != nil {
		return Label{}, err
	}
	var row sqlc.Label
	action := "label.updated"
	if create {
		id, err = uuid.NewV7()
		if err != nil {
			return Label{}, err
		}
		row, err = q.InsertLabel(ctx, sqlc.InsertLabelParams{ID: id, WorkspaceID: workspace, Name: strings.TrimSpace(*input.Name), Color: *input.Color})
		action = "label.created"
	} else {
		var name, color pgtype.Text
		if input.Name != nil {
			name = pgtype.Text{String: strings.TrimSpace(*input.Name), Valid: true}
		}
		if input.Color != nil {
			color = pgtype.Text{String: *input.Color, Valid: true}
		}
		row, err = q.UpdateLabel(ctx, sqlc.UpdateLabelParams{ID: id, WorkspaceID: workspace, Name: name, Color: color})
	}
	if err != nil {
		return Label{}, labelError(err)
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: workspace, Actor: actor, Action: action, ResourceType: "label", Resource: id, Outcome: "success"}); err != nil {
		return Label{}, err
	}
	return labelView(row), tx.Commit(ctx)
}

// DeleteLabel needs the actor's GitHub access to every active repository whose
// tasks use the label. Inactive repositories may no longer exist on GitHub, so
// for those the Owner or Admin role is required instead.
func (s *Service) DeleteLabel(ctx context.Context, actor, workspace, id uuid.UUID) error {
	if err := s.checkWorkspace(ctx, actor, workspace, true); err != nil {
		return err
	}
	params := sqlc.ListLabelTaskRepositoriesParams{WorkspaceID: workspace, LabelID: id}
	repos, err := s.q.ListLabelTaskRepositories(ctx, params)
	if err != nil {
		return err
	}
	proofs, err := s.repositoryProofs(ctx, actor, workspace, repos, s.access.UsableInstallation)
	if err != nil {
		return err
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.q.WithTx(tx)
	locked, err := lockWorkspace(ctx, q, actor, workspace, true)
	if err != nil {
		return err
	}
	// Recheck all affected repositories while task and label mutations are
	// serialized. A task added or moved during GitHub checks needs a new proof.
	currentRepos, err := q.ListLabelTaskRepositories(ctx, params)
	if err != nil {
		return err
	}
	for _, repo := range currentRepos {
		current, err := q.LockTaskRepository(ctx, sqlc.LockTaskRepositoryParams{WorkspaceID: workspace, ID: repo})
		if err != nil {
			return err
		}
		proof, ok := proofs[repo]
		allowed := ok && current.State == proof.State && current.GithubInstallationID == proof.Installation
		if current.State != "active" {
			allowed = locked.Role == "owner" || locked.Role == "admin"
		}
		if !allowed {
			return apperr.ErrForbidden
		}
	}
	if err := q.BumpTasksForDeletedLabel(ctx, sqlc.BumpTasksForDeletedLabelParams{WorkspaceID: workspace, LabelID: id}); err != nil {
		return err
	}
	count, err := q.DeleteLabel(ctx, sqlc.DeleteLabelParams{WorkspaceID: workspace, ID: id})
	if err != nil {
		return err
	}
	if count != 1 {
		return apperr.ErrNotFound
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: workspace, Actor: actor, Action: "label.deleted", ResourceType: "label", Resource: id, Outcome: "success"}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
