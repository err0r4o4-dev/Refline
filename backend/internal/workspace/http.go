package workspace

import (
	"errors"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

const (
	requestTimeout    = 11 * time.Second
	createsPerMinute  = 10
	requestsPerMinute = 120
)

// createLimit is process-local and keyed by the authenticated user.
type createLimit struct {
	mutex  sync.Mutex
	window time.Time
	counts map[uuid.UUID]int
}

func (l *createLimit) allow(user uuid.UUID) bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	if now := time.Now(); l.counts == nil || now.Sub(l.window) >= time.Minute {
		l.window = now
		l.counts = make(map[uuid.UUID]int)
	}
	if l.counts[user] >= createsPerMinute {
		return false
	}
	l.counts[user]++
	return true
}

type wrapper = func(http.Handler) http.Handler

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	s.register(r, s.limited(authenticate), true)
}

// RegisterReadAndUpdate takes the check that follows the sign-in separately, because the request limit runs between them.
// The check can call GitHub and fail, and such requests must count too.
func (s *Service) RegisterReadAndUpdate(r chi.Router, authenticate wrapper, confirm func(wrapper) wrapper) {
	s.register(r, confirm(s.limited(authenticate)), false)
}

func (s *Service) limited(authenticate wrapper) wrapper {
	return func(next http.Handler) http.Handler { return authenticate(s.limitRequests(next)) }
}

func (s *Service) register(r chi.Router, authenticate func(http.Handler) http.Handler, legacyCreate bool) {
	r.Group(func(protected chi.Router) {
		protected.Use(middleware.Timeout(requestTimeout), authenticate)
		protected.Get("/api/v1/workspaces", s.listHTTP)
		if legacyCreate {
			protected.Post("/api/v1/workspaces", s.createHTTP)
		}
		protected.Get("/api/v1/workspaces/{workspace_id}", s.getHTTP)
		protected.Patch("/api/v1/workspaces/{workspace_id}", s.updateHTTP)
		protected.Delete("/api/v1/workspaces/{workspace_id}", s.archiveHTTP)
	})
}

func (s *Service) limitRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.requests.Allow(auth.ProfileFromContext(r.Context()).User.ID) {
			middleware.Error(w, 429, "rate_limited", "Try again later")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func workspaceID(r *http.Request) (uuid.UUID, error) {
	value := chi.URLParam(r, "workspace_id")
	id, err := uuid.Parse(value)
	if err != nil || id.Version() != 7 || id.String() != value {
		return uuid.Nil, ErrInvalid
	}
	return id, nil
}

func (s *Service) listHTTP(w http.ResponseWriter, r *http.Request) {
	limit := 30
	query := r.URL.Query()
	if query.Has("limit") {
		value, err := strconv.Atoi(query.Get("limit"))
		if err != nil {
			s.workspaceError(w, ErrInvalid)
			return
		}
		limit = value
	}
	page, err := s.List(r.Context(), auth.ProfileFromContext(r.Context()).User.ID, limit, query.Get("cursor"))
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	middleware.JSON(w, 200, page)
}

func (s *Service) createHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.creates.allow(auth.ProfileFromContext(r.Context()).User.ID) {
		middleware.Error(w, 429, "rate_limited", "Try again later")
		return
	}
	var input CreateInput
	if middleware.DecodeJSON(w, r, &input) != nil {
		s.workspaceError(w, ErrInvalid)
		return
	}
	result, err := s.Create(r.Context(), auth.ProfileFromContext(r.Context()).User.ID, input)
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	middleware.JSON(w, 201, result)
}

func (s *Service) getHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := workspaceID(r)
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	result, err := s.Get(r.Context(), auth.ProfileFromContext(r.Context()).User.ID, id)
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	middleware.JSON(w, 200, result)
}

func (s *Service) updateHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := workspaceID(r)
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	var input UpdateInput
	if middleware.DecodeJSON(w, r, &input) != nil {
		s.workspaceError(w, ErrInvalid)
		return
	}
	result, err := s.Update(r.Context(), auth.ProfileFromContext(r.Context()).User.ID, id, input)
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	middleware.JSON(w, 200, result)
}

func (s *Service) archiveHTTP(w http.ResponseWriter, r *http.Request) {
	id, err := workspaceID(r)
	if err == nil {
		err = s.Archive(r.Context(), auth.ProfileFromContext(r.Context()).User.ID, id)
	}
	if err != nil {
		s.workspaceError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) workspaceError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalid):
		middleware.Error(w, 400, "invalid_input", "Invalid workspace request")
	case errors.Is(err, ErrNotFound):
		middleware.Error(w, 404, "not_found", "Workspace not found")
	case errors.Is(err, ErrForbidden):
		middleware.Error(w, 403, "forbidden", "Workspace permission denied")
	case errors.Is(err, ErrConflict):
		middleware.Error(w, 409, "conflict", "Workspace slug already exists")
	default:
		middleware.LogFailure(s.logger, w, "workspace", err)
		middleware.Error(w, 503, "service_unavailable", "Workspace service unavailable")
	}
}
