package repository

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"refline/backend/internal/apperr"
	"refline/backend/internal/auth"
	"refline/backend/internal/database/sqlc"
)

func remotesOf(refs ...accessRef) map[accessRef]Remote {
	found := make(map[accessRef]Remote, len(refs))
	for _, ref := range refs {
		found[ref] = Remote{ID: ref.repository, Permission: Pull}
	}
	return found
}

func TestAccessCacheReuse(t *testing.T) {
	c := newAccessCache(time.Minute)
	t0 := time.Unix(1000, 0)
	clock := t0
	c.now = func() time.Time { return clock }
	actor, ws, ref := uuid.New(), uuid.New(), accessRef{11, 101}
	c.put(actor, ws, c.generation(ws), 3, t0, remotesOf(ref), nil)

	clock = t0.Add(59 * time.Second)
	got, ok := c.get(actor, ws, 3, []accessRef{ref})
	if !ok || len(got) != 1 || got[ref].ID != 101 {
		t.Fatalf("a recent check is reusable: %v, %v", got, ok)
	}
	got[ref] = Remote{ID: 999, Permission: Admin}
	delete(got, ref)
	if again, ok := c.get(actor, ws, 3, []accessRef{ref}); !ok || again[ref] != (Remote{ID: 101, Permission: Pull}) {
		t.Fatalf("a caller changed the remembered value: %v, %v", again, ok)
	}
	clock = t0.Add(time.Minute)
	if _, ok := c.get(actor, ws, 3, []accessRef{ref}); ok {
		t.Fatal("a check is not reusable after its duration")
	}
	clock = t0.Add(-time.Second) // a clock that moved backwards must not extend the reuse
	if _, ok := c.get(actor, ws, 3, []accessRef{ref}); ok {
		t.Fatal("an entry from the future is not reusable")
	}
}

func TestAccessCacheKeys(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, ws, ref := uuid.New(), uuid.New(), accessRef{11, 101}
	c.put(actor, ws, c.generation(ws), 3, c.clock(), remotesOf(ref), nil)
	if _, ok := c.get(actor, ws, 3, []accessRef{ref}); !ok {
		t.Fatal("precondition: the exact key is remembered")
	}
	for name, try := range map[string]struct {
		actor, workspace uuid.UUID
		epoch            int64
		ref              accessRef
	}{
		"user":         {uuid.New(), ws, 3, ref},
		"workspace":    {actor, uuid.New(), 3, ref},
		"installation": {actor, ws, 3, accessRef{12, 101}},
		"repository":   {actor, ws, 3, accessRef{11, 102}},
		"newer epoch":  {actor, ws, 4, ref},
		"older epoch":  {actor, ws, 2, ref},
	} {
		if got, ok := c.get(try.actor, try.workspace, try.epoch, []accessRef{try.ref}); ok || got != nil {
			t.Errorf("another %s must miss: %v", name, got)
		}
	}
}

func TestAccessCacheNeedsEveryRepository(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, ws := uuid.New(), uuid.New()
	first, second := accessRef{11, 101}, accessRef{11, 102}
	c.put(actor, ws, c.generation(ws), 0, c.clock(), remotesOf(first), nil)
	if got, ok := c.get(actor, ws, 0, []accessRef{first, second}); ok || got != nil {
		t.Fatalf("one missing repository is a miss: %v", got)
	}
	c.put(actor, ws, c.generation(ws), 0, c.clock(), remotesOf(second), nil)
	if got, ok := c.get(actor, ws, 0, []accessRef{first, second}); !ok || len(got) != 2 {
		t.Fatalf("both repositories are remembered: %v, %v", got, ok)
	}
}

func TestAccessCacheIgnoresOlderGeneration(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, ws, ref := uuid.New(), uuid.New(), accessRef{11, 101}
	generation := c.generation(ws)
	c.forgetWorkspace(ws) // the workspace changed while GitHub was read
	c.put(actor, ws, generation, 0, c.clock(), remotesOf(ref), nil)
	if len(c.seen) != 0 {
		t.Fatal("a check that began before a change must not be stored")
	}
	c.put(actor, ws, c.generation(ws), 0, c.clock(), remotesOf(ref), nil)
	if _, ok := c.get(actor, ws, 0, []accessRef{ref}); !ok {
		t.Fatal("a check after the change is reusable")
	}
}

