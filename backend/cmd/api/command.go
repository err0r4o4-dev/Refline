package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"refline/backend/internal/auth"
	"refline/backend/internal/config"
	"refline/backend/internal/database"
	"refline/backend/internal/database/sqlc"
)

const (
	migrateUp     = "migrate up"
	checkTokenKey = "check token-key"
)

// errCheckFailed ends the process with an error after the check has already printed its result.
var errCheckFailed = errors.New("check failed")

// parseCommand returns an empty command when the API server must start.
func parseCommand(args []string) (string, error) {
	if len(args) == 0 {
		return "", nil
	}
	if len(args) == 2 {
		if command := strings.Join(args, " "); command == migrateUp || command == checkTokenKey {
			return command, nil
		}
	}
	return "", fmt.Errorf("supported commands: %s, %s", migrateUp, checkTokenKey)
}

func runCommand(ctx context.Context, command string, cfg config.Config) error {
	if command == migrateUp {
		ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
		defer cancel()
		dsn, err := cfg.MigrationDSN()
		if err != nil {
			return err
		}
		return database.MigrateUp(ctx, dsn)
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	appConfig, err := config.LoadGitHubApp(os.LookupEnv)
	if err != nil {
		return err
	}
	cipher, err := auth.NewTokenCipher(appConfig.TokenKey)
	if err != nil {
		return err
	}
	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	return reportTokenKey(ctx, sqlc.New(pool), cipher, os.Stdout)
}

type tokenSampler interface {
	SampleGitHubToken(context.Context) (sqlc.GithubUserToken, error)
}

func reportTokenKey(ctx context.Context, tokens tokenSampler, cipher *auth.TokenCipher, out io.Writer) error {
	row, err := tokens.SampleGitHubToken(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		fmt.Fprintln(out, "token key: no stored token to check")
		return errCheckFailed
	}
	if err != nil {
		return err
	}
	if auth.CheckTokenKey(row, cipher) != nil {
		fmt.Fprintln(out, "token key: mismatch")
		return errCheckFailed
	}
	fmt.Fprintln(out, "token key: ok")
	return nil
}
