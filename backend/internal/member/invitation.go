package member

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"
	"refline/backend/internal/activity"
	"refline/backend/internal/apperr"
	"refline/backend/internal/database/sqlc"
	"refline/backend/internal/repository"
	"refline/backend/internal/workspace"
)

const (
	maxRepositories = 100
	// parallelInvites stays low because GitHub throttles concurrent content creation.
	parallelInvites = 3
	parallelChecks  = 8
	// attemptSettled is longer than any request, so an older attempt without a result is no longer in flight.
	attemptSettled = time.Minute
	// recordReserve leaves time to store outcomes after provider work stops.
	recordReserve = 2 * time.Second
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9_-]{0,98}[A-Za-z0-9])?$`)

type RepositoryRequest struct {
	RepositoryID uuid.UUID `json:"repository_id"`
	Permission   string    `json:"permission"`
}

type CreateInput struct {
	GitHubUsername string              `json:"github_username"`
	Role           string              `json:"role"`
	Repositories   []RepositoryRequest `json:"repositories"`
}

type InvitationRepository struct {
	RepositoryID        uuid.UUID `json:"repository_id"`
	RequestedPermission string    `json:"requested_permission"`
	State               string    `json:"state"`
}

type Invitation struct {
	ID             uuid.UUID              `json:"id"`
	WorkspaceID    uuid.UUID              `json:"workspace_id"`
	GitHubUsername string                 `json:"github_username"`
	Role           string                 `json:"role"`
	Status         string                 `json:"status"`
	Repositories   []InvitationRepository `json:"repositories"`
	ExpiresAt      time.Time              `json:"expires_at"`
	CreatedAt      time.Time              `json:"created_at"`
}

var (
	errKeyMismatch    = &apperr.Conflict{Code: "idempotency_mismatch", Message: "This request key was already used with different details"}
	errAlreadyMember  = &apperr.Conflict{Code: "already_member", Message: "This user is already a workspace member"}
	errPendingExists  = &apperr.Conflict{Code: "invitation_pending", Message: "This user already has a pending invitation"}
	errNotPending     = &apperr.Conflict{Code: "invitation_not_pending", Message: "This invitation is no longer pending"}
	errInviter        = &apperr.Conflict{Code: "invitation_not_authorized", Message: "The person who sent this invitation can no longer grant this role. Ask for a new invitation"}
	errAccessRequired = &apperr.Conflict{Code: "repository_access_required", Message: "Accept the repository invitations on GitHub first, then try again. If access was not granted, ask for a new invitation"}
	errRepoConnected  = &apperr.Conflict{Code: "repository_unavailable", Message: "A selected repository is not connected"}
	errIdentity            = &apperr.Conflict{Code: "github_identity_changed", Message: "This GitHub username now belongs to a different account"}
	errRepoAdmin           = &apperr.Conflict{Code: "repository_admin_required", Message: "You need admin access on GitHub to every selected repository"}
	errGitHubAccessRemains = &apperr.Conflict{Code: "github_access_remains", Message: "This user still has repository access through a GitHub organization or team. Remove their access on GitHub first"}
)

func (input CreateInput) validate() error {
	if !usernamePattern.MatchString(input.GitHubUsername) || (input.Role != "admin" && input.Role != "member" && input.Role != "viewer") ||
		len(input.Repositories) == 0 || len(input.Repositories) > maxRepositories {
		return apperr.ErrInvalid
	}
	seen := make(map[uuid.UUID]bool, len(input.Repositories))
	for _, item := range input.Repositories {
		if item.RepositoryID.Version() != 7 || seen[item.RepositoryID] || (item.Permission != "pull" && item.Permission != "push") {
			return apperr.ErrInvalid
		}
		seen[item.RepositoryID] = true
	}
	return nil
}

// fingerprint identifies the requested effect regardless of username case and repository order.
func (input CreateInput) fingerprint() []byte {
	items := slices.Clone(input.Repositories)
	slices.SortFunc(items, func(a, b RepositoryRequest) int { return cmp.Compare(a.RepositoryID.String(), b.RepositoryID.String()) })
	hash := sha256.New()
	fmt.Fprintf(hash, "%s\n%s\n", strings.ToLower(input.GitHubUsername), input.Role)
	for _, item := range items {
		fmt.Fprintf(hash, "%s:%s\n", item.RepositoryID, item.Permission)
	}
	return hash.Sum(nil)
}

func canInvite(actor, invited string) bool { return workspace.CanChangeRole(actor, invited, invited) }

func needed(permission string) repository.Permission {
	if permission == "push" {
		return repository.Push
	}
	return repository.Pull
}

func (s *Service) load(ctx context.Context, q *sqlc.Queries, rows ...sqlc.GetInvitationRow) ([]Invitation, error) {
	ids := make([]uuid.UUID, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	items, err := q.ListInvitationRepositories(ctx, ids)
	if err != nil {
		return nil, err
	}
	grouped := map[uuid.UUID][]InvitationRepository{}
	for _, item := range items {
		grouped[item.InvitationID] = append(grouped[item.InvitationID], InvitationRepository{item.RepositoryID, item.RequestedPermission, item.State})
	}
	result := make([]Invitation, len(rows))
	for i, row := range rows {
		result[i] = Invitation{ID: row.ID, WorkspaceID: row.WorkspaceID, GitHubUsername: row.GithubUsername, Role: row.Role, Status: row.Status,
			Repositories: grouped[row.ID], ExpiresAt: row.ExpiresAt.UTC(), CreatedAt: row.CreatedAt.UTC()}
	}
	return result, nil
}

func (s *Service) current(ctx context.Context, id uuid.UUID) (Invitation, error) {
	row, err := s.queries.GetInvitation(ctx, id)
	if err != nil {
		return Invitation{}, err
	}
	result, err := s.load(ctx, s.queries, row)
	if err != nil {
		return Invitation{}, err
	}
	return result[0], nil
}

func (s *Service) page(ctx context.Context, rows []sqlc.GetInvitationRow, limit int) (repository.Page[Invitation], error) {
	var page repository.Page[Invitation]
	if len(rows) > limit {
		rows = rows[:limit]
		next := rows[limit-1].ID.String()
		page.NextCursor = &next
	}
	var err error
	page.Items, err = s.load(ctx, s.queries, rows...)
	return page, err
}

func (s *Service) Invitations(ctx context.Context, actor, workspaceID uuid.UUID, limit int, before pgtype.UUID) (repository.Page[Invitation], error) {
	actorRole, err := role(ctx, s.queries, workspaceID, actor)
	if err != nil {
		return repository.Page[Invitation]{}, err
	}
	if !workspace.CanUpdateSettings(actorRole) {
		return repository.Page[Invitation]{}, apperr.ErrForbidden
	}
	list, err := s.queries.ListWorkspaceInvitations(ctx, sqlc.ListWorkspaceInvitationsParams{WorkspaceID: workspaceID, BeforeID: before, PageLimit: int32(limit + 1)})
	if err != nil {
		return repository.Page[Invitation]{}, err
	}
	rows := make([]sqlc.GetInvitationRow, len(list))
	for i, row := range list {
		rows[i] = sqlc.GetInvitationRow(row)
	}
	return s.page(ctx, rows, limit)
}

// Mine lists open invitations for the authenticated GitHub identity.
func (s *Service) Mine(ctx context.Context, githubID int64, limit int, before pgtype.UUID) (repository.Page[Invitation], error) {
	list, err := s.queries.ListTargetInvitations(ctx, sqlc.ListTargetInvitationsParams{GithubUserID: githubID, BeforeID: before, PageLimit: int32(limit + 1)})
	if err != nil {
		return repository.Page[Invitation]{}, err
	}
	rows := make([]sqlc.GetInvitationRow, len(list))
	for i, row := range list {
		rows[i] = sqlc.GetInvitationRow(row)
	}
	return s.page(ctx, rows, limit)
}

// Create records an invitation and then requests repository access on GitHub with the inviter's own token.
// Repeating the request with the same key continues repositories that were never attempted.
func (s *Service) Create(ctx context.Context, actor, workspaceID, key uuid.UUID, input CreateInput) (Invitation, error) {
	if input.validate() != nil {
		return Invitation{}, apperr.ErrInvalid
	}
	actorRole, err := role(ctx, s.queries, workspaceID, actor)
	if err != nil {
		return Invitation{}, err
	}
	if !canInvite(actorRole, input.Role) {
		return Invitation{}, apperr.ErrForbidden
	}
	if id, found, err := s.replay(ctx, s.queries, actor, workspaceID, key, input); err != nil || found {
		if err != nil {
			return Invitation{}, err
		}
		return s.resume(ctx, actor, id)
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return Invitation{}, err
	}
	githubID, login, err := s.provider.User(ctx, token, input.GitHubUsername)
	if errors.Is(err, apperr.ProviderNotFound) {
		return Invitation{}, &apperr.Conflict{Code: "github_user_not_found", Message: "GitHub user not found"}
	}
	if err != nil {
		return Invitation{}, err
	}
	if err := s.checkTargets(ctx, token, workspaceID, input); err != nil {
		return Invitation{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Invitation{}, err
	}
	err = s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		actorRole, err := role(ctx, q, workspaceID, actor)
		if err != nil {
			return err
		}
		if !canInvite(actorRole, input.Role) {
			return apperr.ErrForbidden
		}
		if existing, found, err := s.replay(ctx, q, actor, workspaceID, key, input); err != nil || found {
			id = existing
			return err
		}
		if member, err := q.IsActiveGitHubMember(ctx, sqlc.IsActiveGitHubMemberParams{WorkspaceID: workspaceID, GithubID: githubID}); err != nil {
			return err
		} else if member {
			return errAlreadyMember
		}
		if err := q.ExpireInvitations(ctx, sqlc.ExpireInvitationsParams{WorkspaceID: workspaceID, GithubUserID: githubID}); err != nil {
			return err
		}
		if err := q.InsertInvitation(ctx, sqlc.InsertInvitationParams{ID: id, WorkspaceID: workspaceID, GithubUserID: githubID, GithubUsername: login,
			Role: input.Role, InvitedBy: actor, IdempotencyKey: key, RequestFingerprint: input.fingerprint()}); err != nil {
			if violates(err, "invitations_one_pending") {
				return errPendingExists
			}
			return err
		}
		for _, item := range input.Repositories {
			if err := q.InsertInvitationRepository(ctx, sqlc.InsertInvitationRepositoryParams{WorkspaceID: workspaceID, InvitationID: id,
				RepositoryID: item.RepositoryID, RequestedPermission: item.Permission}); err != nil {
				return err
			}
		}
		return activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "invitation.created", ResourceType: "invitation", Resource: id,
			Outcome: "success", Metadata: map[string]string{"username": login, "role": input.Role}})
	})
	if err != nil {
		return Invitation{}, err
	}
	s.apply(ctx, actor, token, id)
	s.settleIfGranted(ctx, workspaceID, id)
	return s.finished(ctx, id)
}

// settleIfGranted immediately activates an invited member in a GitHub-managed workspace when GitHub already granted
// all requested repository permissions without requiring acceptance of a GitHub repository invitation.
func (s *Service) settleIfGranted(ctx context.Context, workspaceID, id uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordReserve/2)
	defer cancel()
	managed, err := s.queries.IsGitHubManaged(ctx, workspaceID)
	if err != nil || !managed {
		return
	}
	rows, err := s.queries.ListInvitationRepositories(ctx, []uuid.UUID{id})
	if err != nil || len(rows) == 0 {
		return
	}
	for _, row := range rows {
		if row.State != "granted" || !row.Usable {
			return
		}
	}
	settled := false
	err = s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		managed, err := q.IsGitHubManaged(ctx, workspaceID)
		if err != nil || !managed {
			return err
		}
		current, err := q.LockInvitation(ctx, id)
		if err != nil || current.Status != "pending" {
			return err
		}
		inviterRole, err := role(ctx, q, current.WorkspaceID, current.InvitedBy)
		if err != nil || !canInvite(inviterRole, current.Role) {
			return nil
		}
		currentRows, err := q.ListInvitationRepositories(ctx, []uuid.UUID{id})
		if err != nil || len(currentRows) == 0 {
			return err
		}
		for _, row := range currentRows {
			if row.State != "granted" || !row.Usable {
				return nil
			}
		}
		newID, err := uuid.NewV7()
		if err != nil {
			return err
		}
		userID, err := q.EnsureInvitedUser(ctx, sqlc.EnsureInvitedUserParams{ID: newID, GithubID: current.GithubUserID, Username: current.GithubUsername})
		if err != nil {
			return err
		}
		added, err := q.UpsertInvitedMember(ctx, sqlc.UpsertInvitedMemberParams{WorkspaceID: current.WorkspaceID, UserID: userID, Role: current.Role})
		if err != nil || added == 0 {
			return err
		}
		if err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{ID: id, Status: "accepted"}); err != nil {
			return err
		}
		if err := q.BumpMembershipEpoch(ctx, []uuid.UUID{current.WorkspaceID}); err != nil {
			return err
		}
		settled = true
		return activity.Record(ctx, q, activity.Entry{Workspace: current.WorkspaceID, Actor: userID, Action: "member.joined", ResourceType: "member", Resource: userID,
			Outcome: "success", Metadata: map[string]string{"username": current.GithubUsername, "role": current.Role}})
	})
	if err == nil && settled {
		s.notifyWorkspaceChanged(workspaceID)
	}
}

// finished reads the recorded state even when provider work used up the request deadline.
func (s *Service) finished(ctx context.Context, id uuid.UUID) (Invitation, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordReserve/2)
	defer cancel()
	return s.current(ctx, id)
}

func (s *Service) replay(ctx context.Context, q *sqlc.Queries, actor, workspaceID, key uuid.UUID, input CreateInput) (uuid.UUID, bool, error) {
	row, err := q.GetInvitationByKey(ctx, sqlc.GetInvitationByKeyParams{WorkspaceID: workspaceID, IdempotencyKey: key})
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, err
	}
	if row.InvitedBy != actor || !bytes.Equal(row.RequestFingerprint, input.fingerprint()) {
		return uuid.Nil, false, errKeyMismatch
	}
	return row.ID, true, nil
}

func (s *Service) resume(ctx context.Context, actor, id uuid.UUID) (Invitation, error) {
	invitation, err := s.queries.GetInvitation(ctx, id)
	if err != nil {
		return Invitation{}, err
	}
	if invitation.Status != "pending" {
		return s.current(ctx, id)
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return Invitation{}, err
	}
	if err := s.sameIdentity(ctx, token, invitation); err != nil {
		return Invitation{}, err
	}
	s.apply(ctx, actor, token, id)
	s.settleIfGranted(ctx, invitation.WorkspaceID, id)
	return s.finished(ctx, id)
}

// sameIdentity guards operations that address the invitee by a username that may have been reassigned.
func (s *Service) sameIdentity(ctx context.Context, token string, invitation sqlc.GetInvitationRow) error {
	id, _, err := s.provider.User(ctx, token, invitation.GithubUsername)
	if errors.Is(err, apperr.ProviderNotFound) || (err == nil && id != invitation.GithubUserID) {
		return errIdentity
	}
	return err
}

// checkTargets verifies every repository and the inviter's admin access before anything is stored or changed.
func (s *Service) checkTargets(ctx context.Context, token string, workspaceID uuid.UUID, input CreateInput) error {
	ids := make([]uuid.UUID, len(input.Repositories))
	for i, item := range input.Repositories {
		ids[i] = item.RepositoryID
	}
	rows, err := s.queries.ListRepositoriesByID(ctx, sqlc.ListRepositoriesByIDParams{WorkspaceID: workspaceID, RepositoryIds: ids})
	if err != nil {
		return err
	}
	if len(rows) != len(ids) {
		return apperr.ErrNotFound
	}
	group, ctx := errgroup.WithContext(ctx)
	group.SetLimit(parallelChecks)
	for _, row := range rows {
		group.Go(func() error {
			remote, err := repository.LookupInstalled(ctx, s.provider, token, row.GithubInstallationID, row.GithubRepoID, row.OwnerName, row.RepoName)
			if err != nil {
				return err
			}
			if row.State != "active" {
				return errRepoConnected
			}
			if remote.Permission < repository.Admin {
				return errRepoAdmin
			}
			return nil
		})
	}
	return group.Wait()
}

// apply processes open repositories. Failures stay visible as per-repository states, and work that does not fit
// in the request remains unattempted. Client disconnection does not interrupt a running change.
func (s *Service) apply(ctx context.Context, actor uuid.UUID, token string, id uuid.UUID) {
	deadline := time.Now().Add(8 * time.Second)
	if limit, ok := ctx.Deadline(); ok {
		deadline = limit.Add(-recordReserve)
	}
	ctx, cancel := context.WithDeadline(context.WithoutCancel(ctx), deadline)
	defer cancel()
	invitation, err := s.queries.GetInvitation(ctx, id)
	if err != nil {
		return
	}
	rows, err := s.queries.ListInvitationRepositories(ctx, []uuid.UUID{id})
	if err != nil {
		return
	}
	var group errgroup.Group
	group.SetLimit(parallelInvites)
	for _, row := range rows {
		if row.State != "pending" && row.State != "unknown" {
			continue
		}
		group.Go(func() error {
			if ctx.Err() != nil {
				return nil
			}
			work := task{s: s, actor: actor, token: token, invitation: invitation, row: row}
			if row.AttemptedAt.Valid {
				work.reconcile(ctx)
			} else {
				work.invite(ctx)
			}
			return nil
		})
	}
	_ = group.Wait()
}

// task is the provider work for one repository of an invitation.
type task struct {
	s          *Service
	actor      uuid.UUID
	token      string
	invitation sqlc.GetInvitationRow
	row        sqlc.ListInvitationRepositoriesRow
}

// sufficient reports whether the invitee already has the requested access.
func (t task) sufficient(ctx context.Context) (bool, error) {
	permission, err := t.s.provider.UserPermission(ctx, t.token, t.row.OwnerName, t.row.RepoName, t.invitation.GithubUsername)
	if err != nil && !errors.Is(err, apperr.ProviderNotFound) {
		return false, err
	}
	if err := t.s.sameIdentity(ctx, t.token, t.invitation); err != nil {
		return false, err
	}
	return err == nil && permission >= needed(t.row.RequestedPermission), nil
}

func (t task) invite(ctx context.Context) {
	// Recheck the inviter's access and the repository identity immediately before changing anything.
	remote, err := repository.LookupInstalled(ctx, t.s.provider, t.token, t.row.GithubInstallationID, t.row.GithubRepoID, t.row.OwnerName, t.row.RepoName)
	if err != nil && !errors.Is(err, apperr.ErrNotFound) {
		return
	}
	if err != nil || !t.row.Usable || remote.Permission < repository.Admin {
		t.record(ctx, "failed", 0)
		return
	}
	t.row.OwnerName, t.row.RepoName = remote.Owner, remote.Name
	ok, err := t.sufficient(ctx)
	if err != nil {
		if errors.Is(err, errIdentity) {
			t.record(ctx, "failed", 0)
		}
		return
	}
	if ok {
		t.record(ctx, "granted", 0)
		return
	}
	permission := t.row.RequestedPermission
	if !remote.Organization {
		if permission == "pull" {
			// Personal repositories only support write collaborators. Never grant more than requested.
			t.record(ctx, "failed", 0)
			return
		}
		permission = ""
	}
	if reserved, err := t.reserve(ctx); err != nil || !reserved {
		return
	}
	providerID, err := t.s.provider.Invite(ctx, t.token, remote.Owner, remote.Name, t.invitation.GithubUsername, permission)
	switch {
	case apperr.Refused(err):
		t.record(ctx, "failed", 0)
	case err != nil:
		t.record(ctx, "unknown", 0)
	case providerID > 0:
		t.record(ctx, "pending", providerID)
	default:
		if ok, err := t.sufficient(ctx); err == nil && ok {
			t.record(ctx, "granted", 0)
		} else {
			t.record(ctx, "unknown", 0)
		}
	}
}

// reserve authorizes and durably starts the attempt against current local state after provider checks.
// Once committed, the provider request is in flight. Revocation can withdraw a pending remote invitation;
// acceptance still checks the inviter's current role. Demotion cannot undo a request already sent to GitHub.
func (t task) reserve(ctx context.Context) (bool, error) {
	var reserved bool
	err := t.s.locked(ctx, t.invitation.WorkspaceID, func(q *sqlc.Queries) error {
		current, err := q.LockInvitation(ctx, t.invitation.ID)
		if err != nil {
			return err
		}
		if current.Status != "pending" || current.InvitedBy != t.actor {
			return nil
		}
		actorRole, err := role(ctx, q, current.WorkspaceID, t.actor)
		if err != nil {
			return err
		}
		if !canInvite(actorRole, current.Role) {
			return nil
		}
		rows, err := q.LockInvitationRepositories(ctx, current.ID)
		if err != nil {
			return err
		}
		for _, row := range rows {
			if row.RepositoryID == t.row.RepositoryID && row.Usable && row.GithubInstallationID == t.row.GithubInstallationID {
				count, err := q.ReserveInvitationAttempt(ctx, sqlc.ReserveInvitationAttemptParams{InvitationID: current.ID, RepositoryID: row.RepositoryID})
				reserved = count != 0
				return err
			}
		}
		return nil
	})
	return reserved, err
}

// reconcile establishes the outcome of an earlier attempt by reading GitHub. It never repeats the attempt.
func (t task) reconcile(ctx context.Context) {
	remote, err := repository.LookupInstalled(ctx, t.s.provider, t.token, t.row.GithubInstallationID, t.row.GithubRepoID, t.row.OwnerName, t.row.RepoName)
	if err != nil || remote.Permission < repository.Admin {
		return
	}
	t.row.OwnerName, t.row.RepoName = remote.Owner, remote.Name
	if t.row.State == "pending" && t.row.ProviderInvitationID.Valid {
		if ok, err := t.sufficient(ctx); err == nil && ok {
			t.record(ctx, "granted", 0)
		}
		return
	}
	if time.Since(t.row.AttemptedAt.Time) < attemptSettled {
		return
	}
	if ok, err := t.sufficient(ctx); err != nil {
		return
	} else if ok {
		t.record(ctx, "granted", 0)
		return
	}
	providerID, err := t.s.provider.PendingInvitation(ctx, t.token, t.row.OwnerName, t.row.RepoName, t.invitation.GithubUserID)
	switch {
	case err != nil:
	case providerID > 0:
		t.record(ctx, "pending", providerID)
	default:
		t.record(ctx, "failed", 0)
	}
}

// record stores an outcome and its activity event. If the invitation was revoked while GitHub responded,
// the new provider invitation is cancelled.
func (t task) record(ctx context.Context, state string, providerID int64) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordReserve/2)
	defer cancel()
	status, err := t.store(ctx, state, providerID)
	if err != nil {
		t.s.logger.Error("invitation outcome not recorded", "operation", "invitation", "invitation_id", t.invitation.ID.String(), "repository_id", t.row.RepositoryID.String(), "state", state)
		return
	}
	if status == "revoked" && state == "pending" {
		t.row.State, t.row.ProviderInvitationID = state, pgtype.Int8{Int64: providerID, Valid: true}
		t.cancel(ctx)
	}
}

func (t task) store(ctx context.Context, state string, providerID int64) (string, error) {
	tx, err := t.s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	q := t.s.queries.WithTx(tx)
	invitation, err := q.LockInvitation(ctx, t.invitation.ID)
	if err != nil {
		return "", err
	}
	if err := q.SetInvitationRepository(ctx, sqlc.SetInvitationRepositoryParams{State: state, ProviderInvitationID: pgtype.Int8{Int64: providerID, Valid: providerID > 0},
		InvitationID: t.invitation.ID, RepositoryID: t.row.RepositoryID}); err != nil {
		return "", err
	}
	outcome := map[string]string{"granted": "success", "revoked": "success", "failed": "failure"}[state]
	if outcome == "" {
		outcome = "pending"
	}
	if err := activity.Record(ctx, q, activity.Entry{Workspace: t.invitation.WorkspaceID, Actor: t.actor, Action: "invitation.repository_access", ResourceType: "invitation",
		Resource: t.invitation.ID, Repository: t.row.RepositoryID, Outcome: outcome, Metadata: map[string]string{"username": t.invitation.GithubUsername,
			"repository": t.row.OwnerName + "/" + t.row.RepoName, "permission": t.row.RequestedPermission, "state": state}}); err != nil {
		return "", err
	}
	return invitation.Status, tx.Commit(ctx)
}

// cancel withdraws the provider invitation of a revoked invitation. Access that GitHub already granted stays
// recorded as granted, because removing it is a separate decision.
func (t task) cancel(ctx context.Context) {
	remote, err := repository.LookupInstalled(ctx, t.s.provider, t.token, t.row.GithubInstallationID, t.row.GithubRepoID, t.row.OwnerName, t.row.RepoName)
	if err != nil || remote.Permission < repository.Admin {
		t.record(ctx, "unknown", 0)
		return
	}
	t.row.OwnerName, t.row.RepoName = remote.Owner, remote.Name
	if !t.row.ProviderInvitationID.Valid {
		if ok, err := t.sufficient(ctx); err != nil {
			t.record(ctx, "unknown", 0)
			return
		} else if ok {
			t.record(ctx, "granted", 0)
			return
		}
		providerID, err := t.s.provider.PendingInvitation(ctx, t.token, t.row.OwnerName, t.row.RepoName, t.invitation.GithubUserID)
		if err != nil || (providerID == 0 && time.Since(t.row.AttemptedAt.Time) < attemptSettled) {
			t.record(ctx, "unknown", 0)
			return
		}
		if providerID == 0 {
			t.record(ctx, "revoked", 0)
			return
		}
		t.row.ProviderInvitationID = pgtype.Int8{Int64: providerID, Valid: true}
	}
	err = t.s.provider.CancelInvitation(ctx, t.token, t.row.OwnerName, t.row.RepoName, t.row.ProviderInvitationID.Int64)
	if err == nil {
		t.record(ctx, "revoked", 0)
		return
	}
	if errors.Is(err, apperr.ProviderNotFound) {
		if ok, err := t.sufficient(ctx); err == nil {
			if ok {
				t.record(ctx, "granted", 0)
			} else {
				t.record(ctx, "revoked", 0)
			}
			return
		}
	}
	t.record(ctx, "unknown", 0)
}

// Revoke blocks acceptance first and then withdraws open GitHub invitations. Repeating it retries unresolved withdrawals.
func (s *Service) Revoke(ctx context.Context, actor, workspaceID, id uuid.UUID) (Invitation, error) {
	var invitation sqlc.GetInvitationRow
	err := s.locked(ctx, workspaceID, func(q *sqlc.Queries) error {
		actorRole, err := role(ctx, q, workspaceID, actor)
		if err != nil {
			return err
		}
		if !workspace.CanUpdateSettings(actorRole) {
			return apperr.ErrForbidden
		}
		row, err := q.LockInvitation(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && row.WorkspaceID != workspaceID) {
			return apperr.ErrNotFound
		}
		if err != nil {
			return err
		}
		invitation = sqlc.GetInvitationRow(row)
		if !canInvite(actorRole, invitation.Role) {
			return apperr.ErrForbidden
		}
		if invitation.Status == "revoked" {
			return nil
		}
		if invitation.Status != "pending" {
			return errNotPending
		}
		if err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{ID: id, Status: "revoked"}); err != nil {
			return err
		}
		if err := q.RevokeUnattemptedRepositories(ctx, id); err != nil {
			return err
		}
		return activity.Record(ctx, q, activity.Entry{Workspace: workspaceID, Actor: actor, Action: "invitation.revoked", ResourceType: "invitation", Resource: id,
			Outcome: "success", Metadata: map[string]string{"username": invitation.GithubUsername, "role": invitation.Role}})
	})
	if err != nil {
		return Invitation{}, err
	}
	s.withdraw(ctx, actor, invitation)
	return s.finished(ctx, id)
}

func (s *Service) withdraw(ctx context.Context, actor uuid.UUID, invitation sqlc.GetInvitationRow) {
	deadline := time.Now().Add(8 * time.Second)
	if limit, ok := ctx.Deadline(); ok {
		deadline = limit.Add(-recordReserve)
	}
	ctx, cancel := context.WithDeadline(context.WithoutCancel(ctx), deadline)
	defer cancel()
	rows, err := s.queries.ListInvitationRepositories(ctx, []uuid.UUID{invitation.ID})
	if err != nil {
		return
	}
	rows = slices.DeleteFunc(rows, func(row sqlc.ListInvitationRepositoriesRow) bool {
		return row.State != "pending" && row.State != "unknown"
	})
	if len(rows) == 0 {
		return
	}
	// The revocation already took effect, so a missing token only leaves the withdrawals unresolved.
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return
	}
	var group errgroup.Group
	group.SetLimit(parallelInvites)
	for _, row := range rows {
		group.Go(func() error {
			if ctx.Err() == nil {
				task{s: s, actor: actor, token: token, invitation: invitation, row: row}.cancel(ctx)
			}
			return nil
		})
	}
	_ = group.Wait()
}

// Accept adds the invited GitHub identity as a member after GitHub confirms the requested access with the invitee's own token.
func (s *Service) Accept(ctx context.Context, actor uuid.UUID, githubID int64, id uuid.UUID) (Member, error) {
	invitation, err := s.queries.GetInvitation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && invitation.GithubUserID != githubID) {
		return Member{}, apperr.ErrNotFound
	}
	if err != nil {
		return Member{}, err
	}
	if invitation.Status == "accepted" {
		// A repeated request after a lost response returns the membership while it still exists.
		member, err := getMember(ctx, s.queries, invitation.WorkspaceID, actor)
		if errors.Is(err, apperr.ErrNotFound) {
			return Member{}, errNotPending
		}
		return member, err
	}
	if invitation.Status != "pending" {
		return Member{}, errNotPending
	}
	rows, err := s.queries.ListInvitationRepositories(ctx, []uuid.UUID{id})
	if err != nil {
		return Member{}, err
	}
	token, err := s.tokens.GitHubToken(ctx, actor)
	if err != nil {
		return Member{}, err
	}
	group, checks := errgroup.WithContext(ctx)
	group.SetLimit(parallelChecks)
	for _, row := range rows {
		group.Go(func() error {
			if !row.Usable {
				return errAccessRequired
			}
			remote, err := repository.LookupInstalled(checks, s.provider, token, row.GithubInstallationID, row.GithubRepoID, row.OwnerName, row.RepoName)
			if errors.Is(err, apperr.ErrNotFound) || (err == nil && remote.Permission < needed(row.RequestedPermission)) {
				return errAccessRequired
			}
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return Member{}, err
	}
	var result Member
	err = s.locked(ctx, invitation.WorkspaceID, func(q *sqlc.Queries) error {
		current, err := q.LockInvitation(ctx, id)
		if err != nil {
			return err
		}
		if current.Status != "pending" {
			return errNotPending
		}
		inviterRole, err := role(ctx, q, current.WorkspaceID, current.InvitedBy)
		if errors.Is(err, apperr.ErrNotFound) || (err == nil && !canInvite(inviterRole, current.Role)) {
			return errInviter
		}
		if err != nil {
			return err
		}
		currentRepositories, err := q.LockInvitationRepositories(ctx, id)
		if err != nil {
			return err
		}
		if len(currentRepositories) != len(rows) || len(currentRepositories) == 0 {
			return errAccessRequired
		}
		for i, row := range currentRepositories {
			if !row.Usable || row.RepositoryID != rows[i].RepositoryID || row.GithubInstallationID != rows[i].GithubInstallationID {
				return errAccessRequired
			}
		}
		added, err := q.AddMember(ctx, sqlc.AddMemberParams{WorkspaceID: current.WorkspaceID, UserID: actor, Role: current.Role})
		if err != nil {
			return err
		}
		if added == 0 {
			return errAlreadyMember
		}
		for _, row := range rows {
			if err := q.SetInvitationRepository(ctx, sqlc.SetInvitationRepositoryParams{State: "granted", InvitationID: id, RepositoryID: row.RepositoryID}); err != nil {
				return err
			}
		}
		if err := q.SetInvitationStatus(ctx, sqlc.SetInvitationStatusParams{ID: id, Status: "accepted"}); err != nil {
			return err
		}
		if err := q.BumpMembershipEpoch(ctx, []uuid.UUID{current.WorkspaceID}); err != nil {
			return err
		}
		if err := activity.Record(ctx, q, activity.Entry{Workspace: current.WorkspaceID, Actor: actor, Action: "member.joined", ResourceType: "member", Resource: actor,
			Outcome: "success", Metadata: map[string]string{"username": current.GithubUsername, "role": current.Role}}); err != nil {
			return err
		}
		result, err = getMember(ctx, q, current.WorkspaceID, actor)
		return err
	})
	if err == nil {
		s.notifyWorkspaceChanged(invitation.WorkspaceID)
	}
	return result, err
}
