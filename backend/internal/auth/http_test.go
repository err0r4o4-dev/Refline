package auth

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLoginFailureLocation(t *testing.T) {
	for _, test := range []struct {
		err  error
		want string
	}{
		{ErrInvalidInput, "/login?error=oauth_expired"},
		{ErrUnauthenticated, "/login?error=oauth_expired"},
		{ErrProvider, "/login?error=oauth_failed"},
		{errors.New("private database detail"), "/login?error=oauth_failed"},
	} {
		if got := loginFailureLocation(test.err); got != test.want {
			t.Errorf("failure location = %q, want %q", got, test.want)
		}
	}
}

func TestCallbackFailuresRedirectToLogin(t *testing.T) {
	handler := NewHandler(NewService(nil, nil, make([]byte, 32), "http://localhost:3100", nil), false, slog.New(slog.NewTextHandler(io.Discard, nil)))
	call := func(query string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.callback(w, httptest.NewRequest("GET", "/api/v1/auth/github/callback"+query, nil))
		return w
	}
	for _, query := range []string{"", "?state=invalid", "?code=fixture&state=invalid", "?error=access_denied&state=invalid"} {
		w := call(query)
		if w.Code != http.StatusFound || w.Header().Get("Location") != "/login?error=oauth_expired" || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Errorf("callback %q = %d %q", query, w.Code, w.Header().Get("Location"))
		}
		for _, cookie := range w.Result().Cookies() {
			if cookie.Name == "refline_session" {
				t.Errorf("callback %q changed the session cookie", query)
			}
		}
	}
	// Invalid callbacks must never exhaust a limit shared with real users.
	for range 500 {
		if w := call("?code=fixture"); w.Header().Get("Location") != "/login?error=oauth_expired" || len(w.Result().Cookies()) != 0 {
			t.Fatal("invalid callback affected other sign-ins")
		}
	}
}

func TestSecureCookies(t *testing.T) {
	for _, test := range []struct {
		secure bool
		name   string
	}{{true, "__Host-refline_session"}, {false, "refline_session"}} {
		handler := &Handler{secure: test.secure}
		w := httptest.NewRecorder()
		handler.setCookie(w, "session", "fixture", SessionLifetime)
		cookie := w.Result().Cookies()[0]
		if cookie.Name != test.name || cookie.Secure != test.secure || !cookie.HttpOnly || cookie.Path != "/" || cookie.Domain != "" || cookie.SameSite != http.SameSiteLaxMode {
			t.Errorf("secure=%t produced invalid attributes for %s", test.secure, cookie.Name)
		}
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(cookie)
		if handler.cookie(r, "session") != "fixture" {
			t.Errorf("secure=%t cookie was not read back", test.secure)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(&http.Cookie{Name: "refline_session", Value: "fixture"})
	if (&Handler{secure: true}).cookie(r, "session") != "" {
		t.Error("HTTPS mode must ignore the unprefixed cookie")
	}
}

func TestLoginStartFailuresRedirectToLogin(t *testing.T) {
	handler := NewHandler(NewService(nil, nil, make([]byte, 32), "http://localhost:3100", nil), false, slog.New(slog.NewTextHandler(io.Discard, nil)))
	check := func(query, want string) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.begin(w, httptest.NewRequest("GET", "/api/v1/auth/github"+query, nil))
		if w.Code != http.StatusFound || w.Header().Get("Location") != want || w.Header().Get("Cache-Control") != "private, no-store" || len(w.Result().Cookies()) != 0 {
			t.Errorf("login start %q = %d %q, want %q without cookies", query, w.Code, w.Header().Get("Location"), want)
		}
	}
	check("?return_to=https://attacker.invalid", "/login?error=oauth_expired")
	for handler.beginLimit.allow() {
	}
	check("", "/login?error=oauth_failed")
}
