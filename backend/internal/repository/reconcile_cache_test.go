package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestFreshnessSkipsRecentReconciliationOnly(t *testing.T) {
	f := newFreshness(time.Minute)
	clock := time.Unix(1000, 0)
	f.now = func() time.Time { return clock }
	actor, other, a, b := uuid.New(), uuid.New(), uuid.New(), uuid.New()

	if got := f.due(actor, []uuid.UUID{a, b}); len(got) != 2 {
		t.Fatalf("unseen workspaces are due: %v", got)
	}
	f.mark(actor, a, f.generation(a), clock)
	if got := f.due(actor, []uuid.UUID{a, b}); len(got) != 1 || got[0] != b {
		t.Fatalf("only the unseen workspace is due: %v", got)
	}
	if got := f.due(other, []uuid.UUID{a}); len(got) != 1 {
		t.Fatal("freshness belongs to one actor")
	}
	clock = clock.Add(time.Minute)
	if got := f.due(actor, []uuid.UUID{a}); len(got) != 1 {
		t.Fatal("an expired entry is due again")
	}
}

func TestFreshnessForgetWorkspaceAndStaleMark(t *testing.T) {
	f := newFreshness(time.Minute)
	actor, ws := uuid.New(), uuid.New()
	started := f.generation(ws)
	f.forgetWorkspace(ws) // the workspace changed while a reconciliation was running
	f.mark(actor, ws, started, f.clock())
	if got := f.due(actor, []uuid.UUID{ws}); len(got) != 1 {
		t.Fatal("a reconciliation that began before a change must not suppress the next one")
	}
	f.mark(actor, ws, f.generation(ws), f.clock())
	if got := f.due(actor, []uuid.UUID{ws}); len(got) != 0 {
		t.Fatal("a reconciliation after the change is reusable")
	}
	f.forgetWorkspace(ws)
	if got := f.due(actor, []uuid.UUID{ws}); len(got) != 1 {
		t.Fatal("forgetting a workspace makes every actor reconcile again")
	}
}

func TestFreshnessDisabledAndNil(t *testing.T) {
	ws := []uuid.UUID{uuid.New()}
	for name, f := range map[string]*freshness{"nil": nil, "zero ttl": newFreshness(0)} {
		f.mark(uuid.New(), ws[0], f.generation(ws[0]), time.Now())
		if got := f.due(uuid.New(), ws); len(got) != 1 {
			t.Errorf("%s: every request reconciles", name)
		}
		f.forgetWorkspace(ws[0])
	}
}

func TestFreshnessStaysBounded(t *testing.T) {
	f := newFreshness(time.Hour)
	actor := uuid.New()
	for range maxFreshEntries + 10 {
		ws := uuid.New()
		f.mark(actor, ws, f.generation(ws), f.clock())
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
	f.mark(actor, ws, 0, clock)
	clock = clock.Add(-time.Hour) // a clock that moved backwards must not extend freshness
	if got := f.due(actor, []uuid.UUID{ws}); len(got) != 1 {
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
		f.mark(actor, ws, f.generation(ws), clock)
	}
	clock = clock.Add(2 * time.Minute)
	keep := uuid.New()
	f.mark(actor, keep, f.generation(keep), clock)
	if len(f.seen) != 1 {
		t.Fatalf("expired entries must be pruned first, have %d", len(f.seen))
	}
	if got := f.due(actor, []uuid.UUID{keep}); len(got) != 0 {
		t.Fatal("the new entry must survive pruning")
	}
}
