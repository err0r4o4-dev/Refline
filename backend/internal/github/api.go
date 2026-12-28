package github

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	gh "github.com/google/go-github/v93/github"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/repository"
)

// API calls GitHub with user access tokens. It holds no credentials of its own.
type API struct {
	client *http.Client
	limits *cooldown
}

func NewAPI() *API {
	return &API{limits: newCooldown(), client: &http.Client{Timeout: 6 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		// GitHub redirects renamed repositories on the same host. The token must never follow a redirect elsewhere.
		if len(via) >= 3 || r.URL.Scheme != "https" || r.URL.Host != "api.github.com" {
			return errors.New("provider redirect rejected")
		}
		return nil
	}}}
}

func (a *API) as(token string) (*gh.Client, error) {
	limited := *a.client
	limited.Transport = limitTransport{base: a.client.Transport, limits: a.limits, key: sha256.Sum256([]byte(token))}
	client, err := gh.NewClient(gh.WithHTTPClient(&limited), gh.WithAuthToken(token))
	if err != nil {
		return nil, apperr.ProviderUnavailable
	}
	return client, nil
}

// failure keeps only the kind of a GitHub error, because error text can contain request details.
func failure(err error) error {
	if err == nil {
		return nil
	}
	var primary *gh.RateLimitError
	var secondary *gh.AbuseRateLimitError
	if errors.Is(err, apperr.ProviderRateLimited) || errors.As(err, &primary) || errors.As(err, &secondary) {
		return apperr.ProviderRateLimited
	}
	var response *gh.ErrorResponse
	if errors.As(err, &response) && response.Response != nil {
		switch status := response.Response.StatusCode; {
		case status == http.StatusUnauthorized:
			return auth.ErrGitHubAuthorization
		case status == http.StatusForbidden || status == http.StatusUnavailableForLegalReasons:
			return apperr.ProviderDenied
		case status == http.StatusNotFound:
			return apperr.ProviderNotFound
		case status == http.StatusTooManyRequests:
			return apperr.ProviderRateLimited
		case status >= 400 && status < 500 && status != http.StatusRequestTimeout:
			return apperr.ProviderRejected
		}
	}
	return apperr.ProviderUnavailable
}

func (a *API) Installations(ctx context.Context, token string) ([]int64, error) {
	client, err := a.as(token)
	if err != nil {
		return nil, err
	}
	var ids []int64
	options := &gh.ListOptions{PerPage: 100, Page: 1}
	for {
		installations, response, err := client.Apps.ListUserInstallations(ctx, options)
		if err != nil {
			return nil, failure(err)
		}
		for _, installation := range installations {
			if installation.SuspendedAt == nil && installation.GetID() > 0 {
				ids = append(ids, installation.GetID())
			}
		}
		if response.NextPage == 0 {
			return ids, nil
		}
		if options.Page >= 5 {
			return nil, apperr.ProviderUnavailable
		}
		options.Page = response.NextPage
	}
}

func (a *API) InstallationRepositories(ctx context.Context, token string, installation int64, page int) ([]repository.Remote, bool, error) {
	client, err := a.as(token)
	if err != nil {
		return nil, false, err
	}
	list, response, err := client.Apps.ListUserRepos(ctx, installation, &gh.ListOptions{PerPage: repository.PageSize, Page: page})
	if err != nil {
		return nil, false, failure(err)
	}
	remotes := make([]repository.Remote, 0, len(list.Repositories))
	for _, item := range list.Repositories {
		remotes = append(remotes, remote(item))
	}
	return remotes, response.NextPage != 0, nil
}

func remote(item *gh.Repository) repository.Remote {
	permission := repository.None
	if granted := item.Permissions; granted != nil {
		switch {
		case granted.GetAdmin():
			permission = repository.Admin
		case granted.GetPush() || granted.GetMaintain():
			permission = repository.Push
		case granted.GetPull() || granted.GetTriage():
			permission = repository.Pull
		}
	}
	return repository.Remote{ID: item.GetID(), Owner: item.GetOwner().GetLogin(), Name: item.GetName(), DefaultBranch: item.GetDefaultBranch(),
		Organization: item.GetOwner().GetType() == "Organization", Permission: permission}
}

