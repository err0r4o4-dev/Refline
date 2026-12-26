package github

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
)

// tokenFixture answers installation token requests and counts them.
func tokenFixture(t *testing.T, handler http.HandlerFunc) (*AppTokens, *rsa.PrivateKey) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	tokens := NewAppTokens(77, key)
	tokens.api = apiFixture(t, handler)
	return tokens, key
}

func TestChecksTokenIsLimitedToOneRepositoryAndReading(t *testing.T) {
	var header string
	var body map[string]any
	tokens, key := tokenFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.URL.Path != "/app/installations/11/access_tokens" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		header = r.Header.Get("Authorization")
		json.NewDecoder(r.Body).Decode(&body)
		w.WriteHeader(201)
		fmt.Fprintf(w, `{"token":"ghs_77_a.longer.format","expires_at":%q}`, time.Now().Add(time.Hour).Format(time.RFC3339))
	})
	token, err := tokens.ChecksToken(context.Background(), 11, 101)
	if err != nil || token != "ghs_77_a.longer.format" {
		t.Fatalf("token request failed: %v", err)
	}
	encoded, _ := json.Marshal(body)
	if string(encoded) != `{"permissions":{"checks":"read","statuses":"read"},"repository_ids":[101]}` {
		t.Fatalf("token scope = %s", encoded)
	}
	parts := strings.Split(strings.TrimPrefix(header, "Bearer "), ".")
	if len(parts) != 3 {
		t.Fatal("the App must authenticate with a JWT")
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || rsa.VerifyPKCS1v15(&key.PublicKey, crypto.SHA256, digest[:], signature) != nil {
		t.Fatal("the JWT signature is invalid")
	}
	var head struct{ Alg string }
	var claims struct {
		Iss      string
		Iat, Exp int64
	}
	for index, target := range []any{&head, &claims} {
		content, err := base64.RawURLEncoding.DecodeString(parts[index])
		if err != nil || json.Unmarshal(content, target) != nil {
			t.Fatal("the JWT is malformed")
		}
	}
	age := time.Now().Unix() - claims.Iat
	if head.Alg != "RS256" || claims.Iss != "77" || age < 59 || age > 65 || claims.Exp-claims.Iat > 600 || claims.Exp <= time.Now().Unix() {
		t.Fatalf("JWT = %+v %+v", head, claims)
	}
}

func TestChecksTokenIsReusedOnlyForTheSameRepository(t *testing.T) {
	calls := 0
	tokens, _ := tokenFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(201)
		fmt.Fprintf(w, `{"token":"token-%d","expires_at":%q}`, calls, time.Now().Add(time.Hour).Format(time.RFC3339))
	})
	now := time.Now()
	tokens.now = func() time.Time { return now }
	get := func(installation, repo int64) string {
		t.Helper()
		token, err := tokens.ChecksToken(context.Background(), installation, repo)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	if get(11, 101) != "token-1" || get(11, 101) != "token-1" || get(11, 102) != "token-2" || get(12, 101) != "token-3" {
		t.Fatal("a token was requested again or used for another repository")
	}
	now = now.Add(54 * time.Minute)
	if get(11, 101) != "token-1" {
		t.Fatal("a valid token was not reused")
	}
	now = now.Add(2 * time.Minute)
	if get(11, 101) != "token-4" {
		t.Fatal("a token was used in its last five minutes")
	}
	if len(tokens.cached) != 1 {
		t.Fatalf("%d tokens are kept, want only the current one", len(tokens.cached))
	}
}

func TestChecksTokenErrorsHideProviderText(t *testing.T) {
	for status, want := range map[int]error{401: auth.ErrGitHubAuthorization, 403: apperr.ProviderDenied, 404: apperr.ProviderNotFound, 500: apperr.ProviderUnavailable} {
		tokens, _ := tokenFixture(t, func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			io.WriteString(w, `{"message":"provider detail"}`)
		})
		token, err := tokens.ChecksToken(context.Background(), 11, 101)
		if token != "" || !errors.Is(err, want) || strings.Contains(err.Error(), "provider detail") || strings.Contains(err.Error(), "eyJ") {
			t.Errorf("status %d = %v", status, err)
		}
	}
	tokens, _ := tokenFixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(201)
		io.WriteString(w, `{"token":""}`)
	})
	if _, err := tokens.ChecksToken(context.Background(), 11, 101); !errors.Is(err, apperr.ProviderUnavailable) {
		t.Errorf("empty token = %v", err)
	}
}
