package repository

import (
	"net/http"
	"regexp"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

// Provider calls must end before the proxy gives up at 12 seconds.
const requestTimeout = 11 * time.Second

var githubIDPattern = regexp.MustCompile(`^[1-9][0-9]{0,18}$`)

func (s *Service) Register(r chi.Router, authenticate func(http.Handler) http.Handler) {
	r.Group(func(protected chi.Router) {
		protected.Use(middleware.Timeout(requestTimeout), authenticate)
		protected.Get("/api/v1/workspaces/github/repositories", s.onboardingHTTP)
		protected.Get("/api/v1/workspaces/github/installation-url", s.onboardingHTTP)

		protected.Post("/api/v1/workspaces/{workspace_id}/members/sync", s.handle("workspace_id", s.syncMembersHTTP))
		protected.Post("/api/v1/workspaces/{workspace_id}/github-management", s.handle("workspace_id", s.enableManagementHTTP))
		protected.Get("/api/v1/workspaces/{workspace_id}/github/installation-url", s.handle("workspace_id", s.installationURLHTTP))
		protected.Get("/api/v1/workspaces/{workspace_id}/repositories/available", s.handle("workspace_id", s.availableHTTP))
		protected.Get("/api/v1/workspaces/{workspace_id}/repositories", s.handle("workspace_id", s.listHTTP))
		protected.Post("/api/v1/workspaces/{workspace_id}/repositories", s.handle("workspace_id", s.connectHTTP))
		protected.Get("/api/v1/repositories/{repository_id}", s.handle("repository_id", s.getHTTP))
		protected.Delete("/api/v1/repositories/{repository_id}", s.handle("repository_id", s.disconnectHTTP))
		protected.Get("/api/v1/repositories/{repository_id}/remote-branches", s.handle("repository_id", s.branchesHTTP))
	})
}

type endpoint func(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error)

func (s *Service) handle(parameter string, next endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor := auth.ProfileFromContext(r.Context()).User.ID
		if !s.limit.Allow(actor) {
			middleware.Error(w, 429, "rate_limited", "Try again later")
			return
		}
		id, err := middleware.ParseID(chi.URLParam(r, parameter))
		if err != nil {
			apperr.Write(s.logger, w, "repository", apperr.ErrInvalid)
			return
		}
		status, result, err := next(w, r, actor, id)
		if err != nil {
			apperr.Write(s.logger, w, "repository", err)
			return
		}
		middleware.JSON(w, status, result)
	}
}

func (s *Service) installationURLHTTP(_ http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	location, err := s.InstallationURL(r.Context(), actor, workspace)
	return 200, map[string]string{"url": location}, err
}

func (s *Service) availableHTTP(_ http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	limit, err := middleware.PageLimit(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.Available(r.Context(), actor, workspace, limit, r.URL.Query().Get("cursor"))
	return 200, page, err
}

func (s *Service) listHTTP(_ http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	limit, after, err := middleware.PageParams(r)
	if err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.List(r.Context(), actor, workspace, limit, after)
	return 200, page, err
}

func (s *Service) connectHTTP(w http.ResponseWriter, r *http.Request, actor, workspace uuid.UUID) (int, any, error) {
	var input struct {
		RepositoryID   string `json:"github_repo_id"`
		InstallationID string `json:"github_installation_id"`
	}
	if middleware.DecodeJSON(w, r, &input) != nil || !githubIDPattern.MatchString(input.RepositoryID) || !githubIDPattern.MatchString(input.InstallationID) {
		return 0, nil, apperr.ErrInvalid
	}
	repositoryID, repositoryErr := strconv.ParseInt(input.RepositoryID, 10, 64)
	installationID, installationErr := strconv.ParseInt(input.InstallationID, 10, 64)
	if repositoryErr != nil || installationErr != nil {
		return 0, nil, apperr.ErrInvalid
	}
	result, err := s.Connect(r.Context(), actor, workspace, installationID, repositoryID)
	return 201, result, err
}

func (s *Service) getHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	result, err := s.Get(r.Context(), actor, id)
	return 200, result, err
}

func (s *Service) disconnectHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	result, err := s.Disconnect(r.Context(), actor, id)
	return 200, result, err
}

func (s *Service) branchesHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	limit, err := middleware.PageLimit(r)
	query := r.URL.Query()
	search := query.Get("q")
	if err != nil || !utf8.ValidString(search) || utf8.RuneCountInString(search) > 160 || (query.Has("q") && search == "") {
		return 0, nil, apperr.ErrInvalid
	}
	page, err := s.Branches(r.Context(), actor, id, limit, query.Get("cursor"), search)
	return 200, page, err
}

func (s *Service) onboardingHTTP(w http.ResponseWriter, r *http.Request) {
	actor := auth.ProfileFromContext(r.Context()).User.ID
	if !s.limit.Allow(actor) {
		middleware.Error(w, 429, "rate_limited", "Try again later")
		return
	}
	var result any
	var err error
	status := 200
	switch r.URL.Path {
	case "/api/v1/workspaces/github/repositories":
		var limit int
		limit, err = middleware.PageLimit(r)
		if err == nil {
			result, err = s.Available(r.Context(), actor, uuid.Nil, limit, r.URL.Query().Get("cursor"))
		}
	case "/api/v1/workspaces/github/installation-url":
		result = map[string]string{"url": "https://github.com/apps/" + s.slug + "/installations/new"}
	default:
		var input ManagedCreateInput
		if middleware.DecodeJSON(w, r, &input) != nil || !githubIDPattern.MatchString(input.GitHubRepoID) || !githubIDPattern.MatchString(input.GitHubInstallationID) {
			err = apperr.ErrInvalid
			break
		}
		repositoryID, e1 := strconv.ParseInt(input.GitHubRepoID, 10, 64)
		installationID, e2 := strconv.ParseInt(input.GitHubInstallationID, 10, 64)
		if e1 != nil || e2 != nil {
			err = apperr.ErrInvalid
			break
		}
		result, err = s.CreateManaged(r.Context(), actor, input.CreateInput, installationID, repositoryID)
		status = 201
	}
	if err != nil {
		apperr.Write(s.logger, w, "github_workspace", err)
		return
	}
	middleware.JSON(w, status, result)
}

func (s *Service) syncMembersHTTP(_ http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	onlyIfStale := false
	if values, ok := r.URL.Query()["if_stale"]; ok {
		if len(values) != 1 || (values[0] != "true" && values[0] != "false") {
			return 0, nil, apperr.ErrInvalid
		}
		onlyIfStale = values[0] == "true"
	}
	skipped, err := s.SyncMembers(r.Context(), actor, id, onlyIfStale)
	result := map[string]bool{"synced": err == nil}
	if skipped {
		result["skipped"] = true
	}
	return 200, result, err
}

func (s *Service) enableManagementHTTP(w http.ResponseWriter, r *http.Request, actor, id uuid.UUID) (int, any, error) {
	var body struct {
		Apply bool `json:"apply"`
	}
	if err := middleware.DecodeJSON(w, r, &body); err != nil {
		return 0, nil, apperr.ErrInvalid
	}
	result, err := s.EnableGitHubManagement(r.Context(), actor, id, body.Apply)
	return 200, result, err
}