func (a *API) Repository(ctx context.Context, token, owner, name string) (repository.Remote, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.Remote{}, err
	}
	item, _, err := client.Repositories.Get(ctx, owner, name)
	if err != nil {
		return repository.Remote{}, failure(err)
	}
	return remote(item), nil
}

func (a *API) Branches(ctx context.Context, token, owner, name string, page int, protected bool) ([]repository.RemoteBranch, bool, error) {
	client, err := a.as(token)
	if err != nil {
		return nil, false, err
	}
	options := &gh.BranchListOptions{ListOptions: gh.ListOptions{PerPage: repository.PageSize, Page: page}}
	if protected {
		options.Protected = &protected
	}
	list, response, err := client.Repositories.ListBranches(ctx, owner, name, options)
	if err != nil {
		return nil, false, failure(err)
	}
	branches := make([]repository.RemoteBranch, 0, len(list))
	for _, item := range list {
		branches = append(branches, repository.RemoteBranch{Name: item.GetName(), SHA: item.GetCommit().GetSHA(), Protected: item.GetProtected()})
	}
	return branches, response.NextPage != 0, nil
}

// CommitAuthor returns the GitHub login of the commit author, or the Git author name when no account is linked.
func (a *API) CommitAuthor(ctx context.Context, token, owner, name, sha string) (*repository.CommitAuthor, error) {
	client, err := a.as(token)
	if err != nil {
		return nil, err
	}
	commit, _, err := client.Repositories.GetCommit(ctx, owner, name, sha, &gh.ListOptions{PerPage: 1, Page: 1})
	if err != nil {
		return nil, failure(err)
	}
	author := &repository.CommitAuthor{Name: commit.GetAuthor().GetLogin()}
	if author.Name == "" {
		author.Name = commit.GetCommit().GetAuthor().GetName()
	} else if avatar := commit.GetAuthor().GetAvatarURL(); strings.HasPrefix(avatar, "https://") {
		author.AvatarURL = &avatar
	}
	if author.Name == "" {
		return nil, nil
	}
	return author, nil
}

func refSHA(ref *gh.Reference, branch string) (string, error) {
	if ref == nil || ref.GetRef() != "refs/heads/"+branch || ref.Object == nil || ref.Object.GetType() != "commit" {
		return "", apperr.ProviderUnavailable
	}
	sha := ref.Object.GetSHA()
	if _, err := hex.DecodeString(sha); err != nil || len(sha) != 40 || sha != strings.ToLower(sha) {
		return "", apperr.ProviderUnavailable
	}
	return sha, nil
}

// BranchRef resolves an exact branch ref, including its commit SHA.
func (a *API) BranchRef(ctx context.Context, token, owner, repo, branch string) (string, error) {
	client, err := a.as(token)
	if err != nil {
		return "", err
	}
	ref, _, err := client.Git.GetRef(ctx, owner, repo, "heads/"+branch)
	if err != nil {
		return "", failure(err)
	}
	return refSHA(ref, branch)
}

// CreateBranchRef uses GitHub's create-only endpoint. A malformed success is uncertain.
func (a *API) CreateBranchRef(ctx context.Context, token, owner, repo, branch, sha string) (string, error) {
	client, err := a.as(token)
	if err != nil {
		return "", err
	}
	ref, response, err := client.Git.CreateRef(ctx, owner, repo, gh.CreateRef{Ref: "refs/heads/" + branch, SHA: sha})
	if err != nil {
		return "", failure(err)
	}
	got, err := refSHA(ref, branch)
	if err != nil || response == nil || response.StatusCode != http.StatusCreated || got != sha {
		return "", apperr.ProviderUnavailable
	}
	return got, nil
}

// User resolves a username to its current stable identity.
func (a *API) User(ctx context.Context, token, username string) (int64, string, error) {
	client, err := a.as(token)
	if err != nil {
		return 0, "", err
	}
	user, _, err := client.Users.Get(ctx, username)
	if err != nil {
		return 0, "", failure(err)
	}
	if user.GetType() != "User" {
		return 0, "", apperr.ProviderNotFound
	}
	return user.GetID(), user.GetLogin(), nil
}

