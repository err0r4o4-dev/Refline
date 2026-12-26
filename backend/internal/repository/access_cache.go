package repository

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const maxAccessEntries = 8192

// accessRef is a repository inside the installation that proves access to it.
type accessRef struct{ installation, repository int64 }

type accessKey struct {
	actor, workspace uuid.UUID
	ref              accessRef
}

type accessEntry struct {
	remote Remote
	at     time.Time
	epoch  int64
}

// accessCache remembers repository access that GitHub confirmed, for lists in GitHub-managed workspaces only.
// It is process-local. Never use it for a change, and never store a refusal or an error. A nil accessCache remembers nothing.
type accessCache struct {
	mu   sync.Mutex
	ttl  time.Duration
	now  func() time.Time
	seen map[accessKey]accessEntry
	// gen counts the changes of workspaces and the ended authorizations of users. It is never pruned, for the reason given
	// at freshness.gen.
	gen map[uuid.UUID]uint64
}

func newAccessCache(ttl time.Duration) *accessCache {
	return &accessCache{ttl: ttl, now: time.Now, seen: map[accessKey]accessEntry{}, gen: map[uuid.UUID]uint64{}}
}

// outlived reports whether a check made at the given time is too old to reuse. It also compares the wall clock, because the
// monotonic clock can stand still while a server instance is suspended. A check from the future has an unknown age.
func outlived(at, now time.Time, ttl time.Duration) bool {
	elapsed, wall := now.Sub(at), now.Round(0).Sub(at.Round(0))
	return elapsed >= ttl || wall >= ttl || elapsed < 0 || wall < 0
}

func (c *accessCache) expired(at, now time.Time) bool { return outlived(at, now, c.ttl) }

// get returns the wanted repositories only when each has a current entry recorded at this epoch. The caller owns the map.
func (c *accessCache) get(actor, workspace uuid.UUID, epoch int64, wanted []accessRef) (map[accessRef]Remote, bool) {
	if c == nil || c.ttl <= 0 {
		return nil, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	found := make(map[accessRef]Remote, len(wanted))
	for _, ref := range wanted {
		entry, ok := c.seen[accessKey{actor, workspace, ref}]
		if !ok || entry.epoch != epoch || c.expired(entry.at, now) {
			return nil, false
		}
		found[ref] = entry.remote
	}
	return found, true
}

// generation identifies the state of a user and a workspace that a check started from.
func (c *accessCache) generation(ids ...uuid.UUID) (sum uint64) {
	if c == nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, id := range ids {
		sum += c.gen[id]
	}
	return sum
}

// put records confirmed access from a check that began at the given time and epoch, and removes what is remembered about
// refused repositories. When the workspace changed or the user's authorization ended after the check started, its result may
// already be out of date. It then only removes entries, which is always safe.
func (c *accessCache) put(actor, workspace uuid.UUID, generation uint64, epoch int64, started time.Time, found map[accessRef]Remote, refused []accessRef) {
	if c == nil || c.ttl <= 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, ref := range refused {
		delete(c.seen, accessKey{actor, workspace, ref})
	}
	if c.gen[actor]+c.gen[workspace] != generation {
		return
	}
	if len(c.seen)+len(found) > maxAccessEntries {
		now := c.now()
		for key, entry := range c.seen {
			if c.expired(entry.at, now) {
				delete(c.seen, key)
			}
		}
		if len(c.seen)+len(found) > maxAccessEntries {
			clear(c.seen) // an extra check is always safe
		}
	}
	for ref, remote := range found {
		if len(c.seen) >= maxAccessEntries {
			return
		}
		c.seen[accessKey{actor, workspace, ref}] = accessEntry{remote: remote, at: started, epoch: epoch}
	}
}

// forgetWorkspace makes every actor's next list in this workspace read GitHub again.
func (c *accessCache) forgetWorkspace(workspace uuid.UUID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen[workspace]++
	for key := range c.seen {
		if key.workspace == workspace {
			delete(c.seen, key)
		}
	}
}

// forgetActor makes the user's next list in every workspace read GitHub again.
func (c *accessCache) forgetActor(actor uuid.UUID) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen[actor]++
	for key := range c.seen {
		if key.actor == actor {
			delete(c.seen, key)
		}
	}
}

func (c *accessCache) clock() time.Time {
	if c == nil {
		return time.Now()
	}
	return c.now()
}
