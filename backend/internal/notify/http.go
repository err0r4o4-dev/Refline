package notify

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	limit := &middleware.UserLimit{Max: 120}
	handle := func(fn func(http.ResponseWriter, *http.Request, uuid.UUID, uuid.UUID, string) (int, any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			actor, provider := auth.ProfileFromContext(r.Context()).User.ID, chi.URLParam(r, "provider")
			space, err := middleware.ParseID(chi.URLParam(r, "workspace_id"))
			var status int
			var result any
			switch {
			case !limit.Allow(actor):
				err = middleware.ErrRateLimited
			case err != nil:
				err = apperr.ErrInvalid
			case r.Method != http.MethodGet && provider != "discord" && provider != "slack":
				err = apperr.ErrNotFound
			case r.Method == http.MethodPut || r.Method == http.MethodDelete:
				err = s.sharedLimit.Check(r.Context(), "notification_change", actor, 30)
			}
			if err == nil {
				status, result, err = fn(w, r, actor, space, provider)
			}
			switch {
			case errors.Is(err, middleware.ErrRateLimited):
				middleware.Error(w, 429, "rate_limited", "Try again later")
			case err != nil:
				apperr.Write(s.logger, w, "notification", err)
			case result == nil:
				w.WriteHeader(status)
			default:
				middleware.JSON(w, status, result)
			}
		}
	}
	r.Group(func(p chi.Router) {
		p.Use(middleware.Timeout(11*time.Second), authenticate)
		p.Get("/api/v1/workspaces/{workspace_id}/notifications", handle(s.listHTTP))
		p.Put("/api/v1/workspaces/{workspace_id}/notifications/{provider}", handle(s.saveHTTP))
		p.Delete("/api/v1/workspaces/{workspace_id}/notifications/{provider}", handle(s.removeHTTP))
		p.Post("/api/v1/workspaces/{workspace_id}/notifications/{provider}/test", handle(s.testHTTP))
	})
}

func (s *Service) listHTTP(_ http.ResponseWriter, r *http.Request, actor, space uuid.UUID, _ string) (int, any, error) {
	items, err := s.List(r.Context(), actor, space)
	return 200, map[string]any{"items": items}, err
}

// decodeSave requires events and enabled, and rejects a null or repeated event.
func decodeSave(w http.ResponseWriter, r *http.Request) (SaveInput, error) {
	var fields map[string]json.RawMessage
	if middleware.DecodeJSON(w, r, &fields) != nil {
		return SaveInput{}, apperr.ErrInvalid
	}
	var input SaveInput
	var enabled *bool
	for name, value := range fields {
		var err error
		switch name {
		case "url":
			if err = json.Unmarshal(value, &input.URL); input.URL == nil {
				err = apperr.ErrInvalid
			}
		case "events":
			err = json.Unmarshal(value, &input.Events)
		case "enabled":
			err = json.Unmarshal(value, &enabled)
		default:
			err = apperr.ErrInvalid
		}
		if err != nil {
			return SaveInput{}, apperr.ErrInvalid
		}
	}
	if enabled == nil || input.Events == nil {
		return SaveInput{}, apperr.ErrInvalid
	}
	input.Enabled = *enabled
	return input, nil
}

func (s *Service) saveHTTP(w http.ResponseWriter, r *http.Request, actor, space uuid.UUID, provider string) (int, any, error) {
	input, err := decodeSave(w, r)
	if err != nil {
		return 0, nil, err
	}
	channel, err := s.Save(r.Context(), actor, space, provider, input)
	return 200, channel, err
}

func (s *Service) removeHTTP(_ http.ResponseWriter, r *http.Request, actor, space uuid.UUID, provider string) (int, any, error) {
	return 204, nil, s.Remove(r.Context(), actor, space, provider)
}

func (s *Service) testHTTP(_ http.ResponseWriter, r *http.Request, actor, space uuid.UUID, provider string) (int, any, error) {
	result, err := s.Test(r.Context(), actor, space, provider)
	return 200, result, err
}
