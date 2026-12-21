package middleware

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/database/sqlc"
)

var ErrRateLimited = errors.New("request rate limit reached")

// SharedLimit accounts fixed minute windows in PostgreSQL across API instances.
type SharedLimit struct {
	queries *sqlc.Queries
}

func NewSharedLimit(pool *pgxpool.Pool) *SharedLimit {
	return &SharedLimit{queries: sqlc.New(pool)}
}

// Check reserves one request before external work. A nil limiter keeps the
// existing process-local limits available to isolated service fixtures.
func (l *SharedLimit) Check(ctx context.Context, scope string, subject uuid.UUID, max int32) error {
	if l == nil {
		return nil
	}
	if max <= 0 {
		return errors.New("invalid request rate limit")
	}
	count, err := l.queries.AcquireRequestLimit(ctx, sqlc.AcquireRequestLimitParams{Scope: scope, Subject: subject, MaxRequests: max})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrRateLimited
	}
	if err != nil {
		return err
	}
	if count == 1 {
		return l.queries.CleanupRequestLimits(ctx)
	}
	return nil
}
