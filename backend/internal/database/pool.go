package database

import (
	"context"
	"errors"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Open creates a bounded pool. Readiness performs a separate database check.
func Open(ctx context.Context, databaseURL string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	parsed, err := url.Parse(databaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	if !parsed.Query().Has("pool_max_conns") {
		config.MaxConns = 10
	}
	if config.MaxConns < 1 || config.MaxConns > 10 {
		return nil, errors.New("invalid database pool limit")
	}
	config.MinConns = 0
	config.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, errors.New("unable to initialize database pool")
	}
	return pool, nil
}
