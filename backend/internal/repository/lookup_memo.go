package repository

import (
	"context"
	"fmt"
	"sync"
)

type memoKey struct{}

// lookupMemo holds successful access lookups for one request. It lives in the request context, never across requests.
type lookupMemo struct {
	mutex  sync.Mutex
	values map[string]any
	resets int
}

// WithLookupMemo lets LookupInstalled reuse its GitHub reads within one request.
// Call ForgetLookups before a recheck that must see the current permissions.
func WithLookupMemo(ctx context.Context) context.Context {
	return context.WithValue(ctx, memoKey{}, &lookupMemo{values: map[string]any{}})
}

// ForgetLookups makes the next lookup read GitHub again.
func ForgetLookups(ctx context.Context) {
	if memo, ok := ctx.Value(memoKey{}).(*lookupMemo); ok {
		memo.mutex.Lock()
		clear(memo.values)
		memo.resets++
		memo.mutex.Unlock()
	}
}

func remember[T any](ctx context.Context, key string, read func() (T, error)) (T, error) {
	memo, ok := ctx.Value(memoKey{}).(*lookupMemo)
	if !ok {
		return read()
	}
	memo.mutex.Lock()
	stored, found := memo.values[key]
	resets := memo.resets
	memo.mutex.Unlock()
	if found {
		return stored.(T), nil
	}
	value, err := read()
	if err == nil {
		memo.mutex.Lock()
		if memo.resets == resets { // An answer from before a reset can be out of date.
			memo.values[key] = value
		}
		memo.mutex.Unlock()
	}
	return value, err
}

type memoProvider struct{ Provider }

func memoized(provider Provider) Provider { return memoProvider{provider} }

func (p memoProvider) Installations(ctx context.Context, token string) ([]int64, error) {
	return remember(ctx, fmt.Sprintf("installations %q", token), func() ([]int64, error) { return p.Provider.Installations(ctx, token) })
}

type repositoryPage struct {
	remotes []Remote
	more    bool
}

func (p memoProvider) InstallationRepositories(ctx context.Context, token string, installation int64, page int) ([]Remote, bool, error) {
	result, err := remember(ctx, fmt.Sprintf("repositories %q %d %d", token, installation, page), func() (repositoryPage, error) {
		remotes, more, err := p.Provider.InstallationRepositories(ctx, token, installation, page)
		return repositoryPage{remotes, more}, err
	})
	return result.remotes, result.more, err
}

func (p memoProvider) Repository(ctx context.Context, token, owner, name string) (Remote, error) {
	return remember(ctx, fmt.Sprintf("repository %q %q %q", token, owner, name), func() (Remote, error) { return p.Provider.Repository(ctx, token, owner, name) })
}