func TestAccessCacheForgetsOneWorkspace(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, a, b, ref := uuid.New(), uuid.New(), uuid.New(), accessRef{11, 101}
	c.put(actor, a, c.generation(a), 0, c.clock(), remotesOf(ref), nil)
	c.put(actor, b, c.generation(b), 0, c.clock(), remotesOf(ref), nil)
	c.forgetWorkspace(a)
	if _, ok := c.get(actor, a, 0, []accessRef{ref}); ok {
		t.Error("the changed workspace must be checked again")
	}
	if _, ok := c.get(actor, b, 0, []accessRef{ref}); !ok {
		t.Error("the other workspace must stay")
	}
}

func TestAccessCacheDisabled(t *testing.T) {
	actor, ws, ref := uuid.New(), uuid.New(), accessRef{11, 101}
	for name, c := range map[string]*accessCache{"nil": nil, "zero ttl": newAccessCache(0)} {
		c.put(actor, ws, c.generation(ws), 0, c.clock(), remotesOf(ref), nil)
		if _, ok := c.get(actor, ws, 0, []accessRef{ref}); ok {
			t.Errorf("%s: every request reads GitHub", name)
		}
		if c != nil && len(c.seen) != 0 {
			t.Errorf("%s: stored %d entries", name, len(c.seen))
		}
		c.forgetWorkspace(ws)
	}
}

func TestAccessCacheIsBounded(t *testing.T) {
	actor, ws := uuid.New(), uuid.New()
	c := newAccessCache(time.Hour)
	all := map[accessRef]Remote{}
	for i := range int64(maxAccessEntries + 1) {
		ref := accessRef{11, i + 1}
		all[ref] = Remote{ID: ref.repository, Permission: Pull}
		c.put(actor, ws, 0, 0, c.clock(), remotesOf(ref), nil)
		if len(c.seen) > maxAccessEntries {
			t.Fatalf("cache grew to %d", len(c.seen))
		}
	}
	last := accessRef{11, maxAccessEntries + 1}
	if _, ok := c.get(actor, ws, 0, []accessRef{last}); !ok {
		t.Fatal("the newest check must survive the eviction")
	}
	c = newAccessCache(time.Hour)
	c.put(actor, ws, 0, 0, c.clock(), all, nil)
	if len(c.seen) > maxAccessEntries {
		t.Fatalf("one large check grew the cache to %d", len(c.seen))
	}
}

func TestAccessCachePrunesExpiredEntriesBeforeClearing(t *testing.T) {
	c := newAccessCache(time.Minute)
	clock := time.Unix(1000, 0)
	c.now = func() time.Time { return clock }
	actor, ws := uuid.New(), uuid.New()
	keep, last := accessRef{12, 1}, accessRef{12, 2}
	for i := range int64(maxAccessEntries - 1) {
		c.put(actor, ws, 0, 0, clock, remotesOf(accessRef{11, i + 1}), nil)
	}
	clock = clock.Add(30 * time.Second)
	c.put(actor, ws, 0, 0, clock, remotesOf(keep), nil)
	clock = clock.Add(40 * time.Second)
	c.put(actor, ws, 0, 0, clock, remotesOf(last), nil)
	if _, ok := c.get(actor, ws, 0, []accessRef{keep, last}); !ok || len(c.seen) != 2 {
		t.Fatalf("only expired entries must be dropped, have %d", len(c.seen))
	}
}

