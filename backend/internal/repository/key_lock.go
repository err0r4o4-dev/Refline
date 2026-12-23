package repository

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// keyLock serializes work per key inside this process. Unlike a database lock it holds no connection while it waits.
// Other server instances are not covered, so callers must still recheck state before they write.
type keyLock struct {
	mutex sync.Mutex
	held  map[uuid.UUID]*keyLockEntry
}

type keyLockEntry struct {
	slot  chan struct{}
	users int
}

// lock waits until the key is free or the context ends. The returned function releases the key.
func (l *keyLock) lock(ctx context.Context, key uuid.UUID) (func(), error) {
	l.mutex.Lock()
	if l.held == nil {
		l.held = map[uuid.UUID]*keyLockEntry{}
	}
	entry := l.held[key]
	if entry == nil {
		entry = &keyLockEntry{slot: make(chan struct{}, 1)}
		l.held[key] = entry
	}
	entry.users++
	l.mutex.Unlock()
	leave := func() {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		if entry.users--; entry.users == 0 {
			delete(l.held, key)
		}
	}
	select {
	case entry.slot <- struct{}{}:
		return func() { <-entry.slot; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
