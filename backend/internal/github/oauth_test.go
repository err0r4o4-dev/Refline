package github

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"golang.org/x/oauth2"
	"refline/backend/internal/auth"
)

// localTransport sends provider traffic to a local fixture so tests never reach GitHub.
type localTransport struct{ target *url.URL }

func (l localTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	clone := r.Clone(r.Context())
	clone.URL.Scheme, clone.URL.Host = l.target.Scheme, l.target.Host
	return http.DefaultTransport.RoundTrip(clone)
}

func fixture(t *testing.T, handler http.HandlerFunc) *OAuth {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	provider := NewOAuth("fixture-client", "fixture-secret", "http://localhost:3100/api/v1/auth/github/callback")
	provider.client.Transport = localTransport{target}
	return provider
}

func TestAuthorizeURLUsesS256Challenge(t *testing.T) {
	verifier := oauth2.GenerateVerifier()
	location, err := url.Parse(NewOAuth("fixture-client", "fixture-secret", "http://localhost:3100/callback").AuthorizeURL("fixture-state", verifier))
	if err != nil {
		t.Fatal(err)
	}
	query := location.Query()
	if query.Get("code_challenge") != oauth2.S256ChallengeFromVerifier(verifier) || query.Get("code_challenge_method") != "S256" || query.Get("state") != "fixture-state" {
		t.Fatal("authorization URL must carry the state and the S256 challenge")
	}
	if strings.Contains(location.String(), verifier) || strings.Contains(location.String(), "fixture-secret") {
		t.Fatal("authorization URL leaked the verifier or client secret")
	}
}

func TestExchangeSendsVerifierAndKeepsUsersSeparate(t *testing.T) {
	provider := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/login/oauth/access_token":
			if r.FormValue("code_verifier") != "verifier-"+r.FormValue("code") {
				t.Error("token exchange must send the matching PKCE verifier")
			}
			w.Write([]byte(`{"access_token":"token-` + r.FormValue("code") + `","token_type":"bearer"}`))
		case "/user":
			switch r.Header.Get("Authorization") {
			case "Bearer token-one":
				w.Write([]byte(`{"id":1,"login":"one"}`))
			case "Bearer token-two":
				w.Write([]byte(`{"id":2,"login":"two"}`))
			default:
				w.WriteHeader(http.StatusUnauthorized)
			}
		}
	})
	for _, want := range []auth.Identity{{GitHubID: 1, Username: "one"}, {GitHubID: 2, Username: "two"}, {GitHubID: 1, Username: "one"}} {
		got, err := provider.Exchange(context.Background(), want.Username, "verifier-"+want.Username)
		if token := got.Token.Access; err != nil || token != "token-"+want.Username || got.GitHubID != want.GitHubID || got.Username != want.Username {
			t.Fatalf("identity = %+v, %v; want %+v", got, err, want)
		}
	}
}

func TestExchangeReportsSafeFailureStage(t *testing.T) {
	for _, test := range []struct {
		name, tokenBody, want string
		userStatus            int
	}{
		{"wrong secret", `{"error":"incorrect_client_credentials","error_description":"private-detail"}`, "provider_incorrect_client_credentials", 200},
		{"unknown error", `{"error":"private-detail"}`, "provider_token_exchange", 200},
		{"identity unavailable", `{"access_token":"fixture","token_type":"bearer"}`, "provider_identity", 500},
	} {
		t.Run(test.name, func(t *testing.T) {
			provider := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				if r.URL.Path == "/user" {
					w.WriteHeader(test.userStatus)
					w.Write([]byte(`{"message":"private-detail"}`))
					return
				}
				w.Write([]byte(test.tokenBody))
			})
			_, err := provider.Exchange(context.Background(), "fixture", "verifier")
			var failure *auth.ProviderError
			if !errors.Is(err, auth.ErrProvider) || !errors.As(err, &failure) || failure.SafeCode() != test.want {
				t.Fatalf("failure = %v, want %s", err, test.want)
			}
			if strings.Contains(err.Error(), "private-detail") {
				t.Fatal("provider detail leaked into the error")
			}
		})
	}
}

func TestTokenExpiryAndRefresh(t *testing.T) {
	provider := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/user" {
			w.Write([]byte(`{"id":1,"login":"one"}`))
			return
		}
		if r.FormValue("grant_type") == "refresh_token" {
			if r.FormValue("client_secret") != "fixture-secret" {
				t.Error("refresh must authenticate the App")
			}
			switch r.FormValue("refresh_token") {
			case "used":
				w.Write([]byte(`{"error":"bad_refresh_token"}`))
				return
			case "outage":
				w.WriteHeader(http.StatusBadGateway)
				return
			}
		}
		w.Write([]byte(`{"access_token":"a","token_type":"bearer","expires_in":28800,"refresh_token":"r","refresh_token_expires_in":15897600}`))
	})
	ctx := context.Background()
	identity, err := provider.Exchange(ctx, "code", "verifier")
	if err != nil {
		t.Fatal(err)
	}
	refreshed, err := provider.Refresh(ctx, "current")
	if err != nil {
		t.Fatal(err)
	}
	for _, token := range []auth.Token{identity.Token, refreshed} {
		if token.Access != "a" || token.Refresh != "r" || time.Until(token.AccessExpiresAt) < 7*time.Hour || time.Until(token.RefreshExpiresAt) < 180*24*time.Hour {
			t.Fatal("token lifetimes were not kept")
		}
	}
	if _, err := provider.Refresh(ctx, "used"); !errors.Is(err, auth.ErrGitHubAuthorization) {
		t.Fatalf("rejected refresh = %v", err)
	}
	if _, err := provider.Refresh(ctx, "outage"); !errors.Is(err, auth.ErrProvider) || errors.Is(err, auth.ErrGitHubAuthorization) {
		t.Fatalf("refresh outage = %v", err)
	}
}
