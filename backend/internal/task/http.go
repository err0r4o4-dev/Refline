package task

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
)

type endpoint func(http.ResponseWriter, *http.Request, uuid.UUID, uuid.UUID) (int, any, error)

// Decode an object before the typed input to reject explicit nulls on
// non-nullable fields. Optional nullable fields retain their patch semantics.
// canonicalIDs rejects the UUID forms that uuid.UUID decodes but the contract excludes.
func canonicalIDs(name string, value json.RawMessage) bool {
	var ids []string
	switch name {
	case "repository_id", "before_task_id":
		var id *string
		if json.Unmarshal(value, &id) != nil {
			return false
		}
		if id != nil {
			ids = append(ids, *id)
		}
	case "assignee_ids", "label_ids":
		if json.Unmarshal(value, &ids) != nil {
			return false
		}
	}
	for _, id := range ids {
		if _, err := middleware.ParseID(id); err != nil {
			return false
		}
	}
	return true
}

func decodeMutation(w http.ResponseWriter, r *http.Request, target any, limit int64, nullable ...string) error {
	var fields map[string]json.RawMessage
	if middleware.DecodeJSONLimit(w, r, &fields, limit) != nil || fields == nil {
		return apperr.ErrInvalid
	}
	for name, value := range fields {
		// encoding/json matches names case-insensitively, which would bypass the checks below.
		if name != strings.ToLower(name) || !canonicalIDs(name, value) {
			return apperr.ErrInvalid
		}
		if bytes.Equal(bytes.TrimSpace(value), []byte("null")) && !slices.Contains(nullable, name) {
			return apperr.ErrInvalid
		}
	}
	body, err := json.Marshal(fields)
	if err != nil {
		return apperr.ErrInvalid
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.DisallowUnknownFields()
	if decoder.Decode(target) != nil {
		return apperr.ErrInvalid
	}
	return nil
}

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	r.Group(func(p chi.Router) {
		p.Use(middleware.Timeout(11*time.Second), authenticate)
		p.Get("/api/v1/workspaces/{workspace_id}/tasks", s.handle("workspace_id", s.listHTTP))
		p.Post("/api/v1/workspaces/{workspace_id}/tasks", s.handle("workspace_id", s.createHTTP))
		p.Get("/api/v1/tasks/{task_id}", s.handle("task_id", s.getHTTP))
		p.Patch("/api/v1/tasks/{task_id}", s.handle("task_id", s.updateHTTP))
		p.Delete("/api/v1/tasks/{task_id}", s.handle("task_id", s.archiveHTTP))
		p.Get("/api/v1/workspaces/{workspace_id}/labels", s.handle("workspace_id", s.listLabelsHTTP))
		p.Post("/api/v1/workspaces/{workspace_id}/labels", s.handle("workspace_id", s.createLabelHTTP))
		p.Patch("/api/v1/workspaces/{workspace_id}/labels/{label_id}", s.handle("workspace_id", s.updateLabelHTTP))
		p.Delete("/api/v1/workspaces/{workspace_id}/labels/{label_id}", s.handle("workspace_id", s.deleteLabelHTTP))
	})
}

func (s *Service) handle(parameter string, next endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := auth.ProfileFromContext(r.Context()).User.ID
		if !s.limit.Allow(actor) {
			middleware.Error(w, 429, "rate_limited", "Try again later")
			return
		}
		id, err := middleware.ParseID(chi.URLParam(r, parameter))
		if err != nil {
			apperr.Write(s.logger, w, "task", apperr.ErrInvalid)
			return
		}
		status, result, err := next(w, r, actor, id)
		if err != nil {
			apperr.Write(s.logger, w, "task", err)
			return
		}
		if status == 204 {
			w.Header().Set("Cache-Control", "private, no-store")
			w.WriteHeader(status)
			return
		}
		middleware.JSON(w, status, result)
	}
}

func (s *Service) createHTTP(w http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	input := CreateInput{Status: "todo", Priority: "medium"}
	if decodeMutation(w, r, &input, 96*1024, "due_date") != nil {
		return 0, nil, apperr.ErrInvalid
	}
	item, err := s.Create(r.Context(), actor, workspace, input)
	return 201, item, err
}
func (s *Service) getHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	item, err := s.Get(r.Context(), actor, id)
	return 200, item, err
}
func (s *Service) updateHTTP(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	var input UpdateInput
	if decodeMutation(w, r, &input, 96*1024, "due_date", "before_task_id") != nil {
		return 0, nil, apperr.ErrInvalid
	}
	item, err := s.Update(r.Context(), actor, id, input)
	return 200, item, err
}
func (s *Service) archiveHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	version, err := strconv.ParseInt(r.URL.Query().Get("version"), 10, 64)
	if err != nil || version < 1 {
		return 0, nil, apperr.ErrInvalid
	}
	return 204, nil, s.Archive(r.Context(), actor, id, version)
}

