// Package webhook applies signed GitHub App events to connected repositories.
package webhook

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"refline/backend/internal/activity"
	"refline/backend/internal/branch"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/github"
	"refline/backend/internal/middleware"
	"refline/backend/internal/notify"
	"refline/backend/internal/settle"
)

const (
	requestTimeout = 5 * time.Second
	// GitHub allows 25 MB, but the supported events are far smaller.
	maxBody = 5 << 20
	// maxConcurrent bounds the memory that unauthenticated requests can hold.
	maxConcurrent = 8
)

var (
	deliveryPattern = regexp.MustCompile(`^[0-9a-zA-Z-]{1,128}$`)
	headPattern     = regexp.MustCompile(`^[0-9a-f]{40}$`)
)

type Handler struct {
	pool     *pgxpool.Pool
	secret   []byte
	logger   *slog.Logger
	slots    chan struct{}
	notifier *notify.Service
	settler  *settle.Service
}

func NewHandler(pool *pgxpool.Pool, secret []byte, logger *slog.Logger) *Handler {
	return &Handler{pool: pool, secret: secret, logger: logger, slots: make(chan struct{}, maxConcurrent)}
}

// WithNotifications sends due messages after a delivery is stored.
func (h *Handler) WithNotifications(notifier *notify.Service) *Handler {
	h.notifier = notifier
	return h
}

// WithSettler moves tasks after a merge and after CI of a merge commit.
func (h *Handler) WithSettler(settler *settle.Service) *Handler {
	h.settler = settler
	return h
}

func (h *Handler) Register(r chi.Router) {
	r.With(middleware.Timeout(requestTimeout)).Post("/api/v1/webhooks/github", h.receive)
}

func (h *Handler) verify(signature string, body []byte) bool {
	value, found := strings.CutPrefix(signature, "sha256=")
	given, err := hex.DecodeString(value)
	if !found || err != nil {
		return false
	}
	mac := hmac.New(sha256.New, h.secret)
	mac.Write(body)
	return hmac.Equal(given, mac.Sum(nil))
}

func (h *Handler) receive(w http.ResponseWriter, r *http.Request) {
	applied, finished, ok := h.store(w, r)
	if !ok {
		return
	}
	// The slot is free again here, so a slow provider cannot make GitHub's next deliveries fail. Messages are sent while
	// CI is read, because both have to fit into the time of this request.
	var group sync.WaitGroup
	if applied {
		group.Go(func() { h.notifier.Flush(r.Context()) })
	}
	if h.settler != nil && (applied || finished.sha != "") {
		h.settle(r.Context(), finished)
	}
	group.Wait()
	w.WriteHeader(http.StatusAccepted)
}

// settle has no effect on the answer: the event is stored, and an open board or the next event repeats a failed step.
func (h *Handler) settle(ctx context.Context, finished commit) {
	if err := h.settler.Moves(ctx); err != nil {
		h.logger.Warn("merged tasks not moved", "error_class", middleware.ErrorClass(err))
	}
	if finished.sha == "" {
		return
	}
	if err := h.settler.Commit(ctx, finished.installation, finished.repository, finished.sha); err != nil {
		h.logger.Warn("CI of a merge not read", "error_class", middleware.ErrorClass(err))
	}
}

// store verifies one delivery and applies it, unless Refline does not use the event. When ok is false, it has
// already answered the request.
func (h *Handler) store(w http.ResponseWriter, r *http.Request) (applied bool, finished commit, ok bool) {
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		middleware.Error(w, 429, "rate_limited", "Try again later")
		return false, commit{}, false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		middleware.Error(w, 400, "invalid_input", "Invalid webhook body")
		return false, commit{}, false
	}
	if !h.verify(r.Header.Get("X-Hub-Signature-256"), body) {
		middleware.Error(w, 401, "invalid_signature", "Invalid webhook signature")
		return false, commit{}, false
	}
	delivery, event := r.Header.Get("X-GitHub-Delivery"), r.Header.Get("X-GitHub-Event")
	if !deliveryPattern.MatchString(delivery) || event == "" {
		middleware.Error(w, 400, "invalid_input", "Invalid webhook headers")
		return false, commit{}, false
	}
	var data payload
	if json.Unmarshal(body, &data) != nil {
		middleware.Error(w, 400, "invalid_input", "Invalid webhook payload")
		return false, commit{}, false
	}
	change, err := plan(event, data)
	if err != nil {
		middleware.Error(w, 400, "invalid_input", "Invalid webhook payload")
		return false, commit{}, false
	}
	if change != nil {
		if err := h.process(r.Context(), delivery, event, change); err != nil {
			middleware.LogFailure(h.logger, w, "webhook", err)
			middleware.Error(w, 503, "service_unavailable", "Webhook processing unavailable")
			return false, commit{}, false
		}
	}
	return change != nil, finishedCommit(event, data), true
}

