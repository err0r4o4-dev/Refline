package github

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"refline/backend/internal/apperr"
)

const (
	defaultCooldown = time.Minute
	maxCooldown     = time.Hour
	// maxRefusal is how much of a refused response is searched for a limit.
	maxRefusal = 64 << 10
)

// cooldown remembers which tokens GitHub limits, so requests that would be refused are not sent.
// It is process-local: another instance learns about a limit from its own first refusal.
type cooldown struct {
	now   func() time.Time
	mutex sync.Mutex
	until map[[sha256.Size]byte]time.Time
}

func newCooldown() *cooldown {
	return &cooldown{now: time.Now, until: map[[sha256.Size]byte]time.Time{}}
}

func (c *cooldown) active(key [sha256.Size]byte) bool {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.now().Before(c.until[key])
}

func (c *cooldown) observe(key [sha256.Size]byte, response *http.Response) {
	now := c.now()
	until := limitedUntil(response, now)
	if until.IsZero() {
		return
	}
	if latest := now.Add(maxCooldown); until.After(latest) {
		until = latest
	}
	c.mutex.Lock()
	defer c.mutex.Unlock()
	for other, end := range c.until {
		if !now.Before(end) {
			delete(c.until, other)
		}
	}
	// Without its monotonic reading, the time also passes while a server instance is suspended.
	if until = until.Round(0); until.After(c.until[key]) {
		c.until[key] = until
	}
}

// limitedUntil returns the zero time when the response does not announce a limit.
func limitedUntil(response *http.Response, now time.Time) time.Time {
	header, status := response.Header, response.StatusCode
	if status == http.StatusForbidden || status == http.StatusTooManyRequests {
		if seconds, err := strconv.ParseInt(header.Get("Retry-After"), 10, 32); err == nil && seconds > 0 {
			return now.Add(time.Duration(seconds) * time.Second)
		}
	}
	// Other resources, such as search, have their own budget.
	if resource := header.Get("X-RateLimit-Resource"); header.Get("X-RateLimit-Remaining") == "0" && (resource == "" || resource == "core") {
		if reset, err := strconv.ParseInt(header.Get("X-RateLimit-Reset"), 10, 64); err == nil && time.Unix(reset, 0).After(now) {
			return time.Unix(reset, 0)
		}
	}
	if status == http.StatusTooManyRequests || status == http.StatusForbidden && secondaryLimit(response) {
		return now.Add(defaultCooldown)
	}
	return time.Time{}
}

// secondaryLimit reports whether a refusal names a secondary limit, by the same links as go-github. GitHub can send one
// without any header that tells it from a missing permission. The body stays readable.
func secondaryLimit(response *http.Response) bool {
	body := response.Body
	start, _ := io.ReadAll(io.LimitReader(body, maxRefusal))
	response.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(start), body), body}
	var refusal struct {
		Link string `json:"documentation_url"`
	}
	return json.Unmarshal(start, &refusal) == nil && (strings.HasSuffix(refusal.Link, "secondary-rate-limits") || strings.HasSuffix(refusal.Link, "#abuse-rate-limits"))
}

// Limited reports whether requests with this token are paused.
func (a *API) Limited(token string) bool { return a.limits.active(sha256.Sum256([]byte(token))) }

// limitTransport refuses requests of a limited token before they leave the server.
type limitTransport struct {
	base   http.RoundTripper
	limits *cooldown
	key    [sha256.Size]byte
}

func (t limitTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	if t.limits.active(t.key) {
		if request.Body != nil {
			request.Body.Close()
		}
		return nil, apperr.ProviderRateLimited
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	response, err := base.RoundTrip(request)
	if err == nil {
		t.limits.observe(t.key, response)
	}
	return response, err
}
