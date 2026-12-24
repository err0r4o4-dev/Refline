package repository

import (
	"testing"
	"time"
	"unsafe"

	"github.com/google/uuid"
)

// epochs lists workspaces that are all at one membership epoch.
func epochs(epoch int64, ids ...uuid.UUID) []workspaceEpoch {
	list := make([]workspaceEpoch, 0, len(ids))
	for _, id := range ids {
		list = append(list, workspaceEpoch{ID: id, Epoch: epoch})
	}
	return list
}

func TestFreshnessSkipsRecentReconciliationOnly(t *testing.T) {
	f := newFreshness(time.Minute)
	clock := time.Unix(1000, 0)
	f.now = func() time.Time { return clock }
	actor, other, a, b := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	if got := f.due(actor, epochs(0, a, b)); len(got) != 2 {
		t.Fatalf("unseen workspaces are due: %v", got)
	}
	f.mark(actor, a, f.generation(a), 0, clock)
	if got := f.due(actor, epochs(0, a, b)); len(got) != 1 || got[0].ID != b {
		t.Fatalf("only the unseen workspace is due: %v", got)
	}
	if got := f.due(other, epochs(0, a)); len(got) != 1 {
		t.Fatal("freshness belongs to one actor")
	}
	clock = clock.Add(time.Minute)
	if got := f.due(actor, epochs(0, a)); len(got) != 1 {
		t.Fatal("an expired entry is due again")
	}
}

// afterSuspension moves only the wall clock of a time, as a suspended server instance does. The time package offers no way
// to build such a value, so this edits its wall seconds, which start at bit 30 when a monotonic reading is present.
func afterSuspension(t *testing.T, at time.Time, seconds int64) time.Time {
	t.Helper()
	later := at
	*(*uint64)(unsafe.Pointer(&later)) += uint64(seconds) << 30
	if later.Sub(at) != 0 || later.Round(0).Sub(at.Round(0)) != time.Duration(seconds)*time.Second {
		t.Fatal("the layout of time.Time changed, so this helper must change too")
	}
	return later
}

func TestFreshnessExpiresWhileTheInstanceIsSuspended(t *testing.T) {
	f := newFreshness(time.Minute)
	clock := time.Now()
	f.now = func() time.Time { return clock }
	actor, ws := uuid.New(), uuid.New()
	f.mark(actor, ws, f.generation(ws), 0, clock)
	clock = afterSuspension(t, clock, 59)
	if got := f.due(actor, epochs(0, ws)); len(got) != 0 {
		t.Fatal("a reconciliation younger than the TTL is reusable")
	}
	clock = afterSuspension(t, clock, 1)
	if got := f.due(actor, epochs(0, ws)); len(got) != 1 {
		t.Fatal("a reconciliation older than the TTL on the wall clock must be due")
	}
}

func TestCachesExpireWhenTheWallClockMovesBack(t *testing.T) {
	clock := time.Now()
	actor, ws, ref := uuid.New(), uuid.New(), accessRef{11, 101}
	f, c := newFreshness(time.Minute), newAccessCache(time.Minute)
	f.now = func() time.Time { return clock }
	c.now = f.now
	f.mark(actor, ws, f.generation(ws), 0, clock)
	c.put(actor, ws, 0, 0, clock, remotesOf(ref), nil)
	clock = afterSuspension(t, clock, -1)
	if got := f.due(actor, epochs(0, ws)); len(got) != 1 {
		t.Error("the age of the reconciliation is unknown, so it must be due")
	}
	if _, ok := c.get(actor, ws, 0, []accessRef{ref}); ok {
		t.Error("the age of the access is unknown, so it must not be reused")
	}
}

func TestAccessCacheExpiresWhileTheInstanceIsSuspended(t *testing.T) {
	clock := time.Now()
	actor, ws, ref := uuid.New(), uuid.New(), accessRef{11, 101}
	c := newAccessCache(time.Minute)
	c.now = func() time.Time { return clock }
	c.put(actor, ws, 0, 0, clock, remotesOf(ref), nil)
	clock = afterSuspension(t, clock, 60)
	if _, ok := c.get(actor, ws, 0, []accessRef{ref}); ok {
		t.Fatal("access older than the TTL on the wall clock was reused")
	}
}