func TestAccessCacheRefusalRemovesOlderEntry(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, other, ws, elsewhere := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	refused, kept, moved := accessRef{11, 101}, accessRef{11, 102}, accessRef{12, 101}
	c.put(actor, ws, 0, 0, c.clock(), remotesOf(refused, kept, moved), nil)
	c.put(other, ws, 0, 0, c.clock(), remotesOf(refused), nil)
	c.put(actor, elsewhere, 0, 0, c.clock(), remotesOf(refused), nil)

	c.put(actor, ws, 0, 0, c.clock(), nil, []accessRef{refused})
	if _, ok := c.get(actor, ws, 0, []accessRef{refused}); ok {
		t.Error("a refusal must remove the older entry")
	}
	for name, try := range map[string]struct {
		actor, workspace uuid.UUID
		ref              accessRef
	}{
		"user":         {other, ws, refused},
		"workspace":    {actor, elsewhere, refused},
		"repository":   {actor, ws, kept},
		"installation": {actor, ws, moved},
	} {
		if _, ok := c.get(try.actor, try.workspace, 0, []accessRef{try.ref}); !ok {
			t.Errorf("the entry of another %s must stay", name)
		}
	}
}

func TestAccessCacheRefusalIgnoresGeneration(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, ws := uuid.New(), uuid.New()
	refused, found := accessRef{11, 101}, accessRef{11, 102}
	older := c.generation(ws)
	c.forgetWorkspace(ws)
	c.put(actor, ws, c.generation(ws), 0, c.clock(), remotesOf(refused), nil)
	c.put(actor, ws, older, 0, c.clock(), remotesOf(found), []accessRef{refused})
	if len(c.seen) != 0 {
		t.Fatalf("an older check may remove entries but not store any, have %d", len(c.seen))
	}
}

// epochDB answers GetRosterState, the only query of installedRemotes.
type epochDB struct{ read func() (int64, error) }

func (epochDB) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("unexpected statement")
}

func (epochDB) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("unexpected query")
}

func (db epochDB) QueryRow(context.Context, string, ...any) pgx.Row { return epochRow(db) }

type epochRow epochDB

func (row epochRow) Scan(targets ...any) error {
	epoch, err := row.read()
	if err == nil {
		*targets[0].(*int64) = epoch
	}
	return err
}

func unmanaged() (int64, error) { return 0, pgx.ErrNoRows }

// countedToken answers "token", or what next returns for the numbered read.
type countedToken struct {
	reads int
	err   error
	next  func(read int) (string, error)
}

func (c *countedToken) GitHubToken(context.Context, uuid.UUID) (string, error) {
	c.reads++
	if c.next != nil {
		return c.next(c.reads)
	}
	return "token", c.err
}

// scriptedProvider lists installations 11 and 12, and counts every GitHub read.
type scriptedProvider struct {
	Provider
	mutex sync.Mutex
	calls int
	token string // of the last read
	fault error  // of the installation list
	scan  func(installation int64) ([]Remote, error)
}

func (p *scriptedProvider) count(token string) {
	p.mutex.Lock()
	defer p.mutex.Unlock()
	p.calls++
	p.token = token
}

func (p *scriptedProvider) Installations(_ context.Context, token string) ([]int64, error) {
	p.count(token)
	return []int64{11, 12}, p.fault
}

func (p *scriptedProvider) InstallationRepositories(_ context.Context, token string, installation int64, _ int) ([]Remote, bool, error) {
	p.count(token)
	remotes, err := p.scan(installation)
	return remotes, false, err
}

type cachedReads struct {
	*Service
	provider         *scriptedProvider
	tokens           *countedToken
	actor, workspace uuid.UUID
	row              sqlc.ListRepositoriesByIDRow
}

func newCachedReads(epoch func() (int64, error)) *cachedReads {
	r := &cachedReads{provider: &scriptedProvider{}, tokens: &countedToken{}, actor: uuid.New(), workspace: uuid.New(), row: repositoryRow(11, 101)}
	r.provider.scan = func(int64) ([]Remote, error) { return []Remote{{ID: 101, Permission: Pull}}, nil }
	r.Service = &Service{queries: sqlc.New(epochDB{epoch}), provider: r.provider, tokens: r.tokens}
	r.SetReconcileTTL(time.Hour)
	return r
}

func repositoryRow(installation, repository int64) sqlc.ListRepositoriesByIDRow {
	return sqlc.ListRepositoriesByIDRow{ID: uuid.New(), GithubInstallationID: installation, GithubRepoID: repository, State: "active"}
}

