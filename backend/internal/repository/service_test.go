package repository

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
)

func TestCursorPosition(t *testing.T) {
	want := position{installation: 42, page: 3, offset: 99}
	if got, err := parsePosition(want.String()); err != nil || got != want {
		t.Fatalf("position = %+v, %v", got, err)
	}
	for _, value := range []string{"1", "1.1", "1.0.0", "-1.1.0", "1.1.100", "1.1.-1", "1.1.0x", "01.1.0", "1.1.0.0", "99999999999999999999.1.0"} {
		if _, err := parsePosition(value); err == nil {
			t.Errorf("cursor %q accepted", value)
		}
	}
}

type authorProvider struct {
	Provider
	calls atomic.Int32
	fail  bool
}

func (p *authorProvider) CommitAuthor(_ context.Context, _, _, _, sha string) (*CommitAuthor, error) {
	p.calls.Add(1)
	if p.fail {
		return nil, apperr.ProviderUnavailable
	}
	return &CommitAuthor{Name: "author of " + sha}, nil
}

func TestBranchAuthorsAreReadOncePerCommit(t *testing.T) {
	provider := &authorProvider{fail: true}
	s := &Service{provider: provider}
	list := func(repository int64) []RemoteBranch {
		items := []RemoteBranch{{Name: "a", SHA: "1"}, {Name: "b", SHA: "1"}, {Name: "c", SHA: "2"}}
		s.attachAuthors(context.Background(), "token", Remote{ID: repository, Owner: "acme", Name: "api"}, items)
		return items
	}
	if items := list(101); items[0].Author != nil || provider.calls.Load() != 2 {
		t.Fatalf("a failed lookup leaves the author empty: %+v after %d calls", items, provider.calls.Load())
	}
	provider.fail = false
	for range 2 {
		items := list(101)
		if items[0].Author.Name != "author of 1" || items[1].Author.Name != "author of 1" || items[2].Author.Name != "author of 2" {
			t.Fatalf("authors: %+v", items)
		}
	}
	if got := provider.calls.Load(); got != 4 {
		t.Fatalf("two commits need two successful lookups, got %d calls in total", got)
	}
	list(202)
	if got := provider.calls.Load(); got != 6 {
		t.Fatalf("another repository must not reuse authors, got %d calls", got)
	}
}

// meetingProvider answers only when the repository and installation reads are in flight together.
type meetingProvider struct {
	Provider
	met sync.WaitGroup
}

func (p *meetingProvider) meet() error {
	p.met.Done()
	done := make(chan struct{})
	go func() { p.met.Wait(); close(done) }()
	select {
	case <-done:
		return nil
	case <-time.After(time.Second):
		return apperr.ProviderUnavailable
	}
}

func (p *meetingProvider) Repository(context.Context, string, string, string) (Remote, error) {
	return Remote{ID: 101, Permission: Push}, p.meet()
}

func (p *meetingProvider) Installations(context.Context, string) ([]int64, error) {
	return []int64{11}, p.meet()
}

func (p *meetingProvider) InstallationRepositories(context.Context, string, int64, int) ([]Remote, bool, error) {
	return []Remote{{ID: 101, Permission: Admin}}, false, nil
}

func TestLookupInstalledReadsInParallel(t *testing.T) {
	provider := &meetingProvider{}
	provider.met.Add(2)
	remote, err := LookupInstalled(context.Background(), provider, "token", 11, 101, "acme", "api")
	if err != nil || remote.Permission != Push {
		t.Fatalf("got %+v, %v; the weaker permission must win", remote, err)
	}
}

// roundProvider answers only when the installation list and every scan are in flight together.
type roundProvider struct {
	meetingProvider
	installations []int64
	listErr       error
	scan          func(ctx context.Context, installation int64) ([]Remote, error)
}

func newRound(calls int, installations []int64, listErr error, scan func(context.Context, int64) ([]Remote, error)) *roundProvider {
	provider := &roundProvider{installations: installations, listErr: listErr, scan: scan}
	provider.met.Add(calls)
	return provider
}

func (p *roundProvider) Installations(context.Context, string) ([]int64, error) {
	if err := p.meet(); err != nil {
		return nil, err
	}
	return p.installations, p.listErr
}

func (p *roundProvider) InstallationRepositories(ctx context.Context, _ string, installation int64, _ int) ([]Remote, bool, error) {
	if err := p.meet(); err != nil {
		return nil, false, err
	}
	remotes, err := p.scan(ctx, installation)
	return remotes, false, err
}

func scanFinds(context.Context, int64) ([]Remote, error) {
	return []Remote{{ID: 101, Permission: Pull}}, nil
}

func scanFails(context.Context, int64) ([]Remote, error) { return nil, apperr.ProviderUnavailable }

// scanHangs answers only when the caller gives up.
func scanHangs(ctx context.Context, _ int64) ([]Remote, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return nil, errors.New("the scan was not cancelled")
	}
}

func TestLookupInstallationReadsInParallel(t *testing.T) {
	remote, err := LookupInstallation(context.Background(), newRound(2, []int64{11}, nil, scanFinds), "token", 11, 101)
	if err != nil || remote.ID != 101 {
		t.Fatalf("got %+v, %v", remote, err)
	}
}

