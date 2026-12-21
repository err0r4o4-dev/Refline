package branch

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
)

func (s *CreationService) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	reads, writes := &middleware.UserLimit{Max: 120}, &middleware.UserLimit{Max: 30}
	handle := func(parameter string, limit *middleware.UserLimit, fn func(http.ResponseWriter, *http.Request, uuid.UUID, uuid.UUID) (int, any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			actor := auth.ProfileFromContext(r.Context()).User.ID
			if !limit.Allow(actor) {
				middleware.Error(w, 429, "rate_limited", "Try again later")
				return
			}
			if r.Method == http.MethodPost {
				if err := s.sharedLimit.Check(r.Context(), "branch_create", actor, 30); err != nil {
					if errors.Is(err, middleware.ErrRateLimited) {
						middleware.Error(w, 429, "rate_limited", "Try again later")
					} else {
						apperr.Write(s.logger, w, "branch_limit", err)
					}
					return
				}
			}
			id, err := middleware.ParseID(chi.URLParam(r, parameter))
			if err != nil {
				apperr.Write(s.logger, w, "branch", apperr.ErrInvalid)
				return
			}
			status, result, err := fn(w, r, actor, id)
			if err != nil {
				apperr.Write(s.logger, w, "branch", err)
				return
			}
			middleware.JSON(w, status, result)
		}
	}
	r.Group(func(p chi.Router) {
		p.Use(middleware.Timeout(11*time.Second), authenticate)
		p.Post("/api/v1/tasks/{task_id}/branches", handle("task_id", writes, s.createHTTP))
		p.Get("/api/v1/tasks/{task_id}/branches", handle("task_id", reads, s.taskHTTP))
		p.Get("/api/v1/branches/{branch_id}", handle("branch_id", reads, s.getHTTP))
		p.Get("/api/v1/workspaces/{workspace_id}/branches", handle("workspace_id", reads, s.listHTTP))
	})
}

func decodeCreate(w http.ResponseWriter, r *http.Request) (CreateInput, error) {
	var input CreateInput
	var fields map[string]json.RawMessage
	if middleware.DecodeJSON(w, r, &fields) != nil || fields == nil {
		return input, apperr.ErrInvalid
	}
	for name, value := range fields {
		var text *string
		if json.Unmarshal(value, &text) != nil || (text == nil && name != "suggestion_id") {
			return input, apperr.ErrInvalid
		}
		if text == nil {
			continue
		}
		switch name {
		case "repository_id":
			id, err := middleware.ParseID(*text)
			if err != nil {
				return input, apperr.ErrInvalid
			}
			input.RepositoryID = id
		case "base_branch":
			input.BaseBranch = *text
		case "branch_name":
			input.BranchName = *text
		case "suggestion_id":
			id, err := middleware.ParseID(*text)
			if err != nil {
				return input, apperr.ErrInvalid
			}
			input.SuggestionID = &id
		default:
			return input, apperr.ErrInvalid
		}
	}
	return input, nil
}

func (s *CreationService) createHTTP(w http.ResponseWriter, r *http.Request, actor, task uuid.UUID) (int, any, error) {
	header := r.Header.Get("Idempotency-Key")
	key, err := uuid.Parse(header)
	if err != nil || key == uuid.Nil || key.String() != header {
		return 0, nil, apperr.ErrInvalid
	}
	input, err := decodeCreate(w, r)
	if err != nil {
		return 0, nil, err
	}
	item, fresh, err := s.Create(r.Context(), actor, task, key, input)
	status := 200
	if item.Status == "pending" || item.Status == "unknown" {
		status = 202
	} else if item.Status == "created" && fresh {
		status = 201
	}
	return status, item, err
}

func (s *CreationService) getHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	item, err := s.Get(r.Context(), actor, id)
	return 200, item, err
}

func (s *CreationService) taskHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	limit, after, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.ListTask(r.Context(), actor, id, limit, after)
	return 200, page, err
}

func (s *CreationService) listHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	limit, after, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	filter := sqlc.ListBranchOperationsParams{WorkspaceID: id, PageLimit: int32(limit), AfterID: after}
	query := r.URL.Query()
	if query.Has("repository_id") {
		repo, err := middleware.ParseID(query.Get("repository_id"))
		if err != nil {
			return 0, nil, apperr.ErrInvalid
		}
		filter.RepositoryID = pgtype.UUID{Bytes: repo, Valid: true}
	}
	if query.Has("status") {
		status := query.Get("status")
		switch status {
		case "pending", "created", "failed", "conflict", "unknown":
			filter.Status = nullableText(status)
		default:
			return 0, nil, apperr.ErrInvalid
		}
	}
	page, err := s.List(r.Context(), actor, filter)
	return 200, page, err
}