func (r *cachedReads) list(rows ...sqlc.ListRepositoriesByIDRow) (map[uuid.UUID]Remote, error, error) {
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	return r.installedRemotes(ctx, r.actor, r.workspace, rows)
}

// wantCalls lists the repository of the fixture, which must succeed with the given number of GitHub reads.
func (r *cachedReads) wantCalls(t *testing.T, name string, want int) {
	t.Helper()
	before := r.provider.calls
	remotes, failed, err := r.list(r.row)
	if err != nil || failed != nil || len(remotes) != 1 || remotes[r.row.ID].ID != 101 {
		t.Fatalf("%s: %v, %v, %v", name, remotes, failed, err)
	}
	if got := r.provider.calls - before; got != want {
		t.Errorf("%s: %d GitHub reads, want %d", name, got, want)
	}
}

func TestInstalledRemotesRemembersConfirmedAccess(t *testing.T) {
	epoch := int64(1)
	r := newCachedReads(func() (int64, error) { return epoch, nil })
	r.wantCalls(t, "first", 2)
	r.wantCalls(t, "repeated", 0)
	if r.tokens.reads != 3 { // the first request reads it again once it holds the lock
		t.Errorf("the token was read %d times for two requests", r.tokens.reads)
	}
	remotes, _, _ := r.list(r.row)
	delete(remotes, r.row.ID)
	r.wantCalls(t, "after a caller changed its result", 0)
	epoch++
	r.wantCalls(t, "new epoch", 2)
	r.forgetWorkspace(r.workspace)
	r.wantCalls(t, "changed workspace", 2)

	r.tokens.err = auth.ErrGitHubAuthorization
	if remotes, _, err := r.list(r.row); !errors.Is(err, auth.ErrGitHubAuthorization) || remotes != nil {
		t.Errorf("a deleted authorization must end the reuse: %v, %v", remotes, err)
	}
}

