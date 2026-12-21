package branch

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"refline/backend/internal/ai"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

func (s *Service) Register(router chi.Router, authenticate func(http.Handler) http.Handler) {
	limit := &middleware.UserLimit{Max: 30}
	router.With(middleware.Timeout(11*time.Second), authenticate).Post("/api/v1/tasks/{task_id}/branch-suggestions", func(w http.ResponseWriter, r *http.Request) {
		actor := auth.ProfileFromContext(r.Context()).User.ID
		if !limit.Allow(actor) {
			middleware.Error(w, 429, "rate_limited", "Try again later")
			return
		}
		taskID, err := middleware.ParseID(chi.URLParam(r, "task_id"))
		if err != nil {
			apperr.Write(s.logger, w, "branch_suggestion", apperr.ErrInvalid)
			return
		}
		var fields map[string]json.RawMessage
		if middleware.DecodeJSON(w, r, &fields) != nil || fields == nil {
			apperr.Write(s.logger, w, "branch_suggestion", apperr.ErrInvalid)
			return
		}
		var input Input
		for key, value := range fields {
			var text *string
			if json.Unmarshal(value, &text) != nil || text == nil {
				apperr.Write(s.logger, w, "branch_suggestion", apperr.ErrInvalid)
				return
			}
			switch key {
			case "repository_id":
				input.RepositoryID, err = middleware.ParseID(*text)
			case "base_branch":
				input.BaseBranch = *text
			case "type":
				input.Type = *text
				if input.Type == "" {
					err = apperr.ErrInvalid
				}
			default:
				err = apperr.ErrInvalid
			}
			if err != nil {
				apperr.Write(s.logger, w, "branch_suggestion", apperr.ErrInvalid)
				return
			}
		}
		result, err := s.Suggest(r.Context(), actor, taskID, input)
		switch {
		case err == nil:
			middleware.JSON(w, 201, result)
		case errors.Is(err, ErrQuota), errors.Is(err, ai.ErrRateLimited):
			middleware.Error(w, 429, "rate_limited", "AI usage limit reached. Try again later or enter a branch name manually.")
		case errors.Is(err, ErrDisabled):
			middleware.Error(w, 503, "service_unavailable", "AI naming is unavailable. Enter a branch name manually.")
		case errors.Is(err, ai.ErrUnknown), errors.Is(err, ai.ErrInvalidResponse), errors.Is(err, ai.ErrProvider):
			middleware.LogFailure(s.logger, w, "branch_suggestion", err)
			middleware.Error(w, 502, "provider_failure", "AI could not provide a valid branch name. Enter one manually or try again.")
		default:
			apperr.Write(s.logger, w, "branch_suggestion", err)
		}
	})
}
