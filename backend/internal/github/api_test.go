package github

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/member"
	"refline/backend/internal/repository"
)

var _ member.Provider = (*API)(nil)

func apiFixture(t *testing.T, handler http.HandlerFunc) *API {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	api := NewAPI()
	api.client.Transport = localTransport{target}
	return api
}

func TestAPIMapsFailuresWithoutProviderText(t *testing.T) {
	for status, want := range map[int]error{
		401: auth.ErrGitHubAuthorization, 403: apperr.ProviderDenied, 404: apperr.ProviderNotFound, 422: apperr.ProviderRejected,
		429: apperr.ProviderRateLimited, 500: apperr.ProviderUnavailable, 502: apperr.ProviderUnavailable,
	} {
		api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte(`{"message":"private-detail"}`))
		})
		_, err := api.Repository(context.Background(), "token", "acme", "api")
		if !errors.Is(err, want) || strings.Contains(err.Error(), "private-detail") {
			t.Errorf("status %d = %v, want %v", status, err, want)
		}
		if refused := apperr.Refused(err); refused != (status < 500) {
			t.Errorf("status %d refused = %t", status, refused)
		}
	}
}

func TestInstallationsLogsNoProviderText(t *testing.T) {
	var logs bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	api := apiFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"private-detail"}`))
	})
	if _, err := api.Installations(context.Background(), "token"); !errors.Is(err, apperr.ProviderDenied) || logs.Len() != 0 {
		t.Fatalf("err = %v, logs = %q", err, logs.String())
	}
}

func TestBranchRefs(t *testing.T) {
	const sha = "0123456789abcdef0123456789abcdef01234567"
	for _, tc := range []struct {
		method, path, ref, objectSHA string
		status                       int
		want                         error
	}{
		{"GET", "/repos/acme/api/git/ref/heads/release/v1", "refs/heads/release/v1", sha, 200, nil},
		{"GET", "/repos/acme/api/git/ref/heads/release/v1", "refs/heads/release/v10", sha, 200, apperr.ProviderUnavailable},
		{"GET", "/repos/acme/api/git/ref/heads/release/v1", "", "", 404, apperr.ProviderNotFound},
		{"POST", "/repos/acme/api/git/refs", "refs/heads/release/v1", sha, 201, nil},
		{"POST", "/repos/acme/api/git/refs", "refs/heads/release/v1", "bad", 201, apperr.ProviderUnavailable},
		{"POST", "/repos/acme/api/git/refs", "", "", 422, apperr.ProviderRejected},
		{"POST", "/repos/acme/api/git/refs", "", "", 502, apperr.ProviderUnavailable},
	} {
		api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
			if r.Method != tc.method || r.URL.Path != tc.path {
				t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			}
			if tc.method == "POST" {
				body, _ := io.ReadAll(r.Body)
				if strings.TrimSpace(string(body)) != `{"ref":"refs/heads/release/v1","sha":"`+sha+`"}` {
					t.Error("wrong ref payload")
				}
			}
			w.WriteHeader(tc.status)
			w.Write([]byte(`{"ref":"` + tc.ref + `","object":{"type":"commit","sha":"` + tc.objectSHA + `"}}`))
		})
		var got string
		var err error
		if tc.method == "GET" {
			got, err = api.BranchRef(context.Background(), "token", "acme", "api", "release/v1")
		} else {
			got, err = api.CreateBranchRef(context.Background(), "token", "acme", "api", "release/v1", sha)
		}
		if !errors.Is(err, tc.want) || (tc.want == nil && got != sha) {
			t.Errorf("%s %d: %s, %v", tc.method, tc.status, got, err)
		}
	}
}

func TestAPIRateLimitIsNotADenial(t *testing.T) {
	api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-RateLimit-Limit", "60")
		w.Header().Set("X-RateLimit-Remaining", "0")
		w.Header().Set("X-RateLimit-Reset", "4102444800")
		w.WriteHeader(403)
		w.Write([]byte(`{"message":"API rate limit exceeded"}`))
	})
	if _, err := api.Repository(context.Background(), "token", "acme", "api"); !errors.Is(err, apperr.ProviderRateLimited) {
		t.Fatalf("rate limit = %v", err)
	}
}

func TestAPIFollowsRenamesButNeverSendsTheTokenElsewhere(t *testing.T) {
	target := ""
	leaked := false
	api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/acme/old":
			http.Redirect(w, r, target, http.StatusMovedPermanently)
		case "/repositories/7":
			if r.Header.Get("Authorization") != "Bearer user-token" {
				t.Error("redirect on the API host must stay authenticated")
			}
			w.Write([]byte(`{"id":7,"name":"new","default_branch":"main","owner":{"login":"acme","type":"Organization"},"permissions":{"pull":true,"push":true,"admin":false}}`))
		default:
			leaked = true
		}
	})
	target = "https://api.github.com/repositories/7"
	got, err := api.Repository(context.Background(), "user-token", "acme", "old")
	if err != nil || got != (repository.Remote{ID: 7, Owner: "acme", Name: "new", DefaultBranch: "main", Organization: true, Permission: repository.Push}) {
		t.Fatalf("renamed repository = %+v, %v", got, err)
	}
	for _, target = range []string{"https://attacker.invalid/steal", "http://api.github.com/repositories/7"} {
		if _, err := api.Repository(context.Background(), "user-token", "acme", "old"); !errors.Is(err, apperr.ProviderUnavailable) || leaked {
			t.Fatalf("redirect to %s = %v, leaked %t", target, err, leaked)
		}
	}
}

func TestAPIInvite(t *testing.T) {
	for _, test := range []struct {
		name, permission, wantBody string
		status                     int
		response                   string
		want                       int64
	}{
		{"organization", "pull", `{"permission":"pull"}`, 201, `{"id":42}`, 42},
		{"personal", "", `{}`, 201, `{"id":43}`, 43},
		{"already has access", "push", `{"permission":"push"}`, 204, "", 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
				body, _ := io.ReadAll(r.Body)
				if r.Method != "PUT" || r.URL.Path != "/repos/acme/api/collaborators/dev" || strings.TrimSpace(string(body)) != test.wantBody {
					t.Errorf("%s %s %s", r.Method, r.URL.Path, body)
				}
				w.WriteHeader(test.status)
				w.Write([]byte(test.response))
			})
			got, err := api.Invite(context.Background(), "token", "acme", "api", "dev", test.permission)
			if err != nil || got != test.want {
				t.Fatalf("invite = %d, %v", got, err)
			}
		})
	}
}

func TestAPIListsAndIdentity(t *testing.T) {
	api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/user/installations":
			w.Write([]byte(`{"installations":[{"id":1},{"id":2,"suspended_at":"2026-01-01T00:00:00Z"}]}`))
		case "/repos/acme/api/invitations":
			w.Write([]byte(`[{"id":5,"invitee":{"id":9},"expired":true},{"id":6,"invitee":{"id":9}}]`))
		case "/repos/acme/api/collaborators/dev/permission":
			w.Write([]byte(`{"permission":"write","role_name":"maintain"}`))
		case "/users/acme":
			w.Write([]byte(`{"id":8,"login":"acme","type":"Organization"}`))
		}
	})
	ctx := context.Background()
	if ids, err := api.Installations(ctx, "token"); err != nil || len(ids) != 1 || ids[0] != 1 {
		t.Errorf("installations = %v, %v", ids, err)
	}
	if id, err := api.PendingInvitation(ctx, "token", "acme", "api", 9); err != nil || id != 6 {
		t.Errorf("pending invitation = %d, %v", id, err)
	}
	if permission, err := api.UserPermission(ctx, "token", "acme", "api", "dev"); err != nil || permission != repository.Push {
		t.Errorf("permission = %d, %v", permission, err)
	}
	if _, _, err := api.User(ctx, "token", "acme"); !errors.Is(err, apperr.ProviderNotFound) {
		t.Errorf("organization resolved as a user: %v", err)
	}
}

func TestAPIRemoveAndCheckCollaborator(t *testing.T) {
	api := apiFixture(t, func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodDelete && r.URL.Path == "/repos/acme/api/collaborators/dev":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/api/collaborators/dev":
			w.WriteHeader(http.StatusNotFound)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/api/collaborators/team-member":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/repos/acme/api/collaborators/denied":
			w.WriteHeader(http.StatusForbidden)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	})
	ctx := context.Background()
	if err := api.RemoveCollaborator(ctx, "token", "acme", "api", "dev"); err != nil {
		t.Fatalf("RemoveCollaborator = %v", err)
	}
	if ok, err := api.IsCollaborator(ctx, "token", "acme", "api", "dev"); err != nil || ok {
		t.Fatalf("IsCollaborator(dev) = %t, %v", ok, err)
	}
	if ok, err := api.IsCollaborator(ctx, "token", "acme", "api", "team-member"); err != nil || !ok {
		t.Fatalf("IsCollaborator(team-member) = %t, %v", ok, err)
	}
	if _, err := api.IsCollaborator(ctx, "token", "acme", "api", "denied"); !errors.Is(err, apperr.ProviderDenied) {
		t.Fatalf("IsCollaborator(denied) = %v", err)
	}
}
