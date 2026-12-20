package auth

import (
	"testing"
	"time"
)

func TestSessionExpiration(t *testing.T) {
	created := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	for _, test := range []struct {
		name    string
		now     time.Time
		seen    time.Time
		revoked bool
		valid   bool
	}{
		{"active", created.Add(time.Hour), created, false, true},
		{"idle boundary", created.Add(24 * time.Hour), created, false, false},
		{"absolute boundary", created.Add(7 * 24 * time.Hour), created.Add(6*24*time.Hour + time.Hour), false, false},
		{"recent activity", created.Add(6*24*time.Hour + time.Hour), created.Add(6 * 24 * time.Hour), false, true},
		{"revoked", created.Add(time.Hour), created, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := sessionValid(test.now, created.Add(7*24*time.Hour), test.seen, test.revoked); got != test.valid {
				t.Fatalf("session validity = %t, want %t", got, test.valid)
			}
		})
	}
}

func TestCSRFTokenBoundToSessionAndOrigin(t *testing.T) {
	key := make([]byte, 32)
	first, second := newToken(), newToken()
	if first == second || len(first) != 43 || len(second) != 43 {
		t.Fatal("random session tokens must be distinct and 256-bit")
	}
	csrf := csrfToken(key, first)
	if !validCSRF(key, first, csrf, "http://localhost:3100", "http://localhost:3100") {
		t.Fatal("correct session token and origin must pass")
	}
	for _, test := range []struct{ session, token, origin string }{
		{second, csrf, "http://localhost:3100"},
		{first, "", "http://localhost:3100"},
		{first, csrf, "https://attacker.invalid"},
		{first, csrf, ""},
	} {
		if validCSRF(key, test.session, test.token, test.origin, "http://localhost:3100") {
			t.Fatal("invalid CSRF request was accepted")
		}
	}
}

func TestReturnPathAllowlist(t *testing.T) {
	for _, value := range []string{"", "/", "/workspaces"} {
		if _, err := returnPath(value); err != nil {
			t.Errorf("valid return path rejected: %q", value)
		}
	}
	for _, value := range []string{"//attacker.invalid", "https://attacker.invalid", "/\\attacker.invalid", "/%2f%2fattacker.invalid", "/api/v1/auth/logout", "/workspaces?next=https://attacker.invalid"} {
		if _, err := returnPath(value); err == nil {
			t.Errorf("unsafe return path accepted: %q", value)
		}
	}
}

func TestOAuthPKCEIsBoundToState(t *testing.T) {
	key := make([]byte, 32)
	state := newToken()
	verifier := pkceVerifier(key, state)
	if len(verifier) != 43 {
		t.Fatal("PKCE requires a 43-character verifier")
	}
	if verifier != pkceVerifier(key, state) || verifier == pkceVerifier(key, newToken()) {
		t.Fatal("PKCE verifier must be bound to the one-time login state")
	}
}
