package member

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

// Provider calls must end before the proxy gives up at 12 seconds.
const requestTimeout = 11 * time.Second

func violates(err error, constraint string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == constraint
}

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	r.Group(func(protected chi.Router) {
		protected.Use(middleware.Timeout(requestTimeout), authenticate)
		protected.Get("/api/v1/workspaces/{workspace_id}/members", s.handle(s.listHTTP))
		protected.Patch("/api/v1/workspaces/{workspace_id}/members/{user_id}", s.handle(s.updateRoleHTTP))
		protected.Delete("/api/v1/workspaces/{workspace_id}/members/{user_id}", s.handle(s.removeHTTP))
		protected.Get("/api/v1/workspaces/{workspace_id}/invitations", s.handle(s.invitationsHTTP))
		protected.Post("/api/v1/workspaces/{workspace_id}/invitations", s.handle(s.createHTTP))
		protected.Delete("/api/v1/workspaces/{workspace_id}/invitations/{invitation_id}", s.handle(s.revokeHTTP))
		protected.Get("/api/v1/invitations", s.handle(s.mineHTTP))
		protected.Post("/api/v1/invitations/{invitation_id}/accept", s.handle(s.acceptHTTP))
	})
}

var errRateLimited = errors.New("rate limited")

type endpoint func(w http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error)

func (s *Service) handle(next endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := auth.ProfileFromContext(r.Context()).User
		if !s.requests.Allow(actor.ID) {
			middleware.Error(w, 429, "rate_limited", "Try again later")
			return
		}
		status, result, err := next(w, r, actor)
		switch {
		case errors.Is(err, errRateLimited):
			middleware.Error(w, 429, "rate_limited", "Try again later")
		case err != nil:
			apperr.Write(s.logger, w, "member", err)
		case status == http.StatusNoContent:
			w.WriteHeader(status)
		default:
			middleware.JSON(w, status, result)
		}
	}
}

// ids parses path parameters in order.
func ids(r *http.Request, names ...string) ([]uuid.UUID, error) {
	result := make([]uuid.UUID, len(names))
	for i, name := range names {
		id, err := middleware.ParseID(chi.URLParam(r, name))
		if err != nil {
			return nil, apperr.ErrInvalid
		}
		result[i] = id
	}
	return result, nil
}

func (s *Service) listHTTP(_ http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "workspace_id")
	if err != nil {
		return 0, nil, err
	}
	limit, after, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.List(r.Context(), actor.ID, path[0], limit, after)
	return 200, page, err
}

func (s *Service) updateRoleHTTP(w http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "workspace_id", "user_id")
	if err != nil {
		return 0, nil, err
	}
	var input struct {
		Role string `json:"role"`
	}
	if middleware.DecodeJSON(w, r, &input) != nil {
		return 0, nil, apperr.ErrInvalid
	}
	result, err := s.UpdateRole(r.Context(), actor.ID, path[0], path[1], input.Role)
	return 200, result, err
}

func (s *Service) removeHTTP(_ http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "workspace_id", "user_id")
	if err != nil {
		return 0, nil, err
	}
	return http.StatusNoContent, nil, s.Remove(r.Context(), actor.ID, path[0], path[1])
}

func (s *Service) invitationsHTTP(_ http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "workspace_id")
	if err != nil {
		return 0, nil, err
	}
	limit, before, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.Invitations(r.Context(), actor.ID, path[0], limit, before)
	return 200, page, err
}

func (s *Service) createHTTP(w http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "workspace_id")
	if err != nil {
		return 0, nil, err
	}
	header := r.Header.Get("Idempotency-Key")
	key, err := uuid.Parse(header)
	if err != nil || key == uuid.Nil || key.String() != header {
		return 0, nil, apperr.ErrInvalid
	}
	var input CreateInput
	if middleware.DecodeJSON(w, r, &input) != nil {
		return 0, nil, apperr.ErrInvalid
	}
	if !s.invites.Allow(actor.ID) {
		return 0, nil, errRateLimited
	}
	if err := s.sharedLimit.Check(r.Context(), "invitation_create", actor.ID, 10); err != nil {
		if errors.Is(err, middleware.ErrRateLimited) {
			return 0, nil, errRateLimited
		}
		return 0, nil, err
	}
	result, err := s.Create(r.Context(), actor.ID, path[0], key, input)
	return 201, result, err
}

func (s *Service) revokeHTTP(_ http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "workspace_id", "invitation_id")
	if err != nil {
		return 0, nil, err
	}
	result, err := s.Revoke(r.Context(), actor.ID, path[0], path[1])
	return 200, result, err
}

func (s *Service) mineHTTP(_ http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	limit, before, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	githubID, err := strconv.ParseInt(actor.GitHubID, 10, 64)
	if err != nil {
		return 0, nil, err
	}
	page, err := s.Mine(r.Context(), githubID, limit, before)
	return 200, page, err
}

func (s *Service) acceptHTTP(_ http.ResponseWriter, r *http.Request, actor auth.User) (int, any, error) {
	path, err := ids(r, "invitation_id")
	if err != nil {
		return 0, nil, err
	}
	githubID, err := strconv.ParseInt(actor.GitHubID, 10, 64)
	if err != nil {
		return 0, nil, err
	}
	result, err := s.Accept(r.Context(), actor.ID, githubID, path[0])
	return 200, result, err
}
