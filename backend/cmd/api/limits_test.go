package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/activity"
	"refline/backend/internal/branch"
	"refline/backend/internal/member"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/workspace"
)

// Every protected route must count a request before the membership check, which can call GitHub and fail.
func TestEveryProtectedRouteCountsFailedMembershipChecks(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	user, checks := uuid.Must(uuid.NewV7()), 0
	// Stands in for the sign-in, followed by a membership check during an outage of GitHub.
	require := func(http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !middleware.AllowUser(w, r, user) {
				return
			}
			checks++
			w.WriteHeader(http.StatusBadGateway)
		})
	}
	routes := func() chi.Router {
		router := chi.NewRouter()
		repositories := repository.NewService(nil, nil, nil, "", logger)
		workspace.NewService(nil, logger).RegisterReadAndUpdate(router, require)
		repositories.Register(router, require)
		repositories.RegisterManagedCreation(router, require)
		task.NewService(nil, repositories, logger).Register(router, require)
		branch.NewService(nil, repositories, nil, "", 0, logger).Register(router, require)
		branch.NewCreationService(nil, repositories, nil, logger).Register(router, require)
		branch.NewMergeService(nil, repositories, nil, logger).Register(router, require)
		notify.NewService(nil, nil, nil, logger).Register(router, require)
		settle.NewService(nil, repositories, nil, logger).Register(router, require)
		member.NewService(nil, nil, nil, logger).Register(router, require)
		activity.NewService(nil, repositories, logger).Register(router, require)
		return router
	}
	total := 0
	err := chi.Walk(routes(), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		total++
		router, path := routes(), strings.NewReplacer("{", "", "}", "").Replace(route)
		checks = 0
		// More than two full windows, because the minute can change during the loop.
		refused := 0
		for range 250 {
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, path, nil))
			if w.Code == http.StatusTooManyRequests {
				refused++
			}
		}
		if refused == 0 || checks != 250-refused {
			t.Errorf("%s %s: %d requests refused, %d membership checks", method, route, refused, checks)
		}
		return nil
	})
	if err != nil || total < 30 {
		t.Fatalf("%d routes, %v", total, err)
	}
}
