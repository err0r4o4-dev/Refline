package repository

import (
	"context"
	"sync"
	"testing"

	"refline/backend/internal/apperr"
)

type countingProvider struct {
	mutex      sync.Mutex // LookupInstalled reads GitHub in parallel
	calls      int
	permission Permission
	fail       error
	tokens     []string
}

func (p *countingProvider) take(token string) error {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.calls++
	p.tokens = append(p.tokens, token)
	err := p.fail
	p.fail = nil
	return err
}

func (p *countingProvider) remote() Remote {
	return Remote{ID: 101, Owner: "acme", Name: "api", Permission: p.permission}
}

func (p *countingProvider) Installations(_ context.Context, token string) ([]int64, error) {
	return []int64{11}, p.take(token)
}

func (p *countingProvider) InstallationRepositories(_ context.Context, token string, _ int64, _ int) ([]Remote, bool, error) {
	return []Remote{p.remote()}, false, p.take(token)
}

func (p *countingProvider) Repository(_ context.Context, token, _, _ string) (Remote, error) {
	return p.remote(), p.take(token)
}

func (p *countingProvider) Branches(_ context.Context, token, _, _ string, _ int, _ bool) ([]RemoteBranch, bool, error) {
	return nil, false, p.take(token)
}

func lookupTwice(t *testing.T, ctx context.Context, between func()) (*countingProvider, Remote) {
	t.Helper()
	counting := &countingProvider{permission: Push}
	look := func() Remote {
		remote, err := LookupInstalled(ctx, counting, "token", 11, 101, "acme", "api")
		if err != nil {
			t.Fatal(err)
		}
		return remote
	}
	look()
	if between != nil {
		counting.permission = Pull
		between()
	}
	return counting, look()
}

func TestLookupMemoReusesSuccess(t *testing.T) {
	if counting, _ := lookupTwice(t, WithLookupMemo(context.Background()), nil); counting.calls != 3 {
		t.Fatalf("calls = %d, want 3", counting.calls)
	}
}

func TestLookupMemoIsOptIn(t *testing.T) {
	if counting, _ := lookupTwice(t, context.Background(), nil); counting.calls != 6 {
		t.Fatalf("calls = %d, want 6", counting.calls)
	}
}

func TestForgetLookupsReadsAgain(t *testing.T) {
	ctx := WithLookupMemo(context.Background())
	counting, remote := lookupTwice(t, ctx, func() { ForgetLookups(ctx) })
	if counting.calls != 6 || remote.Permission != Pull {
		t.Fatalf("calls = %d, permission = %d", counting.calls, remote.Permission)
	}
	ForgetLookups(context.Background()) // Without a memo this does nothing.
}

func TestForgetLookupsDropsReadsThatStartedEarlier(t *testing.T) {
	ctx := WithLookupMemo(context.Background())
	read := func(value string, during func()) string {
		got, err := remember(ctx, "access", func() (string, error) { during(); return value, nil })
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	read("old", func() { ForgetLookups(ctx) })
	if got := read("new", func() {}); got != "new" {
		t.Fatalf("access = %q, want the answer from after the reset", got)
	}
}

func TestLookupMemoSkipsErrorsAndTokens(t *testing.T) {
	ctx := WithLookupMemo(context.Background())
	counting := &countingProvider{permission: Push, fail: apperr.ProviderUnavailable}
	provider := memoized(counting)
	if _, err := provider.Repository(ctx, "one", "acme", "api"); err == nil {
		t.Fatal("expected the first failure")
	}
	for _, token := range []string{"one", "one", "two"} {
		if _, err := provider.Repository(ctx, token, "acme", "api"); err != nil {
			t.Fatal(err)
		}
	}
	if counting.calls != 3 || counting.tokens[2] != "two" {
		t.Fatalf("calls = %d, tokens = %v", counting.calls, counting.tokens)
	}
}
