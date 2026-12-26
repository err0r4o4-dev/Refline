package repository

import (
	"context"

	"github.com/google/uuid"
)

// Permission is a user's effective GitHub repository access, ordered by strength.
type Permission int

const (
	None Permission = iota
	Pull
	Push
	Admin
)

// Remote is a repository as GitHub reports it to the current user.
type Remote struct {
	ID            int64
	Owner         string
	Name          string
	DefaultBranch string
	Organization  bool
	Permission    Permission
}

type RemoteBranch struct {
	Name      string        `json:"name"`
	SHA       string        `json:"sha"`
	Protected bool          `json:"protected"`
	Author    *CommitAuthor `json:"author"`
}

// CommitAuthor is the author of a branch's latest commit. GitHub does not record who created a branch.
type CommitAuthor struct {
	Name      string  `json:"name"`
	AvatarURL *string `json:"avatar_url"`
}

// CommitAuthors is an optional Provider capability. Lookups are best effort: a missing SHA is simply absent.
type CommitAuthors interface {
	CommitAuthor(ctx context.Context, token, owner, name, sha string) (*CommitAuthor, error)
}

// PageSize is the provider page size. Cursors address positions inside provider pages.
const PageSize = 100

// Provider performs GitHub requests with a user access token, so GitHub limits every call to what both the
// user and the App may do. Failures are apperr.Provider values or auth.ErrGitHubAuthorization.
type Provider interface {
	// Installations returns IDs of unsuspended App installations the user can access.
	Installations(ctx context.Context, token string) ([]int64, error)
	// InstallationRepositories returns one page and whether another page exists.
	InstallationRepositories(ctx context.Context, token string, installation int64, page int) ([]Remote, bool, error)
	Repository(ctx context.Context, token, owner, name string) (Remote, error)
	// Branches returns one page and whether another page exists. protected leaves out branches that no GitHub rule covers.
	Branches(ctx context.Context, token, owner, name string, page int, protected bool) ([]RemoteBranch, bool, error)
}

type TokenSource interface {
	GitHubToken(ctx context.Context, user uuid.UUID) (string, error)
}
