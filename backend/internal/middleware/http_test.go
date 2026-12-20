package middleware

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestTimeoutBoundsRequestContext(t *testing.T) {
	var err error
	handler := Timeout(time.Millisecond)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			err = r.Context().Err()
		case <-time.After(2 * time.Second):
		}
	}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("request work must stop at the deadline")
	}
}

func TestLogFailureRecordsOnlySafeClass(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{fmt.Errorf("wrapped: %w", &pgconn.PgError{Code: "40001", Message: "private-detail", Detail: "private-detail"}), "sqlstate_40001"},
		{fmt.Errorf("private-detail: %w", context.DeadlineExceeded), "timeout"},
		{errors.New("private-detail"), "unexpected"},
	} {
		var output bytes.Buffer
		w := httptest.NewRecorder()
		w.Header().Set("X-Request-ID", "fixture-request")
		LogFailure(slog.New(slog.NewJSONHandler(&output, nil)), w, "workspace", test.err)
		line := output.String()
		if !strings.Contains(line, test.want) || !strings.Contains(line, "fixture-request") || strings.Contains(line, "private-detail") {
			t.Errorf("unsafe or incomplete log: %s", line)
		}
	}
}
