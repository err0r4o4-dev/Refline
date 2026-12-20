package repository

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// DefaultReconcileTTL bounds how long a successful GitHub membership reconciliation is reused.
// Revoked GitHub access therefore stays effective for at most this long in a process that did not itself
// change the workspace; changes made through this process forget the workspace immediately.
const DefaultReconcileTTL = 60 * time.Second

const maxFreshEntries = 8192

type freshKey struct{ actor, workspace uuid.UUID }

// freshness remembers when an actor's membership of a workspace was last reconciled against GitHub.
// It is process-local and only ever suppresses work. A nil freshness reconciles every time.
type freshness struct {
	mu   sync.Mutex
	ttl  time.Duration
	now  func() time.Time
	seen map[freshKey]time.Time
	// gen holds one small entry per workspace that was ever changed. It is deliberately never pruned: dropping an entry
	// could let a reconciliation that began before a change record itself as fresh.
	gen map[uuid.UUID]uint64
}

func newFreshness(ttl time.Duration) *freshness {
	return &freshness{ttl: ttl, now: time.Now, seen: map[freshKey]time.Time{}, gen: map[uuid.UUID]uint64{}}
}

// due returns the workspaces whose reconciliation is missing or older than the TTL.
func (f *freshness) due(actor uuid.UUID, workspaces []uuid.UUID) []uuid.UUID {
	if f == nil || f.ttl <= 0 {
		return workspaces
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.now()
	due := make([]uuid.UUID, 0, len(workspaces))
	for _, id := range workspaces {
		if at, ok := f.seen[freshKey{actor, id}]; !ok || now.Sub(at) >= f.ttl || at.After(now) {
			due = append(due, id)
		}
	}
	return due
}

// generation identifies the workspace state a reconciliation started from.
func (f *freshness) generation(workspace uuid.UUID) uint64 {
	if f == nil {
		return 0
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.gen[workspace]
}

// mark records a successful reconciliation that began at the given time. It is ignored when the workspace
// changed after the reconciliation started, because its result may already be out of date.
func (f *freshness) mark(actor, workspace uuid.UUID, generation uint64, started time.Time) {
	if f == nil || f.ttl <= 0 {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.gen[workspace] != generation {
		return
	}
	if len(f.seen) >= maxFreshEntries {
		now := f.now()
		for key, at := range f.seen {
			if now.Sub(at) >= f.ttl {
				delete(f.seen, key)
			}
		}
		if len(f.seen) >= maxFreshEntries {
			clear(f.seen) // forcing extra reconciliations is always safe
		}
	}
	f.seen[freshKey{actor, workspace}] = started
}

// forgetWorkspace makes every actor reconcile this workspace again on their next request.
func (f *freshness) forgetWorkspace(workspace uuid.UUID) {
	if f == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gen[workspace]++
	for key := range f.seen {
		if key.workspace == workspace {
			delete(f.seen, key)
		}
	}
}

func (f *freshness) clock() time.Time {
	if f == nil {
		return time.Now()
	}
	return f.now()
}
