// Package apperr holds the error kinds shared by repository-scoped services and their HTTP mapping.
package apperr

import (
	"errors"
	"log/slog"
	"net/http"

	"refline/backend/internal/auth"
	"refline/backend/internal/middleware"
)

var (
	ErrInvalid   = errors.New("invalid input")
	ErrNotFound  = errors.New("resource not found")
	ErrForbidden = errors.New("permission denied")
)

// Conflict carries a fixed code and message that are safe to return.
type Conflict struct{ Code, Message string }

func (c *Conflict) Error() string { return c.Code }

// Denied is a refusal with a fixed code and message that are safe to return. It counts as ErrForbidden.
type Denied struct{ Code, Message string }

func (d *Denied) Error() string { return d.Code }
func (d *Denied) Unwrap() error { return ErrForbidden }

// Provider classifies a GitHub failure without carrying provider text.
type Provider string

const (
	// ProviderNotFound, ProviderDenied, ProviderRejected and ProviderRateLimited mean GitHub refused the request.
	ProviderNotFound    Provider = "not_found"
	ProviderDenied      Provider = "denied"
	ProviderRejected    Provider = "rejected"
	ProviderRateLimited Provider = "rate_limited"
	// ProviderBlocked and ProviderStale mean GitHub refused a merge: a rule prevents it, or the head has moved.
	ProviderBlocked Provider = "blocked"
	ProviderStale   Provider = "stale"
	// ProviderDiscoveryDenied is returned when GitHub refuses to list the user's App installations.
	ProviderDiscoveryDenied Provider = "discovery_denied"
	// ProviderUnavailable leaves the outcome of a mutation unknown.
	ProviderUnavailable Provider = "unavailable"
)

func (p Provider) Error() string    { return "GitHub request failed: " + string(p) }
func (p Provider) SafeCode() string { return "github_" + string(p) }

// Refused reports whether GitHub definitely did not apply the request.
func Refused(err error) bool {
	return NoAccess(err) || errors.Is(err, ProviderRejected) || errors.Is(err, ProviderBlocked) || errors.Is(err, ProviderStale) || errors.Is(err, ProviderRateLimited) || errors.Is(err, auth.ErrGitHubAuthorization)
}

// NoAccess reports whether GitHub hides or denies the resource to the current user.
func NoAccess(err error) bool {
	return errors.Is(err, ProviderNotFound) || errors.Is(err, ProviderDenied)
}

func Write(logger *slog.Logger, w http.ResponseWriter, operation string, err error) {
	var conflict *Conflict
	var denied *Denied
	var provider Provider
	switch {
	case errors.As(err, &conflict):
		middleware.Error(w, 409, conflict.Code, conflict.Message)
	case errors.As(err, &denied):
		middleware.Error(w, 403, denied.Code, denied.Message)
	case errors.Is(err, ErrInvalid):
		middleware.Error(w, 400, "invalid_input", "Invalid request")
	case errors.Is(err, ErrNotFound):
		middleware.Error(w, 404, "not_found", "Resource not found")
	case errors.Is(err, ErrForbidden):
		middleware.Error(w, 403, "forbidden", "Permission denied")
	case errors.Is(err, auth.ErrGitHubAuthorization):
		middleware.Error(w, 401, "github_authorization_required", "Sign in with GitHub again to continue")
	case errors.Is(err, ProviderRateLimited):
		middleware.LogFailure(logger, w, operation, err)
		middleware.Error(w, 429, "rate_limited", "GitHub is limiting requests. Try again later")
	case errors.Is(err, ProviderDiscoveryDenied):
		middleware.LogFailure(logger, w, operation, err)
		middleware.Error(w, 403, "github_discovery_denied", "GitHub denied repository discovery. Sign in using the Refline GitHub App and check its installation and repository access.")
	case errors.As(err, &provider), errors.Is(err, auth.ErrProvider):
		middleware.LogFailure(logger, w, operation, err)
		middleware.Error(w, 502, "provider_failure", "GitHub is unavailable. Try again later")
	default:
		middleware.LogFailure(logger, w, operation, err)
		middleware.Error(w, 503, "service_unavailable", "Service unavailable")
	}
}
