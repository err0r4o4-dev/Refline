package github

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unsafe"

	gh "github.com/google/go-github/v93/github"
	"refline/backend/internal/apperr"
)

func TestAPIPausesAUserAfterARateLimit(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	const secondary = `{"message":"You have exceeded a secondary rate limit","documentation_url":"https://docs.github.com/rest/using-the-rest-api/rate-limits-for-the-rest-api#about-secondary-rate-limits"}`
	at := func(after time.Duration) string { return strconv.FormatInt(now.Add(after).Unix(), 10) }
	const ok, denied, limited = http.StatusOK, http.StatusForbidden, http.StatusTooManyRequests
	for name, tc := range map[string]struct {
		status  int
		headers map[string]string
		pause   time.Duration
		body    string
	}{
		"primary limit":             {denied, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(10 * time.Minute)}, 10 * time.Minute, ""},
		"last allowed request":      {ok, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(10 * time.Minute), "X-RateLimit-Resource": "core"}, 10 * time.Minute, ""},
		"secondary limit":           {denied, map[string]string{"X-RateLimit-Remaining": "40", "Retry-After": "30"}, 30 * time.Second, secondary},
		"secondary limit, no time":  {denied, map[string]string{"X-RateLimit-Remaining": "40"}, time.Minute, `{"documentation_url":"https://docs.github.com/rest/overview/rate-limits-for-the-rest-api#about-secondary-rate-limits"}`},
		"older secondary limit":     {denied, nil, time.Minute, `{"documentation_url":"https://developer.github.com/v3/#abuse-rate-limits"}`},
		"limit without a time":      {limited, nil, time.Minute, ""},
		"limit with a time gone by": {limited, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(-time.Minute)}, time.Minute, ""},
		"limit with a distant time": {limited, map[string]string{"Retry-After": "999999"}, time.Hour, ""},
		"missing permission":        {denied, map[string]string{"X-RateLimit-Remaining": "40"}, 0, `{"message":"Resource not accessible by integration","documentation_url":"https://docs.github.com/rest/repos/repos#get-a-repository"}`},
		"another resource used up":  {ok, map[string]string{"X-RateLimit-Remaining": "0", "X-RateLimit-Reset": at(10 * time.Minute), "X-RateLimit-Resource": "search"}, 0, ""},
		"success with budget left":  {ok, map[string]string{"X-RateLimit-Remaining": "1", "X-RateLimit-Reset": at(10 * time.Minute)}, 0, ""},
	} {
		t.Run(name, func(t *testing.T) {
			var requests atomic.Int32
			api := apiFixture(t, func(w http.ResponseWriter, _ *http.Request) {
				if requests.Add(1) == 1 {
					for key, value := range tc.headers {
						w.Header().Set(key, value)
					}
					w.WriteHeader(tc.status)
					if tc.body != "" {
						w.Write([]byte(tc.body))
						return
					}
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

// A refused response is inspected for a limit, so its error must still be read completely.
func TestInspectingARefusalKeepsItsError(t *testing.T) {
	api := apiFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		w.Write([]byte(`{"message":"` + strings.Repeat("x", 2*maxRefusal) + `"}`))
	})
	client, err := api.as("token")
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = client.Repositories.Get(context.Background(), "acme", "api")
	var refusal *gh.ErrorResponse
	if !errors.As(err, &refusal) || len(refusal.Message) != 2*maxRefusal {
		t.Fatal("the message of GitHub was cut off")
	}
}

func TestPauseEndsWhileTheInstanceIsSuspended(t *testing.T) {
	api := apiFixture(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Retry-After", "30")
		w.WriteHeader(http.StatusTooManyRequests)
	})
	clock := time.Now()
	api.limits.now = func() time.Time { return clock }
	api.Repository(context.Background(), "token", "acme", "api")
	if !api.Limited("token") || api.Limited("other") {
		t.Fatal("only the limited user pauses")
	}
	// Moves only the wall clock, as a suspension does. The seconds start at bit 30 of a time with a monotonic reading.
	before := clock
	*(*uint64)(unsafe.Pointer(&clock)) += 30 << 30
	if clock.Sub(before) != 0 || clock.Round(0).Sub(before.Round(0)) != 30*time.Second {
		t.Fatal("the layout of time.Time changed, so this test must change too")
	}
	if api.Limited("token") {
		t.Fatal("the pause outlasted the time that GitHub announced")
	}
}