func parseFilter(r *http.Request, actor, workspace uuid.UUID) (sqlc.ListTasksParams, string, error) {
	limit, err := middleware.PageLimit(r)
	if err != nil {
		return sqlc.ListTasksParams{}, "", apperr.ErrInvalid
	}
	filter := sqlc.ListTasksParams{WorkspaceID: workspace, PageLimit: int32(limit)}
	query := r.URL.Query()
	for key, target := range map[string]*pgtype.UUID{"repository_id": &filter.RepositoryID, "assignee_id": &filter.AssigneeID, "label_id": &filter.LabelID} {
		if query.Has(key) {
			id, err := middleware.ParseID(query.Get(key))
			if err != nil {
				return filter, "", apperr.ErrInvalid
			}
			*target = pgtype.UUID{Bytes: id, Valid: true}
		}
	}
	if query.Has("assigned_to_me") {
		switch query.Get("assigned_to_me") {
		case "true":
			if filter.AssigneeID.Valid && filter.AssigneeID.Bytes != actor {
				return filter, "", apperr.ErrInvalid
			}
			filter.AssigneeID = pgtype.UUID{Bytes: actor, Valid: true}
		case "false":
		default:
			return filter, "", apperr.ErrInvalid
		}
	}
	if query.Has("status") {
		value := query.Get("status")
		if !validStatus(value) {
			return filter, "", apperr.ErrInvalid
		}
		filter.Status = pgtype.Text{String: value, Valid: true}
	}
	if query.Has("priority") {
		value := query.Get("priority")
		if !validPriority(value) {
			return filter, "", apperr.ErrInvalid
		}
		filter.Priority = pgtype.Text{String: value, Valid: true}
	}
	if query.Has("q") {
		value := query.Get("q")
		if value == "" || !validText(value, 160) {
			return filter, "", apperr.ErrInvalid
		}
		filter.Search = pgtype.Text{String: value, Valid: true}
	}
	hasCursor, cursor := query.Has("cursor"), query.Get("cursor")
	query.Del("cursor")
	query.Del("limit")
	hash := sha256.Sum256([]byte(actor.String() + workspace.String() + query.Encode()))
	scope := hex.EncodeToString(hash[:])
	if hasCursor {
		prefix, id, ok := strings.Cut(cursor, ".")
		if !ok || prefix != scope {
			return filter, "", apperr.ErrInvalid
		}
		parsed, err := middleware.ParseID(id)
		if err != nil {
			return filter, "", apperr.ErrInvalid
		}
		filter.AfterID = pgtype.UUID{Bytes: parsed, Valid: true}
	}
	return filter, scope, nil
}

func (s *Service) listHTTP(_ http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	filter, scope, err := parseFilter(r, actor, workspace)
	if err != nil {
		return 0, nil, err
	}
	page, err := s.List(r.Context(), actor, filter)
	if page.NextCursor != nil {
		cursor := scope + "." + *page.NextCursor
		page.NextCursor = &cursor
	}
	return 200, page, err
}
func (s *Service) listLabelsHTTP(_ http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	limit, after, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.ListLabels(r.Context(), actor, workspace, limit, after)
	return 200, page, err
}
func (s *Service) createLabelHTTP(w http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	var input LabelInput
	if decodeMutation(w, r, &input, 16*1024) != nil {
		return 0, nil, apperr.ErrInvalid
	}
	item, err := s.SaveLabel(r.Context(), actor, workspace, uuid.Nil, input)
	return 201, item, err
}
func (s *Service) updateLabelHTTP(w http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	id, err := middleware.ParseID(chi.URLParam(r, "label_id"))
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	var input LabelInput
	if decodeMutation(w, r, &input, 16*1024) != nil {
		return 0, nil, apperr.ErrInvalid
	}
	item, err := s.SaveLabel(r.Context(), actor, workspace, id, input)
	return 200, item, err
}
func (s *Service) deleteLabelHTTP(_ http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	id, err := middleware.ParseID(chi.URLParam(r, "label_id"))
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	return 204, nil, s.DeleteLabel(r.Context(), actor, workspace, id)
}