func TestFreshnessDueWhenEpochChanges(t *testing.T) {
	f := newFreshness(time.Hour)
	actor, ws := uuid.New(), uuid.New()
	f.mark(actor, ws, f.generation(ws), 3, f.clock())
	if got := f.due(actor, epochs(3, ws)); len(got) != 0 {
		t.Fatal("a reconciliation at the current epoch is reusable")
	}
	if got := f.due(actor, epochs(4, ws)); len(got) != 1 || got[0].Epoch != 4 {
		t.Fatalf("a webhook bump from any instance must make the actor reconcile again: %v", got)
	}
	f.mark(actor, ws, f.generation(ws), 4, f.clock())
	if got := f.due(actor, epochs(3, ws)); len(got) != 1 {
		t.Fatal("any epoch other than the recorded one is due, so a lower epoch never extends freshness")
	}
}

func TestFreshnessForgetWorkspaceAndStaleMark(t *testing.T) {
	f := newFreshness(time.Minute)
	actor, ws := uuid.New(), uuid.New()
	started := f.generation(ws)
	f.forgetWorkspace(ws) // the workspace changed while a reconciliation was running
	f.mark(actor, ws, started, 0, f.clock())
	if got := f.due(actor, epochs(0, ws)); len(got) != 1 {
		t.Fatal("a reconciliation that began before a change must not suppress the next one")
	}
	f.mark(actor, ws, f.generation(ws), 0, f.clock())
	if got := f.due(actor, epochs(0, ws)); len(got) != 0 {
		t.Fatal("a reconciliation after the change is reusable")
	}
	f.forgetWorkspace(ws)
	if got := f.due(actor, epochs(0, ws)); len(got) != 1 {
		t.Fatal("forgetting a workspace makes every actor reconcile again")
	}
}

func TestFreshnessDisabledAndNil(t *testing.T) {
	ws := epochs(0, uuid.New())
	for name, f := range map[string]*freshness{"nil": nil, "zero ttl": newFreshness(0)} {
		f.mark(uuid.New(), ws[0].ID, f.generation(ws[0].ID), 0, time.Now())
		if got := f.due(uuid.New(), ws); len(got) != 1 {
			t.Errorf("%s: every request reconciles", name)
		}
		f.forgetWorkspace(ws[0].ID)
	}
}

func TestFreshnessStaysBounded(t *testing.T) {
	f := newFreshness(time.Hour)
	actor := uuid.New()
	for range maxFreshEntries + 10 {
		ws := uuid.New()
		f.mark(actor, ws, f.generation(ws), 0, f.clock())
	}
	if len(f.seen) > maxFreshEntries {
		t.Fatalf("cache grew to %d", len(f.seen))
	}
}

func TestFreshnessIgnoresFutureTimestamps(t *testing.T) {
	f := newFreshness(time.Minute)
	actor, ws := uuid.New(), uuid.New()
	clock := time.Unix(5000, 0)
	f.now = func() time.Time { return clock }
	f.mark(actor, ws, 0, 0, clock)
	clock = clock.Add(-time.Hour) // a clock that moved backwards must not extend freshness
	if got := f.due(actor, epochs(0, ws)); len(got) != 1 {
		t.Fatal("an entry from the future is due")
	}
}

func TestFreshnessPrunesExpiredEntriesBeforeClearing(t *testing.T) {
	f := newFreshness(time.Minute)
	clock := time.Unix(1000, 0)
	f.now = func() time.Time { return clock }
	actor := uuid.New()
	for range maxFreshEntries {
		ws := uuid.New()
		f.mark(actor, ws, f.generation(ws), 0, clock)
	}
	clock = clock.Add(2 * time.Minute)
	keep := uuid.New()
	f.mark(actor, keep, f.generation(keep), 0, clock)
	if len(f.seen) != 1 {
		t.Fatalf("expired entries must be pruned first, have %d", len(f.seen))
	}
	if got := f.due(actor, epochs(0, keep)); len(got) != 0 {
		t.Fatal("the new entry must survive pruning")
	}
}
