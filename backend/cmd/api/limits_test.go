package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"refline/backend/internal/activity"
	"refline/backend/internal/branch"
	"refline/backend/internal/branchrule"
	"refline/backend/internal/member"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/repository"
	"refline/backend/internal/settle"
	"refline/backend/internal/task"
	"refline/backend/internal/workspace"
)

// The routes behind the membership check, grouped by the counter that they share.
var countedRoutes = []struct {
	max    int
	routes []string
}{
	{120, []string{"GET /workspaces", "GET /workspaces/{workspace_id}", "PATCH /workspaces/{workspace_id}", "DELETE /workspaces/{workspace_id}"}},
	{120, []string{
		"POST /workspaces", "GET /workspaces/github/repositories", "GET /workspaces/github/installation-url",
		"POST /workspaces/{workspace_id}/members/sync", "POST /workspaces/{workspace_id}/github-management",
		"GET /workspaces/{workspace_id}/github/installation-url", "GET /workspaces/{workspace_id}/repositories/available",
		"GET /workspaces/{workspace_id}/repositories", "POST /workspaces/{workspace_id}/repositories",
		"GET /repositories/{repository_id}", "DELETE /repositories/{repository_id}", "GET /repositories/{repository_id}/remote-branches",
	}},
	{120, []string{"GET /workspaces/{workspace_id}/tasks", "POST /workspaces/{workspace_id}/tasks", "GET /tasks/{task_id}", "PATCH /tasks/{task_id}", "DELETE /tasks/{task_id}", "POST /tasks/{task_id}/restore", "POST /tasks/{task_id}/delete"}},
	{120, []string{
		"GET /workspaces/{workspace_id}/members", "PATCH /workspaces/{workspace_id}/members/{user_id}", "DELETE /workspaces/{workspace_id}/members/{user_id}",
		"GET /workspaces/{workspace_id}/invitations", "POST /workspaces/{workspace_id}/invitations", "DELETE /workspaces/{workspace_id}/invitations/{invitation_id}",
		"GET /invitations", "POST /invitations/{invitation_id}/accept",
	}},
	{120, []string{
		"GET /workspaces/{workspace_id}/notifications", "PUT /workspaces/{workspace_id}/notifications/{provider}",
		"DELETE /workspaces/{workspace_id}/notifications/{provider}", "POST /workspaces/{workspace_id}/notifications/{provider}/test",
	}},
	{120, []string{"GET /workspaces/{workspace_id}/activity"}},
	{120, []string{"GET /repositories/{repository_id}/branch-rules"}},
	{30, []string{"PUT /repositories/{repository_id}/branch-rules"}},
	{30, []string{"POST /tasks/{task_id}/branch-suggestions"}},
	{30, []string{"POST /workspaces/{workspace_id}/merge-checks"}},
	{120, []string{"GET /tasks/{task_id}/branches", "GET /tasks/{task_id}/branch-name", "GET /branches/{branch_id}", "GET /workspaces/{workspace_id}/branches"}},
	{30, []string{"POST /tasks/{task_id}/branches"}},
	{120, []string{"GET /branches/{branch_id}/merge"}},
	{30, []string{"POST /branches/{branch_id}/pull-request", "POST /branches/{branch_id}/merge", "POST /branches/{branch_id}/delete", "POST /branches/{branch_id}/restore"}},
}

// Every route behind the membership check must count a request before that check, which can call GitHub and fail.
// The stand-in replaces the sign-in, so the integration tests cover the order inside auth.Require.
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
	type register = func(chi.Router, func(http.Handler) http.Handler)
	services := func() []register {
		repositories := repository.NewService(nil, nil, nil, "", logger)
		return []register{
			workspace.NewService(nil, logger).RegisterReadAndUpdate,
			repositories.Register,
			repositories.RegisterManagedCreation,
			task.NewService(nil, repositories, logger).Register,
			branch.NewService(nil, repositories, nil, "", 0, logger).Register,
			branch.NewCreationService(nil, repositories, nil, logger).Register,
			branch.NewMergeService(nil, repositories, nil, logger).Register,
			branchrule.NewService(nil, repositories, nil, logger).Register,
			notify.NewService(nil, nil, nil, logger).Register,
			settle.NewService(nil, repositories, nil, logger).Register,
			member.NewService(nil, nil, nil, logger).Register,
			activity.NewService(nil, repositories, logger).Register,
		}
	}
	routes := func() chi.Router {
		router := chi.NewRouter()
		for _, register := range services() {
			register(router, require)
		}
		return router
	}
	// The list above is written by hand. A service that only main.go registers would not be tested.
	source, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := strings.Count(string(source), "(router, requireMembership)"), len(services()); got != want {
		t.Fatalf("main.go registers %d services behind the membership check, and this test %d", got, want)
	}

	counter := map[string]int{}
	for i, group := range countedRoutes {
		for _, route := range group.routes {
			counter[route] = i
		}
	}
	registered := map[string]bool{}
	if err := chi.Walk(routes(), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		name := method + " " + strings.TrimPrefix(route, "/api/v1")
		registered[name] = true
		if _, ok := counter[name]; !ok {
			t.Errorf("%s has no expected limit", name)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for route := range counter {
		if !registered[route] {
			t.Errorf("%s is not registered", route)
		}
	}
	if t.Failed() {
		return
	}

	for route, used := range counter {
		router := routes()
		send := func(route string) int {
			method, path, _ := strings.Cut(route, " ")
			w := httptest.NewRecorder()
			router.ServeHTTP(w, httptest.NewRequest(method, "/api/v1"+strings.NewReplacer("{", "", "}", "").Replace(path), nil))
			return w.Code
		}
		checks = 0
		limit := countedRoutes[used].max
		for range limit + 5 {
			send(route)
		}
		if checks != limit {
			t.Errorf("%s: %d requests reached the membership check, want %d", route, checks, limit)
		}
		// The used-up counter refuses the routes that share it, and no others.
		for other, index := range counter {
			if refused := send(other) == http.StatusTooManyRequests; refused != (index == used) {
				t.Errorf("after the limit of %s, %s is refused: %t", route, other, refused)
			}
		}
	}
}