// UserPermission returns another user's effective permission.
func (a *API) UserPermission(ctx context.Context, token, owner, name, username string) (repository.Permission, error) {
	client, err := a.as(token)
	if err != nil {
		return repository.None, err
	}
	level, _, err := client.Repositories.GetPermissionLevel(ctx, owner, name, username)
	if err != nil {
		return repository.None, failure(err)
	}
	switch level.GetPermission() {
	case "admin":
		return repository.Admin, nil
	case "write":
		return repository.Push, nil
	case "read":
		return repository.Pull, nil
	}
	return repository.None, nil
}

// Invite returns the invitation ID, or zero when GitHub granted access without an invitation.
// The permission is empty for personal repositories, where GitHub does not accept one.
func (a *API) Invite(ctx context.Context, token, owner, name, username, permission string) (int64, error) {
	client, err := a.as(token)
	if err != nil {
		return 0, err
	}
	var request gh.AddCollaboratorRequest
	if permission != "" {
		request.Permission = &permission
	}
	invitation, _, err := client.Repositories.AddCollaborator(ctx, owner, name, username, request)
	if err != nil {
		return 0, failure(err)
	}
	return invitation.GetID(), nil
}

func (a *API) CancelInvitation(ctx context.Context, token, owner, name string, invitation int64) error {
	client, err := a.as(token)
	if err != nil {
		return err
	}
	_, err = client.Repositories.DeleteInvitation(ctx, owner, name, invitation)
	return failure(err)
}

func (a *API) RemoveCollaborator(ctx context.Context, token, owner, name, username string) error {
	client, err := a.as(token)
	if err != nil {
		return err
	}
	_, err = client.Repositories.RemoveCollaborator(ctx, owner, name, username)
	return failure(err)
}

func (a *API) IsCollaborator(ctx context.Context, token, owner, name, username string) (bool, error) {
	client, err := a.as(token)
	if err != nil {
		return false, err
	}
	ok, _, err := client.Repositories.IsCollaborator(ctx, owner, name, username)
	if err != nil {
		mapped := failure(err)
		if errors.Is(mapped, apperr.ProviderNotFound) {
			return false, nil
		}
		return false, mapped
	}
	return ok, nil
}

// PendingInvitation returns the open invitation for a user, or zero when none exists.
func (a *API) PendingInvitation(ctx context.Context, token, owner, name string, user int64) (int64, error) {
	client, err := a.as(token)
	if err != nil {
		return 0, err
	}
	options := &gh.ListOptions{PerPage: 100, Page: 1}
	for {
		list, response, err := client.Repositories.ListInvitations(ctx, owner, name, options)
		if err != nil {
			return 0, failure(err)
		}
		for _, item := range list {
			if item.GetInvitee().GetID() == user && !item.GetExpired() {
				return item.GetID(), nil
			}
		}
		if response.NextPage == 0 {
			return 0, nil
		}
		if options.Page >= 10 {
			return 0, apperr.ProviderUnavailable
		}
		options.Page = response.NextPage
	}
}

// Collaborators includes direct collaborators and effective organization/team grants.
func (a *API) Collaborators(ctx context.Context, token, owner, name string, page int) ([]repository.Collaborator, bool, error) {
	client, err := a.as(token)
	if err != nil {
		return nil, false, err
	}
	users, response, err := client.Repositories.ListCollaborators(ctx, owner, name, &gh.ListCollaboratorsOptions{Affiliation: "all", ListOptions: gh.ListOptions{PerPage: repository.PageSize, Page: page}})
	if err != nil {
		return nil, false, failure(err)
	}
	result := make([]repository.Collaborator, 0, len(users))
	for _, user := range users {
		if user.GetType() == "Bot" {
			continue
		}
		permission := repository.None
		if granted := user.Permissions; granted != nil {
			switch {
			case granted.GetAdmin():
				permission = repository.Admin
			case granted.GetPush() || granted.GetMaintain():
				permission = repository.Push
			case granted.GetPull() || granted.GetTriage():
				permission = repository.Pull
			}
		}
		result = append(result, repository.Collaborator{ID: user.GetID(), Username: user.GetLogin(), AvatarURL: user.GetAvatarURL(), Permission: permission})
	}
	return result, response.NextPage != 0, nil
}