type remoteRepository struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	DefaultBranch string `json:"default_branch"`
	Owner         struct {
		Login string `json:"login"`
	} `json:"owner"`
	// PushedAt is a number in push events and a text in others.
	PushedAt json.RawMessage `json:"pushed_at"`
}

type payload struct {
	Action       string `json:"action"`
	Installation struct {
		ID int64 `json:"id"`
	} `json:"installation"`
	Sender struct {
		ID int64 `json:"id"`
	} `json:"sender"`
	Repository          remoteRepository   `json:"repository"`
	RepositoriesAdded   []remoteRepository `json:"repositories_added"`
	RepositoriesRemoved []remoteRepository `json:"repositories_removed"`
	PullRequest         json.RawMessage    `json:"pull_request"`
	CheckSuite          struct {
		HeadSHA    string `json:"head_sha"`
		Conclusion string `json:"conclusion"`
	} `json:"check_suite"`
	// SHA and State belong to a commit status.
	SHA   string `json:"sha"`
	State string `json:"state"`
	// The rest belongs to a push.
	Ref     string         `json:"ref"`
	After   string         `json:"after"`
	Deleted bool           `json:"deleted"`
	Commits []pushedCommit `json:"commits"`
}

type pushedCommit struct {
	// Distinct means that no earlier push to the repository had the commit.
	Distinct bool `json:"distinct"`
}

// commit is a commit for which a check suite or a commit status has just finished.
type commit struct {
	installation, repository int64
	sha                      string
}

// finishedCommit returns an empty commit for other events. The event was validated by plan.
func finishedCommit(event string, data payload) commit {
	sha := ""
	switch {
	case event == "check_suite" && data.Action == "completed":
		sha = data.CheckSuite.HeadSHA
	case event == "status" && data.State != "pending":
		sha = data.SHA
	}
	return commit{installation: data.Installation.ID, repository: data.Repository.ID, sha: sha}
}

type change func(context.Context, *sqlc.Queries) error

// pushTime reads the time of a push, which GitHub sends as Unix seconds or as a text.
func pushTime(raw json.RawMessage) (time.Time, bool) {
	if seconds, err := strconv.ParseInt(string(raw), 10, 64); err == nil {
		return time.Unix(seconds, 0).UTC(), seconds > 0
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return time.Time{}, false
	}
	at, err := time.Parse(time.RFC3339, text)
	return at.UTC(), err == nil
}

// planPush uses only pushes that bring new commits to a branch. Following the base or an older commit is no new work.
func planPush(data payload) (change, error) {
	name, found := strings.CutPrefix(data.Ref, "refs/heads/")
	if !found || data.Deleted || !slices.ContainsFunc(data.Commits, func(c pushedCommit) bool { return c.Distinct }) {
		return nil, nil
	}
	if data.Installation.ID <= 0 || data.Repository.ID <= 0 || !headPattern.MatchString(data.After) || !between(name, 1, 255) {
		return nil, errors.New("invalid push")
	}
	at, known := pushTime(data.Repository.PushedAt)
	if !known {
		return nil, nil
	}
	return func(ctx context.Context, q *sqlc.Queries) error {
		return branch.ApplyPush(ctx, q, data.Installation.ID, data.Repository.ID, branch.Push{Branch: name, Head: data.After, At: at})
	}, nil
}

