package health

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type probeFunc func(context.Context) error

func (probe probeFunc) Ping(ctx context.Context) error { return probe(ctx) }

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func TestLivenessDoesNotDependOnDatabase(t *testing.T) {
	router := NewRouter(probeFunc(func(context.Context) error {
		t.Fatal("liveness must not check the database")
		return nil
	}), quietLogger())
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/live", nil))
	assertHealth(t, response, http.StatusOK, "ok")
}

func TestReadinessUsesBoundedDatabaseProbe(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		code   int
		status string
	}{
		{"available", nil, http.StatusOK, "ok"},
		{"unavailable", errors.New("private database failure detail"), http.StatusServiceUnavailable, "unavailable"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			router := NewRouter(probeFunc(func(ctx context.Context) error {
				deadline, ok := ctx.Deadline()
				if !ok || time.Until(deadline) <= 0 || time.Until(deadline) > 2*time.Second {
					t.Fatal("database readiness probe requires a bounded context")
				}
				return tc.err
			}), quietLogger())
			response := httptest.NewRecorder()
			router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil))
			assertHealth(t, response, tc.code, tc.status)
			if strings.Contains(response.Body.String(), "private database failure detail") {
				t.Fatal("database details exposed")
			}
		})
	}
}

func TestUnknownRouteReturnsStructuredError(t *testing.T) {
	router := NewRouter(probeFunc(func(context.Context) error { return nil }), quietLogger())
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/unknown", nil)
	request.Header.Set("X-Request-ID", "untrusted-input")
	router.ServeHTTP(response, request)
	if response.Code != http.StatusNotFound {
		t.Fatalf("status = %d", response.Code)
	}
	var result map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result["code"] != "not_found" || result["message"] == "" || result["request_id"] == "" || result["request_id"] == "untrusted-input" {
		t.Fatal("error envelope must include a server-generated request identifier")
	}
}

func assertHealth(t *testing.T, response *httptest.ResponseRecorder, statusCode int, status string) {
	t.Helper()
	if response.Code != statusCode {
		t.Fatalf("status = %d, want %d", response.Code, statusCode)
	}
	if !strings.HasPrefix(response.Header().Get("Content-Type"), "application/json") || !strings.Contains(response.Header().Get("Cache-Control"), "no-store") {
		t.Fatal("expected JSON and no-store")
	}
	var result map[string]string
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 || result["status"] != status {
		t.Fatalf("unexpected health response: %v", result)
	}
}
