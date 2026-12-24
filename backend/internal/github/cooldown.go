package github

import (
	"crypto/sha256"
	"net/http"
	"strconv"
	"sync"
	"time"

	"refline/backend/internal/apperr"
)

const (
	defaultCooldown = time.Minute
	maxCooldown     = time.Hour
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
	if until.After(c.until[key]) {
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
	if status == http.StatusTooManyRequests {
		return now.Add(defaultCooldown)
	}
	return time.Time{}
}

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
