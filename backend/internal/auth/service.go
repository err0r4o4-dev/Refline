package auth

import (
	"context"
	"errors"
	"net/url"
	"strconv"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/keylock"
)

var (
	ErrUnauthenticated = errors.New("authentication required")
	ErrInvalidInput    = errors.New("invalid authentication input")
	ErrProvider        = errors.New("authentication provider unavailable")
)

// ProviderError identifies the failed provider step without carrying provider text.
type ProviderError struct{ Stage string }

func (e *ProviderError) Error() string        { return ErrProvider.Error() + ": " + e.Stage }
func (e *ProviderError) Is(target error) bool { return target == ErrProvider }
func (e *ProviderError) SafeCode() string     { return "provider_" + e.Stage }

type Identity struct {
	GitHubID  int64
	Username  string
	AvatarURL string
	Token     Token
}

type OAuthProvider interface {
	AuthorizeURL(state, verifier string) string
	Exchange(context.Context, string, string) (Identity, error)
	// Refresh returns ErrGitHubAuthorization when GitHub no longer accepts the refresh token.
	Refresh(context.Context, string) (Token, error)
}

type User struct {
	ID        uuid.UUID `json:"id"`
	GitHubID  string    `json:"github_id"`
	Username  string    `json:"username"`
	AvatarURL *string   `json:"avatar_url"`
}

type Profile struct {
	User      User   `json:"user"`
	CSRFToken string `json:"csrf_token"`
	Theme     string `json:"theme"`
}

type Service struct {
	pool      *pgxpool.Pool
	queries   *sqlc.Queries
	provider  OAuthProvider
	secret    []byte
	origin    string
	cipher    *TokenCipher
	refreshes keylock.Lock // one renewal per user at a time, so waiting requests hold no connection
}

func NewService(pool *pgxpool.Pool, provider OAuthProvider, secret []byte, origin string, cipher *TokenCipher) *Service {
	return &Service{pool: pool, queries: sqlc.New(pool), provider: provider, secret: secret, origin: origin, cipher: cipher}
}

func (s *Service) Begin(ctx context.Context, destination string) (location, browserToken string, err error) {
	path, err := returnPath(destination)
	if err != nil {
		return "", "", ErrInvalidInput
	}
	state, browserToken := newToken(), newToken()
	if err := s.queries.DeleteExpiredOAuthStates(ctx); err != nil {
		return "", "", err
	}
	if err := s.queries.DeleteStaleSessions(ctx); err != nil {
		return "", "", err
	}
	if err := s.queries.DeleteUnusedGitHubTokens(ctx); err != nil {
		return "", "", err
	}
	err = s.queries.InsertOAuthState(ctx, sqlc.InsertOAuthStateParams{
		StateHash: tokenHash(state), BrowserHash: tokenHash(browserToken), ReturnPath: path, ExpiresAt: time.Now().UTC().Add(OAuthLifetime),
	})
	if err != nil {
		return "", "", err
	}
	return s.provider.AuthorizeURL(state, pkceVerifier(s.secret, state)), browserToken, nil
}