func TestLookupInstallationIgnoresUnlistedScan(t *testing.T) {
	for name, scan := range map[string]func(context.Context, int64) ([]Remote, error){"found": scanFinds, "failed": scanFails, "slow": scanHangs} {
		started := time.Now()
		remote, err := LookupInstallation(context.Background(), newRound(2, []int64{12}, nil, scan), "token", 11, 101)
		if !errors.Is(err, apperr.ErrNotFound) || remote != (Remote{}) {
			t.Errorf("%s: got %+v, %v, want not found", name, remote, err)
		}
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Errorf("%s: waited %s for a scan that cannot count", name, elapsed)
		}
	}
}

func TestLookupInstallationReportsListFailure(t *testing.T) {
	for name, scan := range map[string]func(context.Context, int64) ([]Remote, error){"found": scanFinds, "slow": scanHangs} {
		started := time.Now()
		remote, err := LookupInstallation(context.Background(), newRound(2, nil, apperr.ProviderRateLimited, scan), "token", 11, 101)
		if !errors.Is(err, apperr.ProviderRateLimited) || remote != (Remote{}) {
			t.Errorf("%s: got %+v, %v, want the list failure", name, remote, err)
		}
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Errorf("%s: waited %s after the list failed", name, elapsed)
		}
	}
}

type fixedToken struct{}

func (fixedToken) GitHubToken(context.Context, uuid.UUID) (string, error) { return "token", nil }

func TestInstalledRemotesNeedsListedInstallation(t *testing.T) {
	row := func(installation, repository int64) sqlc.ListRepositoriesByIDRow {
		return sqlc.ListRepositoriesByIDRow{ID: uuid.New(), GithubInstallationID: installation, GithubRepoID: repository, State: "active"}
	}
	first, second := row(11, 101), row(12, 102)
	// Installation 11 always answers. The case decides what 12 does and which installations are listed.
	check := func(listed []int64, listErr error, other func(context.Context, int64) ([]Remote, error)) (map[uuid.UUID]Remote, error, error) {
		t.Helper()
		provider := newRound(3, listed, listErr, func(ctx context.Context, installation int64) ([]Remote, error) {
			if installation == 12 {
				return other(ctx, installation)
			}
			return []Remote{{ID: 101, Permission: Pull}, {ID: 102, Permission: Pull}}, nil
		})
		s := &Service{queries: sqlc.New(epochDB{unmanaged}), provider: provider, tokens: fixedToken{}}
		started := time.Now()
		remotes, failed, err := s.installedRemotes(context.Background(), uuid.New(), uuid.New(), []sqlc.ListRepositoriesByIDRow{first, second})
		if elapsed := time.Since(started); elapsed > 2*time.Second {
			t.Errorf("waited %s for a scan that cannot count", elapsed)
		}
		return remotes, failed, err
	}
	finds := func(context.Context, int64) ([]Remote, error) { return []Remote{{ID: 102, Permission: Pull}}, nil }
	denied := func(context.Context, int64) ([]Remote, error) { return nil, auth.ErrGitHubAuthorization }
	both := []int64{11, 12}

	if remotes, failed, err := check(both, nil, finds); err != nil || failed != nil || len(remotes) != 2 || remotes[second.ID].ID != 102 {
		t.Errorf("both listed: %+v, %v, %v", remotes, failed, err)
	}
	for name, other := range map[string]func(context.Context, int64) ([]Remote, error){"found": finds, "failed": scanFails, "unauthorized": denied, "slow": scanHangs} {
		remotes, failed, err := check([]int64{11}, nil, other)
		if _, ok := remotes[first.ID]; err != nil || failed != nil || len(remotes) != 1 || !ok {
			t.Errorf("unlisted and %s: %+v, %v, %v", name, remotes, failed, err)
		}
	}
	none := func(context.Context, int64) ([]Remote, error) { return []Remote{{ID: 102, Permission: None}}, nil }
	remotes, failed, err := check(both, nil, none)
	if _, ok := remotes[first.ID]; err != nil || failed != nil || len(remotes) != 1 || !ok {
		t.Errorf("a repository without permission must be left out: %+v, %v, %v", remotes, failed, err)
	}
	remotes, failed, err = check(both, nil, scanFails)
	if _, ok := remotes[first.ID]; err != nil || !errors.Is(failed, apperr.ProviderUnavailable) || len(remotes) != 1 || !ok {
		t.Errorf("a failed scan must keep the other results: %+v, %v, %v", remotes, failed, err)
	}
	if remotes, _, err := check(both, nil, denied); !errors.Is(err, auth.ErrGitHubAuthorization) || remotes != nil {
		t.Errorf("a listed scan without authorization: %+v, %v", remotes, err)
	}
	if remotes, _, err := check(nil, apperr.ProviderRateLimited, denied); !errors.Is(err, apperr.ProviderRateLimited) || remotes != nil {
		t.Errorf("the list failure comes first: %+v, %v", remotes, err)
	}
}
