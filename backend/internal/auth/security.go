package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"time"
)

const (
	SessionLifetime = 7 * 24 * time.Hour
	IdleTimeout     = 24 * time.Hour
	OAuthLifetime   = 10 * time.Minute
)

func newToken() string {
	var token [32]byte
	rand.Read(token[:])
	return base64.RawURLEncoding.EncodeToString(token[:])
}

func tokenHash(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func validToken(token string) bool {
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(token)
	return err == nil && len(decoded) == 32
}

func sessionValid(now, expiry, lastSeen time.Time, revoked bool) bool {
	return !revoked && now.Before(expiry) && now.Before(lastSeen.Add(IdleTimeout))
}

func deriveToken(key []byte, purpose, value string) string {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(purpose + ":" + value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func csrfToken(key []byte, session string) string {
	return deriveToken(key, "csrf", session)
}

func validCSRF(key []byte, session, token, origin, expectedOrigin string) bool {
	return origin == expectedOrigin && validToken(session) && hmac.Equal([]byte(token), []byte(csrfToken(key, session)))
}

func pkceVerifier(key []byte, state string) string {
	return deriveToken(key, "oauth-pkce", state)
}

func returnPath(value string) (string, error) {
	switch value {
	case "", "/", "/workspaces":
		return "/workspaces", nil
	default:
		return "", errors.New("invalid return path")
	}
}