func (s *Service) Complete(ctx context.Context, state, browserToken, code, previousSession string) (string, string, error) {
	if len(code) == 0 || len(code) > 2048 {
		return "", "", ErrInvalidInput
	}
	path, err := s.consumeState(ctx, state, browserToken)
	if err != nil {
		return "", "", err
	}
	providerCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	identity, err := s.provider.Exchange(providerCtx, code, pkceVerifier(s.secret, state))
	if err != nil {
		if errors.Is(err, ErrProvider) {
			return "", "", err
		}
		return "", "", &ProviderError{Stage: "exchange"}
	}
	if identity.GitHubID <= 0 || identity.Username == "" || !utf8.ValidString(identity.Username) || utf8.RuneCountInString(identity.Username) > 100 {
		return "", "", &ProviderError{Stage: "invalid_identity"}
	}
	if identity.Token.Access == "" {
		return "", "", &ProviderError{Stage: "invalid_token"}
	}
	userID, err := uuid.NewV7()
	if err != nil {
		return "", "", err
	}
	sessionID, err := uuid.NewV7()
	if err != nil {
		return "", "", err
	}
	session := newToken()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	user, err := q.UpsertUser(ctx, sqlc.UpsertUserParams{ID: userID, GithubID: identity.GitHubID, Username: identity.Username, AvatarUrl: safeAvatar(identity.AvatarURL)})
	if err != nil {
		return "", "", err
	}
	if err := q.MarkUserSignedIn(ctx, user.ID); err != nil {
		return "", "", err
	}
	if err := s.saveToken(ctx, q, user.ID, identity.Token); err != nil {
		return "", "", err
	}
	if validToken(previousSession) {
		if err := q.RevokeSession(ctx, tokenHash(previousSession)); err != nil {
			return "", "", err
		}
	}
	now := time.Now().UTC()
	err = q.InsertSession(ctx, sqlc.InsertSessionParams{ID: sessionID, UserID: user.ID, TokenHash: tokenHash(session), CreatedAt: now, ExpiresAt: now.Add(SessionLifetime)})
	if err != nil {
		return "", "", err
	}
	if err := tx.Commit(ctx); err != nil {
		return "", "", err
	}
	return path, session, nil
}

func (s *Service) consumeState(ctx context.Context, state, browserToken string) (string, error) {
	if !validToken(state) || !validToken(browserToken) {
		return "", ErrInvalidInput
	}
	path, err := s.queries.ConsumeOAuthState(ctx, sqlc.ConsumeOAuthStateParams{StateHash: tokenHash(state), BrowserHash: tokenHash(browserToken)})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrUnauthenticated
	}
	return path, err
}

func (s *Service) Authenticate(ctx context.Context, token string) (Profile, error) {
	if !validToken(token) {
		return Profile{}, ErrUnauthenticated
	}
	row, err := s.queries.TouchSession(ctx, tokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return Profile{}, ErrUnauthenticated
	}
	if err != nil {
		return Profile{}, err
	}
	if !sessionValid(time.Now().UTC(), row.ExpiresAt, row.LastSeenAt, false) {
		return Profile{}, ErrUnauthenticated
	}
	return Profile{User: NewUser(row.ID, row.GithubID, row.Username, row.AvatarUrl), CSRFToken: csrfToken(s.secret, token), Theme: row.Theme}, nil
}

func (s *Service) CheckCSRF(token, csrf, origin string) bool {
	return validCSRF(s.secret, token, csrf, origin, s.origin)
}

func (s *Service) Logout(ctx context.Context, token string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := s.queries.WithTx(tx)
	// A sign-in also locks the user row, so its new token cannot be deleted by a concurrent sign-out.
	user, err := q.LockSessionUser(ctx, tokenHash(token))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := q.RevokeSession(ctx, tokenHash(token)); err != nil {
		return err
	}
	if err := q.DeleteUnusedGitHubToken(ctx, user); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) UpdateTheme(ctx context.Context, profile Profile, theme string) (Profile, error) {
	if theme != "system" && theme != "light" && theme != "dark" {
		return Profile{}, ErrInvalidInput
	}
	row, err := s.queries.UpdateUserTheme(ctx, sqlc.UpdateUserThemeParams{ID: profile.User.ID, Theme: theme})
	if err != nil {
		return Profile{}, err
	}
	profile.User = NewUser(row.ID, row.GithubID, row.Username, row.AvatarUrl)
	profile.Theme = row.Theme
	return profile, nil
}

// NewUser maps a stored user to its contract representation.
func NewUser(id uuid.UUID, githubID int64, username string, avatar pgtype.Text) User {
	var avatarURL *string
	if avatar.Valid {
		avatarURL = &avatar.String
	}
	return User{ID: id, GitHubID: strconv.FormatInt(githubID, 10), Username: username, AvatarURL: avatarURL}
}

func safeAvatar(value string) pgtype.Text {
	parsed, err := url.Parse(value)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || len(value) > 2048 {
		return pgtype.Text{}
	}
	return pgtype.Text{String: value, Valid: true}
}
