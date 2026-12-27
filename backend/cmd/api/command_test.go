package main

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
)

func TestParseCommand(t *testing.T) {
	for want, args := range map[string][]string{"": nil, migrateUp: {"migrate", "up"}, checkTokenKey: {"check", "token-key"}} {
		if got, err := parseCommand(args); err != nil || got != want {
			t.Errorf("parseCommand(%q) = %q, %v", args, got, err)
		}
	}
	for _, args := range [][]string{{"migrate"}, {"migrate", "down"}, {"check"}, {"check", "token-key", "extra"}, {"migrate up"}, {""}} {
		if _, err := parseCommand(args); err == nil || !strings.Contains(err.Error(), "migrate up") || !strings.Contains(err.Error(), "check token-key") {
			t.Errorf("parseCommand(%q) must refuse and list both commands, got %v", args, err)
		}
	}
}

type tokenSample struct {
	row sqlc.GithubUserToken
	err error
}

func (s tokenSample) SampleGitHubToken(context.Context) (sqlc.GithubUserToken, error) {
	return s.row, s.err
}

func TestReportTokenKey(t *testing.T) {
	key, err := auth.NewTokenCipher(bytes.Repeat([]byte{1}, 32))
	if err != nil {
		t.Fatal(err)
	}
	other, err := auth.NewTokenCipher(bytes.Repeat([]byte{2}, 32))
	if err != nil {
		t.Fatal(err)
	}
	user := uuid.Must(uuid.NewV7())
	stored := tokenSample{row: sqlc.GithubUserToken{UserID: user, AccessToken: key.Seal(user, "access", "fixture-access-token")}}
	unavailable := errors.New("database unavailable")
	for _, tc := range []struct {
		name   string
		sample tokenSample
		cipher *auth.TokenCipher
		output string
		err    error
	}{
		{"match", stored, key, "token key: ok\n", nil},
		{"mismatch", stored, other, "token key: mismatch\n", errCheckFailed},
		{"no token", tokenSample{err: pgx.ErrNoRows}, key, "token key: no stored token to check\n", errCheckFailed},
		{"database error", tokenSample{err: unavailable}, key, "", unavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var output bytes.Buffer
			err := reportTokenKey(context.Background(), tc.sample, tc.cipher, &output)
			if output.String() != tc.output || !errors.Is(err, tc.err) {
				t.Fatalf("output %q, error %v", output.String(), err)
			}
		})
	}
}
