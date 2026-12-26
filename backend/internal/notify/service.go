package notify

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/middleware"
	"refline/backend/internal/workspace"
)

// urlKind separates these ciphertexts from the tokens that use the same key.
const urlKind = "notification_url"

var events = []string{"merged", "conflict", "ci_failed"}

// Service manages the notification channels of a workspace and delivers to them.
type Service struct {
	pool        *pgxpool.Pool
	q           *sqlc.Queries
	cipher      *auth.TokenCipher
	sender      *Sender
	logger      *slog.Logger
	sharedLimit *middleware.SharedLimit
	cleaned     atomic.Int64 // Time of the last cleanup by this instance.
}

func NewService(pool *pgxpool.Pool, cipher *auth.TokenCipher, sender *Sender, logger *slog.Logger) *Service {
	return &Service{pool: pool, q: sqlc.New(pool), cipher: cipher, sender: sender, logger: logger}
}

func (s *Service) WithSharedLimit(limit *middleware.SharedLimit) *Service {
	s.sharedLimit = limit
	return s
}

// Channel never contains the URL.
type Channel struct {
	Provider       string    `json:"provider"`
	Events         []string  `json:"events"`
	Enabled        bool      `json:"enabled"`
	DisabledReason *string   `json:"disabled_reason"`
	URLSavedAt     time.Time `json:"url_saved_at"`
}

type SaveInput struct {
	URL     *string // Nil keeps the saved URL.
	Events  []string
	Enabled bool
}

type TestResult struct {
	// Result is sent, failed or disabled.
	Result  string  `json:"result"`
	Channel Channel `json:"channel"`
}

func view(row sqlc.NotificationChannel) Channel {
	item := Channel{Provider: row.Provider, Events: row.Events, Enabled: row.Enabled, URLSavedAt: row.UrlSavedAt.UTC()}
	if row.DisabledReason.Valid {
		item.DisabledReason = &row.DisabledReason.String
	}
	return item
}

// manager checks that the actor may see and change the channels, because they decide what leaves the workspace.
func (s *Service) manager(ctx context.Context, actor, space uuid.UUID) error {
	role, err := s.q.GetActiveRole(ctx, sqlc.GetActiveRoleParams{WorkspaceID: space, UserID: actor})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err == nil && !workspace.CanUpdateSettings(role) {
		return apperr.ErrForbidden
	}
	return err
}

func (s *Service) List(ctx context.Context, actor, space uuid.UUID) ([]Channel, error) {
	if err := s.manager(ctx, actor, space); err != nil {
		return nil, err
	}
	rows, err := s.q.ListNotificationChannels(ctx, space)
	if err != nil {
		return nil, err
	}
	items := make([]Channel, 0, len(rows))
	for _, row := range rows {
		items = append(items, view(row))
	}
	return items, nil
}

// change runs one mutation while the workspace and the actor's membership are locked, and records it.
func (s *Service) change(ctx context.Context, actor, space uuid.UUID, provider, action string, apply func(*sqlc.Queries) (uuid.UUID, error)) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := s.q.WithTx(tx)
	current, err := q.LockAccessibleWorkspace(ctx, sqlc.LockAccessibleWorkspaceParams{ActorID: actor, WorkspaceID: space})
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err != nil {
		return err
	}
	if !workspace.CanUpdateSettings(current.Role) {
		return apperr.ErrForbidden
	}
	channel, err := apply(q)
	if errors.Is(err, pgx.ErrNoRows) {
		return apperr.ErrNotFound
	}
	if err != nil {
		return err
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: space, Actor: actor, Action: action, ResourceType: "notification", Resource: channel, Outcome: "success", Metadata: map[string]string{"provider": provider}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// Save adds a channel or changes it. The first save needs a URL.
func (s *Service) Save(ctx context.Context, actor, space uuid.UUID, provider string, input SaveInput) (Channel, error) {
	selected := []string{}
	for _, event := range events {
		if slices.Contains(input.Events, event) {
			selected = append(selected, event)
		}
	}
	if input.Events == nil || len(selected) != len(input.Events) {
		return Channel{}, apperr.ErrInvalid
	}
	var target string
	if input.URL != nil {
		var err error
		if target, err = ParseURL(provider, *input.URL); err != nil {
			return Channel{}, apperr.ErrInvalid
		}
	}
	var saved sqlc.NotificationChannel
	err := s.change(ctx, actor, space, provider, "notification.saved", func(q *sqlc.Queries) (uuid.UUID, error) {
		current, err := q.GetNotificationChannel(ctx, sqlc.GetNotificationChannelParams{WorkspaceID: space, Provider: provider})
		switch {
		case err == nil:
			params := sqlc.UpdateNotificationChannelParams{WorkspaceID: space, ID: current.ID, Events: selected, Enabled: input.Enabled}
			if target != "" {
				params.SealedUrl = s.cipher.Seal(current.ID, urlKind, target)
			}
			saved, err = q.UpdateNotificationChannel(ctx, params)
		case errors.Is(err, pgx.ErrNoRows) && target != "":
			var id uuid.UUID
			if id, err = uuid.NewV7(); err == nil {
				saved, err = q.InsertNotificationChannel(ctx, sqlc.InsertNotificationChannelParams{ID: id, WorkspaceID: space, Provider: provider, SealedUrl: s.cipher.Seal(id, urlKind, target), Events: selected, Enabled: input.Enabled, CreatedBy: actor})
			}
		}
		return saved.ID, err
	})
	return view(saved), err
}

func (s *Service) Remove(ctx context.Context, actor, space uuid.UUID, provider string) error {
	return s.change(ctx, actor, space, provider, "notification.removed", func(q *sqlc.Queries) (uuid.UUID, error) {
		return q.DeleteNotificationChannel(ctx, sqlc.DeleteNotificationChannelParams{WorkspaceID: space, Provider: provider})
	})
}

// Test sends one message now, also to a channel that is turned off.
func (s *Service) Test(ctx context.Context, actor, space uuid.UUID, provider string) (TestResult, error) {
	if err := s.manager(ctx, actor, space); err != nil {
		return TestResult{}, err
	}
	key := sqlc.GetNotificationChannelParams{WorkspaceID: space, Provider: provider}
	row, err := s.q.GetNotificationChannel(ctx, key)
	if errors.Is(err, pgx.ErrNoRows) {
		return TestResult{}, apperr.ErrNotFound
	}
	if err != nil {
		return TestResult{}, err
	}
	if err := s.sharedLimit.Check(ctx, "notification_test", space, 5); err != nil {
		return TestResult{}, err
	}
	sent := s.send(ctx, row.ID, row.Provider, row.SealedUrl, Message{Event: testEvent})
	result := TestResult{Result: "failed"}
	if sent.Kind == Sent {
		result.Result = "sent"
	} else if s.settle(ctx, row.ID, row.SealedUrl, sent) {
		result.Result = "disabled"
	}
	if row, err = s.q.GetNotificationChannel(ctx, key); errors.Is(err, pgx.ErrNoRows) {
		return TestResult{}, apperr.ErrNotFound
	}
	result.Channel = view(row)
	return result, err
}