func TestInstalledRemotesKeepsUnmanagedLive(t *testing.T) {
	r := newCachedReads(unmanaged)
	unlock, err := r.reads.Lock(context.Background(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock() // a request that waited for this lock would never end
	r.wantCalls(t, "first", 2)
	r.wantCalls(t, "repeated", 2)
	if len(r.access.seen) != 0 {
		t.Error("an unmanaged workspace has no epoch and must not be remembered")
	}

	epochErr := errors.New("database unavailable")
	r = newCachedReads(func() (int64, error) { return 0, epochErr })
	if _, _, err := r.list(r.row); !errors.Is(err, epochErr) || r.provider.calls != 0 {
		t.Errorf("an unknown epoch must fail the request: %v, %d GitHub reads", err, r.provider.calls)
	}
}

// The workspace stops being managed while the request waits for the lock.
func TestInstalledRemotesDetectsEndOfManagement(t *testing.T) {
	reads := 0
	r := newCachedReads(func() (int64, error) {
		if reads++; reads == 1 {
			return 1, nil
		}
		return unmanaged()
	})
	r.wantCalls(t, "first", 2)
	if len(r.access.seen) != 0 {
		t.Error("a result without a current epoch must not be remembered")
	}
}

func TestInstalledRemotesIgnoresChangeDuringCheck(t *testing.T) {
	epoch := int64(1)
	r := newCachedReads(func() (int64, error) { return epoch, nil })
	scan, during := r.provider.scan, func() {}
	r.provider.scan = func(installation int64) ([]Remote, error) {
		during()
		return scan(installation)
	}
	during = func() { epoch++ } // a webhook from any instance
	r.wantCalls(t, "epoch changes", 2)
	during = func() { r.forgetWorkspace(r.workspace) }
	r.wantCalls(t, "after the epoch changed", 2)
	during = func() {}
	r.wantCalls(t, "after the workspace changed", 2)
	r.wantCalls(t, "settled", 0)
}

// The remembered age counts from before the epoch was read, so it is never younger than the data.
func TestInstalledRemotesStartsBeforeEpoch(t *testing.T) {
	clock, reads := time.Unix(1000, 0), 0
	var r *cachedReads
	r = newCachedReads(func() (int64, error) {
		if reads++; reads == 2 {
			clock = clock.Add(30 * time.Second)
		}
		return 1, nil
	})
	r.SetReconcileTTL(time.Minute)
	r.access.now = func() time.Time { return clock }
	r.wantCalls(t, "first", 2)
	clock = time.Unix(1059, 0)
	r.wantCalls(t, "59 seconds after the start", 0)
	clock = time.Unix(1060, 0)
	r.wantCalls(t, "60 seconds after the start", 2)

	reads = 1 // the next read is again the one whose epoch would be stored
	r.forgetWorkspace(r.workspace)
	r.queries = sqlc.New(epochDB{func() (int64, error) {
		if reads++; reads == 3 {
			r.forgetWorkspace(r.workspace)
		}
		return 1, nil
	}})
	r.wantCalls(t, "change during the epoch read", 2)
	r.wantCalls(t, "after that change", 2)
}

func TestInstalledRemotesRemembersOnlyConfirmed(t *testing.T) {
	r := newCachedReads(func() (int64, error) { return 1, nil })
	other := repositoryRow(12, 102)
	broken := true
	r.provider.scan = func(installation int64) ([]Remote, error) {
		if installation == 12 && broken {
			return nil, apperr.ProviderUnavailable
		}
		return []Remote{{ID: 101, Permission: Pull}}, nil
	}
	if remotes, failed, err := r.list(r.row, other); err != nil || !errors.Is(failed, apperr.ProviderUnavailable) || len(remotes) != 1 {
		t.Fatalf("a failed scan keeps the other result: %v, %v, %v", remotes, failed, err)
	}
	r.wantCalls(t, "the confirmed repository", 0)
	broken = false
	for range 2 { // repository 102 is not accessible, so it is checked every time
		before := r.provider.calls
		if remotes, failed, err := r.list(r.row, other); err != nil || failed != nil || len(remotes) != 1 || r.provider.calls-before != 3 {
			t.Errorf("a refusal must not be remembered: %v, %v, %v, %d GitHub reads", remotes, failed, err, r.provider.calls-before)
		}
	}
}

func TestInstalledRemotesForgetsRefusedAccess(t *testing.T) {
	r := newCachedReads(func() (int64, error) { return 1, nil })
	other := repositoryRow(12, 102)
	var remotes []Remote
	var fault error
	allowed := r.provider.scan
	r.provider.scan = func(int64) ([]Remote, error) { return remotes, fault }
	both := func(want error) {
		t.Helper()
		if got, failed, err := r.list(r.row, other); err != nil || !errors.Is(failed, want) || len(got) != 0 {
			t.Fatalf("%v, %v, %v", got, failed, err)
		}
	}

	remotes, _ = allowed(11)
	r.wantCalls(t, "first", 2)
	remotes, fault = nil, apperr.ProviderUnavailable
	both(apperr.ProviderUnavailable) // the missing repository may only be unchecked
	r.wantCalls(t, "after a failed check", 0)

	fault = nil
	both(nil) // GitHub answered completely and no longer confirms the repository
	before := r.provider.calls
	if got, failed, err := r.list(r.row); err != nil || failed != nil || len(got) != 0 || r.provider.calls-before != 2 {
		t.Errorf("a refusal must end the reuse: %v, %v, %v, %d GitHub reads", got, failed, err, r.provider.calls-before)
	}
}

func TestInstalledRemotesSharesParallelCheck(t *testing.T) {
	r := newCachedReads(func() (int64, error) { return 1, nil })
	r.tokens = nil
	r.Service.tokens = fixedToken{}
	scan := r.provider.scan
	r.provider.scan = func(installation int64) ([]Remote, error) {
		time.Sleep(50 * time.Millisecond)
		return scan(installation)
	}
	var requests sync.WaitGroup
	for range 6 {
		requests.Go(func() {
			if remotes, failed, err := r.list(r.row); err != nil || failed != nil || len(remotes) != 1 {
				t.Errorf("%v, %v, %v", remotes, failed, err)
			}
		})
	}
	requests.Wait()
	if r.provider.calls != 2 {
		t.Errorf("six parallel requests made %d GitHub reads, want 2", r.provider.calls)
	}
}

func TestInstalledRemotesAnswersFromTwoInstallations(t *testing.T) {
	r := newCachedReads(func() (int64, error) { return 1, nil })
	other := repositoryRow(12, 102)
	r.provider.scan = func(installation int64) ([]Remote, error) {
		return []Remote{{ID: map[int64]int64{11: 101, 12: 102}[installation], Permission: Pull}}, nil
	}
	for i, want := range []int{3, 0} {
		before := r.provider.calls
		remotes, failed, err := r.list(r.row, other)
		if err != nil || failed != nil || len(remotes) != 2 || remotes[r.row.ID].ID != 101 || remotes[other.ID].ID != 102 {
			t.Errorf("request %d: %v, %v, %v", i, remotes, failed, err)
		}
		if got := r.provider.calls - before; got != want {
			t.Errorf("request %d: %d GitHub reads, want %d", i, got, want)
		}
	}
}

func TestAccessCacheForgetsOneActor(t *testing.T) {
	c := newAccessCache(time.Hour)
	actor, other, ws, ref := uuid.New(), uuid.New(), uuid.New(), accessRef{11, 101}
	generation := c.generation(actor, ws)
	c.put(other, ws, 0, 0, c.clock(), remotesOf(ref), nil)
	c.forgetActor(actor) // another request learned that the authorization ended
	c.put(actor, ws, generation, 0, c.clock(), remotesOf(ref), nil)
	if _, ok := c.get(actor, ws, 0, []accessRef{ref}); ok {
		t.Error("a check that began before the authorization ended must not be stored")
	}
	c.put(actor, ws, c.generation(actor, ws), 0, c.clock(), remotesOf(ref), nil)
	if _, ok := c.get(actor, ws, 0, []accessRef{ref}); !ok {
		t.Error("a later check is reusable")
	}
	if _, ok := c.get(other, ws, 0, []accessRef{ref}); !ok {
		t.Error("the entry of another user must stay")
	}
	(*accessCache)(nil).forgetActor(actor)
}

// Only an ended authorization says something about every workspace of the user.
func TestInstalledRemotesForgetsEndedAuthorization(t *testing.T) {
	ended, unavailable := auth.ErrGitHubAuthorization, error(apperr.ProviderUnavailable)
	for name, try := range map[string]struct {
		token, list, scan error
		unmanaged         bool
		kept              bool
	}{
		"token":                   {token: ended},
		"installation list":       {list: ended},
		"scan":                    {scan: ended},
		"scan without management": {scan: ended, unmanaged: true},
		"token unavailable":       {token: unavailable, kept: true},
		"list unavailable":        {list: unavailable, kept: true},
		"list rate limited":       {list: apperr.ProviderRateLimited, kept: true},
		"scan unavailable":        {scan: unavailable, kept: true},
		"list denied":             {list: apperr.ProviderDenied, kept: true},
	} {
		managed := true
		r := newCachedReads(func() (int64, error) {
			if !managed {
				return unmanaged()
			}
			return 1, nil
		})
		other, elsewhere, ref := uuid.New(), uuid.New(), accessRef{11, 101}
		for _, key := range []accessKey{{r.actor, r.workspace, ref}, {r.actor, elsewhere, ref}, {other, r.workspace, ref}} {
			r.access.put(key.actor, key.workspace, 0, 1, r.access.clock(), remotesOf(ref), nil)
		}
		r.tokens.err, r.provider.fault, managed = try.token, try.list, !try.unmanaged
		r.provider.scan = func(int64) ([]Remote, error) { return nil, try.scan }
		want := cmp.Or(try.token, try.list, try.scan)
		if _, failed, err := r.list(repositoryRow(11, 102)); !errors.Is(cmp.Or(err, failed), want) {
			t.Errorf("%s: %v, %v", name, failed, err)
		}
		for _, workspace := range []uuid.UUID{r.workspace, elsewhere} {
			if _, ok := r.access.get(r.actor, workspace, 1, []accessRef{ref}); ok != try.kept {
				t.Errorf("%s: remembered access is kept: %v, want %v", name, ok, try.kept)
			}
		}
		if _, ok := r.access.get(other, r.workspace, 1, []accessRef{ref}); !ok {
			t.Errorf("%s: the entry of another user must stay", name)
		}
	}
}

// waitLimit turns a request that would never end into a failure.
const waitLimit = 5 * time.Second

// lockContext reports the first use of Done. The fakes ignore their context, so this is the wait for the lock of the user.
type lockContext struct {
	context.Context
	once    sync.Once
	reached chan struct{}
}

func (c *lockContext) Done() <-chan struct{} {
	c.once.Do(func() { close(c.reached) })
	return c.Context.Done()
}

// waiting starts a list that waits for the lock of the user. The change runs while it waits.
func (r *cachedReads) waiting(t *testing.T, ctx context.Context, change func()) (map[uuid.UUID]Remote, error) {
	t.Helper()
	unlock, err := r.reads.Lock(context.Background(), r.actor)
	if err != nil {
		t.Fatal(err)
	}
	unlock = sync.OnceFunc(unlock)
	defer unlock()
	type result struct {
		remotes map[uuid.UUID]Remote
		err     error
	}
	done := make(chan result, 1)
	next := r.tokens.next
	r.tokens.next = func(n int) (string, error) {
		if n == 1 {
			return "token", nil
		}
		return next(n)
	}
	waiter := &lockContext{Context: ctx, reached: make(chan struct{})}
	go func() {
		remotes, _, err := r.installedRemotes(waiter, r.actor, r.workspace, []sqlc.ListRepositoriesByIDRow{r.row})
		done <- result{remotes, err}
	}()
	select {
	case <-waiter.reached:
	case got := <-done:
		t.Fatalf("precondition: the list waits for the lock: %v, %v", got.remotes, got.err)
	case <-time.After(waitLimit):
		t.Fatal("precondition: the list does not reach the lock")
	}
	change()
	if ctx.Err() == nil {
		unlock()
	}
	select {
	case got := <-done:
		return got.remotes, got.err
	case <-time.After(waitLimit):
		t.Fatal("the list did not return")
		return nil, nil
	}
}

func TestInstalledRemotesReadsTokenAgainAfterWaiting(t *testing.T) {
	r := newCachedReads(func() (int64, error) { return 1, nil })
	r.tokens.next = func(int) (string, error) { return "", auth.ErrGitHubAuthorization }
	remotes, err := r.waiting(t, context.Background(), func() { // the request before it confirms the access
		r.access.put(r.actor, r.workspace, 0, 1, r.access.clock(), remotesOf(accessRef{11, 101}), nil)
	})
	if !errors.Is(err, auth.ErrGitHubAuthorization) || remotes != nil || r.provider.calls != 0 {
		t.Errorf("an authorization deleted during the wait must refuse the request: %v, %v, %d GitHub reads", remotes, err, r.provider.calls)
	}

	r = newCachedReads(func() (int64, error) { return 1, nil })
	r.tokens.next = func(int) (string, error) { return "renewed", nil }
	remotes, err = r.waiting(t, context.Background(), func() {})
	if err != nil || len(remotes) != 1 || r.provider.token != "renewed" {
		t.Errorf("the check must use the token read after the wait: %v, %v, token %q", remotes, err, r.provider.token)
	}
}

func TestInstalledRemotesStopsWaitingWithItsRequest(t *testing.T) {
	r := newCachedReads(func() (int64, error) { return 1, nil })
	r.tokens.next = func(int) (string, error) { return "token", nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	remotes, err := r.waiting(t, ctx, func() {
		other := *r
		other.actor = uuid.New()
		other.wantCalls(t, "another user does not wait", 2)
		cancel()
	})
	if !errors.Is(err, context.Canceled) || remotes != nil || r.provider.calls != 2 {
		t.Errorf("a canceled request must stop waiting: %v, %v, %d GitHub reads", remotes, err, r.provider.calls)
	}
}
