// Package keylock serializes work per key without holding a database connection.
package keylock

import (
	"context"
	"sync"

	"github.com/google/uuid"
)

// Lock serializes work per key inside this process. Unlike a database lock it holds no connection while it waits.
// Other server instances are not covered, so callers must still recheck state before they write.
type Lock struct {
	mutex sync.Mutex
	held  map[uuid.UUID]*entry
}

type entry struct {
	slot  chan struct{}
	users int
}

// Lock waits until the key is free or the context ends. The returned function releases the key.
func (l *Lock) Lock(ctx context.Context, key uuid.UUID) (func(), error) {
	l.mutex.Lock()
	if l.held == nil {
		l.held = map[uuid.UUID]*entry{}
	}
	item := l.held[key]
	if item == nil {
		item = &entry{slot: make(chan struct{}, 1)}
		l.held[key] = item
	}
	item.users++
	l.mutex.Unlock()
	leave := func() {
		l.mutex.Lock()
		defer l.mutex.Unlock()
		if item.users--; item.users == 0 {
			delete(l.held, key)
		}
	}
	select {
	case item.slot <- struct{}{}:
		return func() { <-item.slot; leave() }, nil
	case <-ctx.Done():
		leave()
		return nil, ctx.Err()
	}
}
