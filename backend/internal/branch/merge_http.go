package branch

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

// Register adds the pull request routes. Opening, merging, deleting and restoring share one limit across API instances.
func (s *MergeService) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	reads, writes := &middleware.UserLimit{Max: 120}, &middleware.UserLimit{Max: 30}
	handle := func(fn func(http.ResponseWriter, *http.Request, uuid.UUID, uuid.UUID) (int, any, error)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			actor := auth.ProfileFromContext(r.Context()).User.ID
			err := error(nil)
			if r.Method == http.MethodPost {
				err = s.sharedLimit.Check(r.Context(), "branch_merge", actor, 30)
			}
			if errors.Is(err, middleware.ErrRateLimited) {
				middleware.Error(w, 429, "rate_limited", "Try again later")
				return
			}
			if err != nil {
				apperr.Write(s.logger, w, "branch_merge_limit", err)
				return
			}
			id, err := middleware.ParseID(chi.URLParam(r, "branch_id"))
			if err != nil {
				apperr.Write(s.logger, w, "branch_merge", apperr.ErrInvalid)
				return
			}
			status, result, err := fn(w, r, actor, id)
			if err != nil {
				apperr.Write(s.logger, w, "branch_merge", err)
				return
			}
			// The merge is stored, so a failed move is repeated later and does not change the answer.
			if s.settler != nil {
				if err := s.settler.Moves(r.Context()); err != nil {
					s.logger.Warn("merged tasks not moved", "error_class", middleware.ErrorClass(err))
				}
			}
			s.notifier.Flush(r.Context())
			middleware.JSON(w, status, result)
		}
	}
	r.Group(func(p chi.Router) {
		p.Use(middleware.Timeout(11*time.Second), middleware.CountUser(reads, writes), authenticate)
		p.Get("/api/v1/branches/{branch_id}/merge", handle(s.viewHTTP))
		p.Post("/api/v1/branches/{branch_id}/pull-request", handle(s.openHTTP))
		p.Post("/api/v1/branches/{branch_id}/merge", handle(s.mergeHTTP))
		p.Post("/api/v1/branches/{branch_id}/delete", handle(s.deleteHTTP))
		p.Post("/api/v1/branches/{branch_id}/restore", handle(s.restoreHTTP))
	})
}

func idempotencyKey(r *http.Request) (uuid.UUID, error) {
	header := r.Header.Get("Idempotency-Key")
	key, err := uuid.Parse(header)
	if err != nil || key == uuid.Nil || key.String() != header {
		return uuid.Nil, apperr.ErrInvalid
	}
	return key, nil
}

// decodeText reads an object that has exactly the given text fields. Only the optional ones may be absent.
func decodeText(w http.ResponseWriter, r *http.Request, fields map[string]*string, optional ...string) (map[string]bool, error) {
	var body map[string]json.RawMessage
	if middleware.DecodeJSON(w, r, &body) != nil {
		return nil, apperr.ErrInvalid
	}
	seen := make(map[string]bool, len(body))
	for name := range body {
		if fields[name] == nil {
			return nil, apperr.ErrInvalid
		}
		seen[name] = true
	}
	for name, target := range fields {
		if !seen[name] && slices.Contains(optional, name) {
			continue
		}
		var text *string
		if json.Unmarshal(body[name], &text) != nil || text == nil {
			return nil, apperr.ErrInvalid
		}
		*target = *text
	}
	return seen, nil
}

func (s *MergeService) viewHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	changes, query := true, r.URL.Query()
	if query.Has("changes") {
		switch query.Get("changes") {
		case "true":
		case "false":
			changes = false
		default:
			return 0, nil, apperr.ErrInvalid
		}
	}
	view, err := s.View(r.Context(), actor, id, changes)
	return 200, view, err
}

// actionStatus is 202 while the outcome at GitHub is not confirmed.
func actionStatus(result ActionResult, confirmed int) int {
	switch result.Action.Status {
	case "pending", "unknown":
		return 202
	case "succeeded":
		return confirmed
	}
	return 200
}

func (s *MergeService) openHTTP(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	key, err := idempotencyKey(r)
	if err != nil {
		return 0, nil, err
	}
	var title, body string
	if _, err := decodeText(w, r, map[string]*string{"title": &title, "body": &body}); err != nil {
		return 0, nil, err
	}
	result, fresh, err := s.Open(r.Context(), actor, id, key, title, body)
	confirmed := 200
	if fresh {
		confirmed = 201
	}
	return actionStatus(result, confirmed), result, err
}

func (s *MergeService) mergeHTTP(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	key, err := idempotencyKey(r)
	if err != nil {
		return 0, nil, err
	}
	var method, head, commitTitle, commitMessage string
	seen, err := decodeText(w, r, map[string]*string{"method": &method, "head_sha": &head, "commit_title": &commitTitle, "commit_message": &commitMessage}, "commit_title", "commit_message")
	if err != nil {
		return 0, nil, err
	}
	if method == "rebase" && (seen["commit_title"] || seen["commit_message"]) {
		return 0, nil, apperr.ErrInvalid
	}
	result, _, err := s.Merge(r.Context(), actor, id, key, method, head, commitTitle, commitMessage)
	return actionStatus(result, 200), result, err
}

func (s *MergeService) restoreHTTP(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	key, err := idempotencyKey(r)
	if err != nil {
		return 0, nil, err
	}
	var head string
	if _, err := decodeText(w, r, map[string]*string{"head_sha": &head}); err != nil {
		return 0, nil, err
	}
	result, _, err := s.Restore(r.Context(), actor, id, key, head)
	return actionStatus(result, 200), result, err
}

func (s *MergeService) deleteHTTP(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	key, err := idempotencyKey(r)
	if err != nil {
		return 0, nil, err
	}
	var head, confirmName string
	if _, err := decodeText(w, r, map[string]*string{"head_sha": &head, "confirm_name": &confirmName}, "confirm_name"); err != nil {
		return 0, nil, err
	}
	result, _, err := s.Delete(r.Context(), actor, id, key, head, confirmName)
	return actionStatus(result, 200), result, err
}
