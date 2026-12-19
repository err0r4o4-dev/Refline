package github

import (
	"context"
	"errors"
	"net/http"
	"time"

	gh "github.com/google/go-github/v93/github"
	"golang.org/x/oauth2"
	"refline/backend/internal/auth"
)

type OAuth struct {
	config oauth2.Config
	client *http.Client
}

func NewOAuth(clientID, clientSecret, callback string) *OAuth {
	return &OAuth{
		config: oauth2.Config{ClientID: clientID, ClientSecret: clientSecret, RedirectURL: callback,
			Endpoint: oauth2.Endpoint{AuthURL: "https://github.com/login/oauth/authorize", TokenURL: "https://github.com/login/oauth/access_token", AuthStyle: oauth2.AuthStyleInParams}},
		client: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return errors.New("provider redirects are disabled") }},
	}
}

func (o *OAuth) AuthorizeURL(state, verifier string) string {
	return o.config.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier))
}

func (o *OAuth) Exchange(ctx context.Context, code, verifier string) (auth.Identity, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, o.client)
	token, err := o.config.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return auth.Identity{}, &auth.ProviderError{Stage: exchangeStage(err)}
	}
	client, err := gh.NewClient(gh.WithHTTPClient(o.client), gh.WithAuthToken(token.AccessToken))
	if err != nil {
		return auth.Identity{}, &auth.ProviderError{Stage: "identity"}
	}
	user, _, err := client.Users.Get(ctx, "")
	if err != nil || user == nil {
		return auth.Identity{}, &auth.ProviderError{Stage: "identity"}
	}
	return auth.Identity{GitHubID: user.GetID(), Username: user.GetLogin(), AvatarURL: user.GetAvatarURL(), Token: userToken(token)}, nil
}

// exchangeStage names only known GitHub error codes so provider text never reaches the logs.
func exchangeStage(err error) string {
	var failure *oauth2.RetrieveError
	if errors.As(err, &failure) {
		switch failure.ErrorCode {
		case "incorrect_client_credentials", "bad_verification_code", "redirect_uri_mismatch":
			return failure.ErrorCode
		}
	}
	return "token_exchange"
}

// Refresh exchanges a single-use refresh token for a new token pair.
func (o *OAuth) Refresh(ctx context.Context, refresh string) (auth.Token, error) {
	ctx = context.WithValue(ctx, oauth2.HTTPClient, o.client)
	token, err := o.config.TokenSource(ctx, &oauth2.Token{RefreshToken: refresh}).Token()
	if err != nil {
		var failure *oauth2.RetrieveError
		if errors.As(err, &failure) && failure.ErrorCode == "bad_refresh_token" {
			return auth.Token{}, auth.ErrGitHubAuthorization
		}
		return auth.Token{}, &auth.ProviderError{Stage: "token_refresh"}
	}
	return userToken(token), nil
}

func userToken(token *oauth2.Token) auth.Token {
	result := auth.Token{Access: token.AccessToken, AccessExpiresAt: token.Expiry, Refresh: token.RefreshToken}
	if seconds, ok := token.Extra("refresh_token_expires_in").(float64); ok && seconds > 0 {
		result.RefreshExpiresAt = time.Now().Add(time.Duration(seconds) * time.Second)
	}
	return result
}
