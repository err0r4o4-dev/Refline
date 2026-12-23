package repository

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"refline/backend/internal/apperr"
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
