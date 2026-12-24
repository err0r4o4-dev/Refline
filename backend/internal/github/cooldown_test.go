package github

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"refline/backend/internal/apperr"
)

func TestAPIPausesAUserAfterARateLimit(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	at := func(after time.Duration) string { return strconv.FormatInt(now.Add(after).Unix(), 10) }
	const ok, denied, limited = http.StatusOK, http.StatusForbidden, http.StatusTooManyRequests
	for name, tc := range map[string]struct {
		status  int
		headers map[string]string
		pause   time.Duration
	}{
		"primary limit":             {denied, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(10 * time.Minute)}, 10 * time.Minute},
		"last allowed request":      {ok, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(10 * time.Minute), "X-RateLimit-Resource": "core"}, 10 * time.Minute},
		"secondary limit":           {denied, map[string]string{"X-RateLimit-Remaining": "40", "Retry-After": "30"}, 30 * time.Second},
		"limit without a time":      {limited, nil, time.Minute},
		"limit with a time gone by": {limited, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(-time.Minute)}, time.Minute},
		"limit with a distant time": {limited, map[string]string{"Retry-After": "999999"}, time.Hour},
		"missing permission":        {denied, map[string]string{"X-RateLimit-Remaining": "40"}, 0},
		"another resource used up":  {ok, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(10 * time.Minute), "X-RateLimit-Resource": "search"}, 0},
		"success with budget left":  {ok, map[string]string{"X-RateLimit-Remaining": "1", "X-RateLimit-Reset": at(10 * time.Minute)}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			api := apiFixture(t, func(w http.ResponseWriter, _ *http.Request) {
				if requests.Add(1) == 1 {
					for key, value := range tc.headers {
						w.Header().Set(key, value)
					}
					w.WriteHeader(tc.status)
				}
				w.Write([]byte(`{}`))
			})
			clock := now
			api.limits.now = func() time.Time { return clock }
			call := func(token string) error {
				_, err := api.Repository(context.Background(), token, "acme", "api")
				return err
			}
			call("limited")
			if tc.pause == 0 {
				if err := call("limited"); err != nil || requests.Load() != 2 {
					t.Fatalf("err = %v after %d requests, want no pause", err, requests.Load())
				}
				return
			}
			clock = now.Add(tc.pause - time.Second)
			if err := call("limited"); !errors.Is(err, apperr.ProviderRateLimited) || requests.Load() != 1 {
				t.Fatalf("err = %v after %d requests, want a pause", err, requests.Load())
			}
			if err := call("other"); err != nil || requests.Load() != 2 {
				t.Fatalf("another user: %v after %d requests", err, requests.Load())
			}
			clock = now.Add(tc.pause)
			if err := call("limited"); err != nil || requests.Load() != 3 {
				t.Fatalf("after the pause: %v after %d requests", err, requests.Load())
			}
		})
	}
}
