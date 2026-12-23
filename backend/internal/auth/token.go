package auth

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"refline/backend/internal/database/sqlc"
)

// ErrGitHubAuthorization means the stored GitHub authorization is missing, expired or revoked. Signing in again restores it.
var ErrGitHubAuthorization = errors.New("GitHub authorization required")

const (
	refreshBefore  = 5 * time.Minute
	refreshTimeout = 8 * time.Second
)

// Token is a GitHub App user access token. A zero expiry means GitHub did not set one.
type Token struct {
	Access           string
	AccessExpiresAt  time.Time
	Refresh          string
	RefreshExpiresAt time.Time
}

// TokenCipher encrypts secrets at rest and binds each ciphertext to its owner, such as a user, and kind.
type TokenCipher struct{ aead cipher.AEAD }

func NewTokenCipher(key []byte) (*TokenCipher, error) {
	if len(key) != 32 {
		return nil, errors.New("token encryption key must be 32 bytes")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &TokenCipher{aead: aead}, nil
}

func (c *TokenCipher) seal(user uuid.UUID, kind, value string) []byte {
	nonce := make([]byte, c.aead.NonceSize())
	rand.Read(nonce)
	return c.aead.Seal(nonce, nonce, []byte(value), []byte(kind+":"+user.String()))
}

func (c *TokenCipher) open(user uuid.UUID, kind string, sealed []byte) (string, error) {
	size := c.aead.NonceSize()
	if len(sealed) < size {
		return "", errors.New("invalid sealed token")
	}
	value, err := c.aead.Open(nil, sealed[:size], sealed[size:], []byte(kind+":"+user.String()))
	if err != nil {
		return "", errors.New("invalid sealed token")
	}
	return string(value), nil
}

// Seal encrypts a secret that belongs to another record. The kind must not be used for anything else.
func (c *TokenCipher) Seal(owner uuid.UUID, kind, value string) []byte { return c.seal(owner, kind, value) }

// Open decrypts what Seal returned for the same owner and kind.
func (c *TokenCipher) Open(owner uuid.UUID, kind string, sealed []byte) (string, error) {
	return c.open(owner, kind, sealed)
}

func timestamp(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: !value.IsZero()}
}

func (s *Service) saveToken(ctx context.Context, q *sqlc.Queries, user uuid.UUID, token Token) error {
	var refresh []byte
	if token.Refresh != "" {
		refresh = s.cipher.seal(user, "refresh", token.Refresh)
	}
	return q.UpsertGitHubToken(ctx, sqlc.UpsertGitHubTokenParams{
		UserID: user, AccessToken: s.cipher.seal(user, "access", token.Access), AccessExpiresAt: timestamp(token.AccessExpiresAt),
		RefreshToken: refresh, RefreshExpiresAt: timestamp(token.RefreshExpiresAt),
	})
}

func (s *Service) usableToken(row sqlc.GithubUserToken) (string, bool, error) {
	if row.AccessExpiresAt.Valid && !time.Now().Add(refreshBefore).Before(row.AccessExpiresAt.Time) {
		return "", false, nil
	}
	token, err := s.cipher.open(row.UserID, "access", row.AccessToken)
	if err != nil {
		return "", false, ErrGitHubAuthorization
	}
	return token, true, nil
}

// GitHubToken returns a current user access token, refreshing it when it is about to expire.
func (s *Service) GitHubToken(ctx context.Context, user uuid.UUID) (string, error) {
	row, err := s.queries.GetGitHubToken(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrGitHubAuthorization
	}
	if err != nil {
		return "", err
	}
	if token, ok, err := s.usableToken(row); ok || err != nil {
		return token, err
	}
	unlock, err := s.refreshes.Lock(ctx, user)
	if err != nil {
		return "", err
	}
	defer unlock()
	return s.refreshToken(ctx, user)
}

// refreshToken holds the row lock during the provider call because GitHub invalidates a refresh token on first use.
// It ignores client cancellation so that a rotated token is always saved.
func (s *Service) refreshToken(ctx context.Context, user uuid.UUID) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), refreshTimeout)
	defer cancel()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.queries.WithTx(tx)
	row, err := q.LockGitHubToken(ctx, user)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrGitHubAuthorization
	}
	if err != nil {
		return "", err
	}
	if token, ok, err := s.usableToken(row); ok || err != nil {
		return token, err
	}
	if len(row.RefreshToken) == 0 || (row.RefreshExpiresAt.Valid && !time.Now().Before(row.RefreshExpiresAt.Time)) {
		return "", ErrGitHubAuthorization
	}
	refresh, err := s.cipher.open(user, "refresh", row.RefreshToken)
	if err != nil {
		return "", ErrGitHubAuthorization
	}
	providerCtx, stop := context.WithTimeout(ctx, refreshTimeout-2*time.Second)
	defer stop()
	token, err := s.provider.Refresh(providerCtx, refresh)
	if errors.Is(err, ErrGitHubAuthorization) {
		if err := q.DeleteGitHubToken(ctx, user); err != nil {
			return "", err
		}
		if err := tx.Commit(ctx); err != nil {
			return "", err
		}
		return "", ErrGitHubAuthorization
	}
	if err != nil {
		return "", err
	}
	if err := s.saveToken(ctx, q, user, token); err != nil {
		return "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", err
	}
	return token.Access, nil
}
