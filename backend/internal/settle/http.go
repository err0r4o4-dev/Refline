package settle

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/repository"
)

const (
	requestTimeout = 11 * time.Second
	// boardReadTimeout leaves time to store the results before the request ends.
	boardReadTimeout = 6 * time.Second
	maxCommits       = 5
)

type refreshResult struct {
	Changed bool `json:"changed"`
}

// Register adds the check that an open board requests. It covers lost webhooks and servers without an App key.
func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	limit := &middleware.UserLimit{Max: 30}
	r.With(middleware.Timeout(requestTimeout), middleware.CountUser(limit, limit), authenticate).Post("/api/v1/workspaces/{workspace_id}/merge-checks", func(w http.ResponseWriter, r *http.Request) {
		actor := auth.ProfileFromContext(r.Context()).User.ID
		workspace, err := middleware.ParseID(chi.URLParam(r, "workspace_id"))
		if err != nil {
			apperr.Write(s.logger, w, "merge_checks", apperr.ErrInvalid)
			return
		}
		changed, err := s.Refresh(repository.WithLookupMemo(r.Context()), actor, workspace)
		if err != nil {
			apperr.Write(s.logger, w, "merge_checks", err)
			return
		}
		middleware.JSON(w, 200, refreshResult{Changed: changed})
	})
}

// skipped reports whether the actor cannot use the repository, while others may.
func skipped(err error) bool {
	return errors.Is(err, apperr.ErrNotFound) || errors.Is(err, apperr.ErrForbidden) || errors.Is(err, repository.ErrStateChanged) || apperr.NoAccess(err)
}

// Refresh applies stored merges of the workspace, then reads the CI results and the first commits of branches that are
// due with the actor's own token.
func (s *Service) Refresh(ctx context.Context, actor, workspace uuid.UUID) (bool, error) {
	role, err := s.q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: workspace, UserID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, apperr.ErrNotFound
	}
	if err != nil {
		return false, err
	}
	if role == "viewer" {
		return false, apperr.ErrForbidden
	}
	changed, failed := s.moves(ctx, pgtype.UUID{Bytes: workspace, Valid: true})
	repositories, err := s.q.DueMergeRepositories(ctx, workspace)
	if err != nil {
		return changed, err
	}
	left := maxCommits
	for _, id := range repositories {
		if left == 0 {
			break
		}
		// Access comes first, so that a member without it does not delay the check for others.
		target, err := s.access.BranchTarget(ctx, actor, workspace, id, true)
		if skipped(err) {
			continue
		}
		if err != nil {
			return changed, err
		}
		claimed, err := s.q.ClaimDueMerges(ctx, sqlc.ClaimDueMergesParams{WorkspaceID: workspace, RepositoryID: id, ClaimLimit: int32(left)})
		if err != nil {
			return changed, err
		}
		left -= len(claimed)
		states := s.read(ctx, target, claimed)
		for _, row := range claimed {
			item := merge{id: row.ID, workspace: workspace, task: row.TaskID, mergedAt: row.MergedAt.Time, readAt: row.ReadAt}
			state, ok := states[row.MergeSha]
			if !ok {
				continue
			}
			stored, err := s.store(ctx, item, state)
			changed, failed = changed || stored, cmp.Or(failed, err)
		}
	}
	started, err := s.firstCommits(ctx, actor, workspace)
	return changed || started, cmp.Or(failed, err)
}

// read returns the CI state of the claimed commits. It omits a commit that a rate limit of the actor hides, because that
// limit must not replace a result that everyone sees.
func (s *Service) read(ctx context.Context, target repository.BranchTarget, claimed []sqlc.ClaimDueMergesRow) map[string]string {
	ctx, cancel := context.WithTimeout(ctx, boardReadTimeout)
	defer cancel()
	states := map[string]string{}
	for _, row := range claimed {
		states[row.MergeSha] = "unavailable"
	}
	var lock sync.Mutex
	var group sync.WaitGroup
	for _, sha := range slices.Collect(maps.Keys(states)) {
		group.Go(func() {
			result := s.checks.Checks(ctx, target.Token, target.Remote.Owner, target.Remote.Name, sha)
			lock.Lock()
			defer lock.Unlock()
			states[sha] = result.State
			if result.Limited && result.State == "unavailable" {
				delete(states, sha)
			}
		})
	}
	group.Wait()
	return states
}
