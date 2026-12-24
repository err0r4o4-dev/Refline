package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sync"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/database/sqlc"
)

const (
	// maxAge ends the retries of a delivery. The queries use the same value.
	maxAge      = 24 * time.Hour
	maxAttempts = 3
	sendTimeout = 2 * time.Second
	// recordTimeout is reserved for storing the results after sending.
	recordTimeout = time.Second
	// cleanupInterval is how often an instance removes old deliveries when it has nothing to send.
	cleanupInterval = time.Hour
)

// Enqueue stores one delivery for each channel that wants the event. It uses the caller's transaction, so a message
// exists exactly when the event does. The event is merged, conflict or ci_failed.
func Enqueue(ctx context.Context, q *sqlc.Queries, event string, pullRequest uuid.UUID) error {
	return q.EnqueueNotification(ctx, sqlc.EnqueueNotificationParams{Event: event, PullRequestID: pullRequest})
}

// EnqueueFailedChecks reports failed CI for every open pull request that Refline tracks at this head.
func EnqueueFailedChecks(ctx context.Context, q *sqlc.Queries, installation, repository int64, head string) error {
	pulls, err := q.OpenPullRequestsWithHead(ctx, sqlc.OpenPullRequestsWithHeadParams{GithubInstallationID: installation, GithubRepoID: repository, HeadSha: head})
	if err != nil {
		return err
	}
	for _, pull := range pulls {
		if err := Enqueue(ctx, q, "ci_failed", pull); err != nil {
			return err
		}
	}
	return nil
}

type payload struct {
	Owner      string `json:"owner"`
	Repository string `json:"repository"`
	Branch     string `json:"branch"`
	Base       string `json:"base"`
	Number     int64  `json:"number"`
	TaskPrefix string `json:"task_prefix"`
	TaskNumber int64  `json:"task_number"`
	Title      string `json:"title"`
}

func (p payload) message(event string) Message {
	return Message{Event: event, Repository: p.Owner + "/" + p.Repository, Branch: p.Branch, Base: p.Base, TaskKey: fmt.Sprintf("%s-%03d", p.TaskPrefix, p.TaskNumber), Title: p.Title,
		URL: fmt.Sprintf("https://github.com/%s/%s/pull/%d", url.PathEscape(p.Owner), url.PathEscape(p.Repository), p.Number)}
}

// Flush sends a few due deliveries of any workspace. Handlers call it after their own work is committed, because the
// backend has no background worker. It never fails its caller, and skips sending when the request has little time left.
func (s *Service) Flush(ctx context.Context) {
	if s == nil || ctx.Err() != nil {
		return
	}
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < sendTimeout+recordTimeout {
		return
	}
	// A client that leaves must not turn a delivered message into a repeated one.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), sendTimeout+recordTimeout)
	defer cancel()
	sending, stop := context.WithTimeout(ctx, sendTimeout)
	defer stop()
	due, err := s.q.ClaimNotificationDeliveries(sending)
	if err != nil {
		s.logger.Warn("notification delivery unavailable", "error", "claim failed")
		return
	}
	now, cleaned := time.Now().UnixNano(), s.cleaned.Load()
	if len(due) == 0 && now-cleaned < int64(cleanupInterval) {
		return
	}
	var group sync.WaitGroup
	for _, row := range due {
		group.Go(func() { s.deliver(ctx, sending, row) })
	}
	group.Wait()
	if err = s.q.ExpireNotificationDeliveries(ctx); err == nil {
		err = s.q.PurgeNotificationDeliveries(ctx)
	}
	if err != nil {
		s.logger.Warn("notification cleanup failed")
		return
	}
	s.cleaned.Store(now)
}

func (s *Service) deliver(ctx, sending context.Context, row sqlc.ClaimNotificationDeliveriesRow) {
	var content payload
	result := Result{Kind: Refused}
	if json.Unmarshal(row.Payload, &content) == nil {
		result = s.send(sending, row.ChannelID, row.Provider, row.SealedUrl, content.message(row.Event))
	}
	params := sqlc.FinishNotificationDeliveryParams{ID: row.ID, Attempts: row.Attempts, Status: "failed"}
	switch {
	case result.Kind == Sent:
		params.Status = "sent"
	case result.Kind == Retry && row.Attempts < maxAttempts:
		delay := time.Minute
		if row.Attempts > 1 {
			delay = 5 * time.Minute
		}
		params.Status, params.DelaySeconds = "pending", int32(max(delay, result.RetryAfter)/time.Second)
	}
	if err := s.q.FinishNotificationDelivery(ctx, params); err != nil {
		s.logger.Warn("notification result not stored", "delivery", row.ID)
	}
	s.settle(ctx, row.ChannelID, row.SealedUrl, result)
}

// unreadable is the result for a URL that the current key cannot decrypt.
const unreadable Kind = "unreadable"

func (s *Service) send(ctx context.Context, channel uuid.UUID, provider string, sealed []byte, m Message) Result {
	target, err := s.cipher.Open(channel, urlKind, sealed)
	if err == nil {
		target, err = ParseURL(provider, target)
	}
	if err != nil {
		return Result{Kind: unreadable}
	}
	return s.sender.Send(ctx, provider, target, m)
}

// settle turns a channel off when its URL no longer works, and reports whether it did.
func (s *Service) settle(ctx context.Context, channel uuid.UUID, sealed []byte, result Result) bool {
	if result.Kind == Sent {
		return false
	}
	s.logger.Warn("notification not delivered", "channel", channel, "result", string(result.Kind))
	switch result.Kind {
	case Denied, Gone, unreadable:
		rows, err := s.q.DisableNotificationChannel(ctx, sqlc.DisableNotificationChannelParams{ID: channel, SealedUrl: sealed, Reason: string(result.Kind)})
		return err == nil && rows > 0
	}
	return false
}
