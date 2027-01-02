package branchrule

import (
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	reads, writes := &middleware.UserLimit{Max: 120}, &middleware.UserLimit{Max: 30}
	handle := func(fn func(http.ResponseWriter, *http.Request, uuid.UUID, uuid.UUID) (Rules, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			repo, err := middleware.ParseID(chi.URLParam(r, "repository_id"))
			if err != nil {
				apperr.Write(s.logger, w, "branch rules", apperr.ErrInvalid)
				return
			}
			rules, err := fn(w, r, auth.ProfileFromContext(r.Context()).User.ID, repo)
			if err != nil {
				apperr.Write(s.logger, w, "branch rules", err)
				return
			}
			middleware.JSON(w, 200, rules)
		}
	}
	r.Group(func(p chi.Router) {
		p.Use(middleware.Timeout(11*time.Second), middleware.CountUser(reads, writes), authenticate)
		p.Get("/api/v1/repositories/{repository_id}/branch-rules", handle(s.getHTTP))
		p.Put("/api/v1/repositories/{repository_id}/branch-rules", handle(s.saveHTTP))
	})
}

func (s *Service) getHTTP(_ http.ResponseWriter, r *http.Request, actor, repo uuid.UUID) (Rules, error) {
	query := r.URL.Query()
	if query.Has("github") && query.Get("github") != "true" {
		return Rules{}, apperr.ErrInvalid
	}
	return s.Get(r.Context(), actor, repo, query.Has("github"))
}

func (s *Service) saveHTTP(w http.ResponseWriter, r *http.Request, actor, repo uuid.UUID) (Rules, error) {
	var input Update
	if middleware.DecodeJSON(w, r, &input) != nil {
		return Rules{}, apperr.ErrInvalid
	}
	return s.Save(r.Context(), actor, repo, input)
}