// plan returns nil for events and actions that Refline does not use.
func plan(event string, data payload) (change, error) {
	if event == "push" {
		return planPush(data)
	}
	switch event {
	case "installation", "installation_repositories", "repository", "member", "pull_request", "check_suite", "status":
		if data.Installation.ID <= 0 {
			return nil, errors.New("missing installation")
		}
	}
	if event == "status" {
		if data.Repository.ID <= 0 || !headPattern.MatchString(data.SHA) {
			return nil, errors.New("invalid commit status")
		}
		return nil, nil
	}
	switch event + "." + data.Action {
	case "installation.deleted":
		return installationState(data.Installation.ID, "disconnected", "repository.unavailable"), nil
	case "installation.suspend":
		return installationState(data.Installation.ID, "unavailable", "repository.unavailable"), nil
	case "installation.unsuspend":
		return installationState(data.Installation.ID, "active", "repository.available"), nil
	case "installation_repositories.removed":
		return repositoriesState(data.Installation.ID, data.RepositoriesRemoved, "active", "unavailable", "repository.unavailable"), nil
	case "installation_repositories.added":
		return repositoriesState(data.Installation.ID, data.RepositoriesAdded, "unavailable", "active", "repository.available"), nil
	case "repository.renamed", "repository.transferred", "repository.edited":
		item := data.Repository
		if item.ID <= 0 || !between(item.Name, 1, 100) || !between(item.Owner.Login, 1, 100) || !between(item.DefaultBranch, 0, 255) {
			return nil, errors.New("invalid repository")
		}
		return func(ctx context.Context, q *sqlc.Queries) error {
			return q.UpdateRepositoryMetadata(ctx, sqlc.UpdateRepositoryMetadataParams{OwnerName: item.Owner.Login, RepoName: item.Name,
				DefaultBranch: pgtype.Text{String: item.DefaultBranch, Valid: item.DefaultBranch != ""}, GithubInstallationID: data.Installation.ID, GithubRepoID: item.ID})
		}, nil
	case "member.added", "member.removed", "member.edited":
		// A collaborator change decides who may use the workspaces that connected the repository. The roster itself is
		// imported later with a manager's own token; the webhook only makes every instance stop trusting its cache.
		if data.Repository.ID <= 0 {
			return nil, errors.New("invalid repository")
		}
		installation, repository := data.Installation.ID, data.Repository.ID
		return func(ctx context.Context, q *sqlc.Queries) error {
			workspaces, err := q.WorkspacesForRepository(ctx, sqlc.WorkspacesForRepositoryParams{GithubInstallationID: installation, GithubRepoID: repository})
			if err != nil {
				return err
			}
			return q.BumpMembershipEpoch(ctx, workspaces)
		}, nil
	case "pull_request.opened", "pull_request.reopened", "pull_request.synchronize", "pull_request.closed":
		if data.Repository.ID <= 0 {
			return nil, errors.New("invalid repository")
		}
		pull, err := github.EventPullRequest(data.PullRequest)
		if err != nil || !between(pull.HeadBranch, 1, 255) {
			return nil, errors.New("invalid pull request")
		}
		return func(ctx context.Context, q *sqlc.Queries) error {
			return branch.ApplyEvent(ctx, q, data.Installation.ID, data.Repository.ID, pull)
		}, nil
	case "check_suite.completed":
		suite := data.CheckSuite
		if data.Repository.ID <= 0 || !headPattern.MatchString(suite.HeadSHA) {
			return nil, errors.New("invalid check suite")
		}
		if !github.FailedConclusion(suite.Conclusion) {
			return nil, nil
		}
		return func(ctx context.Context, q *sqlc.Queries) error {
			return notify.EnqueueFailedChecks(ctx, q, data.Installation.ID, data.Repository.ID, suite.HeadSHA)
		}, nil
	case "github_app_authorization.revoked":
		if data.Sender.ID <= 0 {
			return nil, errors.New("missing sender")
		}
		return func(ctx context.Context, q *sqlc.Queries) error {
			return q.DeleteGitHubTokenByGitHubID(ctx, data.Sender.ID)
		}, nil
	}
	return nil, nil
}

func between(value string, low, high int) bool {
	return len(value) >= low && len(value) <= high && !strings.ContainsRune(value, 0)
}

func installationState(installation int64, state, action string) change {
	return func(ctx context.Context, q *sqlc.Queries) error {
		rows, err := q.SetInstallationState(ctx, sqlc.SetInstallationStateParams{GithubInstallationID: installation, State: state})
		if err != nil {
			return err
		}
		workspaces := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			if err := record(ctx, q, row.WorkspaceID, row.ID, row.OwnerName, row.RepoName, action); err != nil {
				return err
			}
			workspaces = append(workspaces, row.WorkspaceID)
		}
		return q.BumpMembershipEpoch(ctx, workspaces)
	}
}

func repositoriesState(installation int64, repositories []remoteRepository, from, to, action string) change {
	return func(ctx context.Context, q *sqlc.Queries) error {
		ids := make([]int64, 0, len(repositories))
		for _, item := range repositories {
			ids = append(ids, item.ID)
		}
		rows, err := q.SetInstallationRepositoriesState(ctx, sqlc.SetInstallationRepositoriesStateParams{GithubInstallationID: installation, GithubRepoIds: ids, FromState: from, ToState: to})
		if err != nil {
			return err
		}
		workspaces := make([]uuid.UUID, 0, len(rows))
		for _, row := range rows {
			if err := record(ctx, q, row.WorkspaceID, row.ID, row.OwnerName, row.RepoName, action); err != nil {
				return err
			}
			workspaces = append(workspaces, row.WorkspaceID)
		}
		return q.BumpMembershipEpoch(ctx, workspaces)
	}
}

func record(ctx context.Context, q *sqlc.Queries, workspace, repository uuid.UUID, owner, name, action string) error {
	return activity.Record(ctx, q, activity.Entry{Workspace: workspace, Action: action, ResourceType: "repository", Resource: repository, Repository: repository,
		Outcome: "success", Metadata: map[string]string{"repository": owner + "/" + name}})
}

// process applies the change and records the delivery in one transaction, so a failed delivery can be redelivered
// and a processed one is applied only once.
func (h *Handler) process(ctx context.Context, delivery, event string, apply change) error {
	id, err := uuid.NewV7()
	if err != nil {
		return err
	}
	tx, err := h.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := sqlc.New(tx)
	inserted, err := q.RecordDelivery(ctx, sqlc.RecordDeliveryParams{ID: id, DeliveryID: delivery, EventType: event})
	if err != nil || inserted == 0 {
		return err
	}
	if err := apply(ctx, q); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
