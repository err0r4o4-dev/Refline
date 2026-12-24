package auth

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"refline/backend/internal/middleware"
)

const (
	loginDenied  = "/login?error=oauth_denied"
	loginExpired = "/login?error=oauth_expired"
	loginFailed  = "/login?error=oauth_failed"
)

const (
	requestTimeout = 5 * time.Second
	// The callback includes the provider exchange and must end before the proxy gives up at 12 seconds.
	callbackTimeout = 11 * time.Second
)

type profileKey struct{}

type Handler struct {
	service       *Service
	secure        bool
	logger        *slog.Logger
	beginLimit    attemptLimit
	sharedLimit   *middleware.SharedLimit
	loginProxyKey []byte
}

// A process-local limit bounds stored OAuth states, and therefore provider exchanges, because each
// exchange consumes one state. All clients share it until a trusted client address is available.
type attemptLimit struct {
	mutex  sync.Mutex
	window time.Time
	count  int
}

func (l *attemptLimit) allow() bool {
	l.mutex.Lock()
	defer l.mutex.Unlock()
	now := time.Now()
	if now.Sub(l.window) >= time.Minute {
		l.window = now
		l.count = 0
	}
	if l.count >= 120 {
		return false
	}
	l.count++
	return true
}

func NewHandler(service *Service, secure bool, logger *slog.Logger) *Handler {
	return &Handler{service: service, secure: secure, logger: logger}
}

func (h *Handler) WithSharedLimit(limit *middleware.SharedLimit) *Handler {
	h.sharedLimit = limit
	return h
}

func (h *Handler) WithLoginProxyKey(key []byte) *Handler {
	h.loginProxyKey = key
	return h
}

func (h *Handler) Register(r chi.Router) {
	r.With(middleware.Timeout(requestTimeout)).Get("/api/v1/auth/github", h.begin)
	r.With(middleware.Timeout(callbackTimeout)).Get("/api/v1/auth/github/callback", h.callback)
	reads, writes := &middleware.UserLimit{Max: 120}, &middleware.UserLimit{Max: 30}
	r.Group(func(protected chi.Router) {
		protected.Use(middleware.Timeout(requestTimeout), middleware.CountUser(reads, writes), h.Require)
		protected.Get("/api/v1/me", h.me)
		protected.Patch("/api/v1/me", h.updateMe)
	})
	// A separate counter, so that a user over the profile limits can still sign out.
	signOuts := &middleware.UserLimit{Max: 30}
	r.With(middleware.Timeout(requestTimeout), middleware.CountUser(signOuts, signOuts), h.Require).Post("/api/v1/auth/logout", h.logout)
}

func ProfileFromContext(ctx context.Context) Profile { return ctx.Value(profileKey{}).(Profile) }

func (h *Handler) cookieName(name string) string {
	if h.secure {
		return "__Host-refline_" + name
	}
	return "refline_" + name
}

func (h *Handler) cookie(r *http.Request, name string) string {
	cookie, err := r.Cookie(h.cookieName(name))
	if err != nil {
		return ""
	}
	return cookie.Value
}

func (h *Handler) setCookie(w http.ResponseWriter, name, value string, lifetime time.Duration) {
	maxAge := int(lifetime.Seconds())
	if value == "" {
		maxAge = -1
	}
	http.SetCookie(w, &http.Cookie{Name: h.cookieName(name), Value: value, Path: "/", HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteLaxMode, MaxAge: maxAge})
}

func (h *Handler) Require(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		token := h.cookie(r, "session")
		profile, err := h.service.Authenticate(r.Context(), token)
		if err != nil {
			h.authError(w, err)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions && !h.service.CheckCSRF(token, r.Header.Get("X-CSRF-Token"), r.Header.Get("Origin")) {
			middleware.Error(w, 403, "forbidden", "Invalid request origin or CSRF token")
			return
		}
		if !middleware.AllowUser(w, r, profile.User.ID) {
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), profileKey{}, profile)))
	})
}

func (h *Handler) begin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	if len(h.loginProxyKey) > 0 {
		subject, valid := verifyLoginClient(r.Header, h.loginProxyKey, time.Now())
		if !valid || h.sharedLimit == nil {
			http.Redirect(w, r, loginFailed, http.StatusFound)
			return
		}
		if err := h.sharedLimit.Check(r.Context(), "oauth_start", subject, 10); err != nil {
			if errors.Is(err, middleware.ErrRateLimited) {
				http.Redirect(w, r, loginFailed, http.StatusFound)
			} else {
				h.loginFailure(w, r, "oauth_start_limit", err)
			}
			return
		}
	} else if !h.beginLimit.allow() {
		http.Redirect(w, r, loginFailed, http.StatusFound)
		return
	}
	location, token, err := h.service.Begin(r.Context(), r.URL.Query().Get("return_to"))
	if err != nil {
		h.loginFailure(w, r, "oauth_start", err)
		return
	}
	h.setCookie(w, "oauth", token, OAuthLifetime)
	http.Redirect(w, r, location, http.StatusFound)
}

func (h *Handler) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	params := r.URL.Query()
	if params.Get("error") != "" {
		if _, err := h.service.consumeState(r.Context(), params.Get("state"), h.cookie(r, "oauth")); err != nil {
			h.loginFailure(w, r, "oauth_callback", err)
			return
		}
		h.setCookie(w, "oauth", "", 0)
		http.Redirect(w, r, loginDenied, http.StatusFound)
		return
	}
	path, token, err := h.service.Complete(r.Context(), params.Get("state"), h.cookie(r, "oauth"), params.Get("code"), h.cookie(r, "session"))
	if err == nil || errors.Is(err, ErrProvider) {
		// Otherwise no state was consumed, and the cookie may belong to a newer sign-in.
		h.setCookie(w, "oauth", "", 0)
	}
	if err != nil {
		h.loginFailure(w, r, "oauth_callback", err)
		return
	}
	h.setCookie(w, "session", token, SessionLifetime)
	http.Redirect(w, r, path, http.StatusFound)
}

func (h *Handler) loginFailure(w http.ResponseWriter, r *http.Request, operation string, err error) {
	location := loginFailureLocation(err)
	if location == loginFailed {
		middleware.LogFailure(h.logger, w, operation, err)
	}
	http.Redirect(w, r, location, http.StatusFound)
}

// loginFailureLocation exposes only fixed codes because both OAuth endpoints are browser navigations.
func loginFailureLocation(err error) string {
	if errors.Is(err, ErrInvalidInput) || errors.Is(err, ErrUnauthenticated) {
		return loginExpired
	}
	return loginFailed
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	middleware.JSON(w, 200, ProfileFromContext(r.Context()))
}

func (h *Handler) updateMe(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Theme string `json:"theme"`
	}
	if middleware.DecodeJSON(w, r, &input) != nil {
		h.authError(w, ErrInvalidInput)
		return
	}
	profile, err := h.service.UpdateTheme(r.Context(), ProfileFromContext(r.Context()), input.Theme)
	if err != nil {
		h.authError(w, err)
		return
	}
	middleware.JSON(w, 200, profile)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Logout(r.Context(), h.cookie(r, "session")); err != nil {
		h.authError(w, err)
		return
	}
	h.setCookie(w, "session", "", 0)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) authError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		middleware.Error(w, 401, "authentication_required", "Authentication required")
	case errors.Is(err, ErrInvalidInput):
		middleware.Error(w, 400, "invalid_input", "Invalid authentication request")
	default:
		middleware.LogFailure(h.logger, w, "auth", err)
		middleware.Error(w, 503, "service_unavailable", "Authentication service unavailable")
	}
}
