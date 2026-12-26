package keylock

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestLockSerializesOneKeyOnly(t *testing.T) {
	var locks Lock
	a, b := uuid.New(), uuid.New()
	unlock, err := locks.Lock(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	other, err := locks.Lock(context.Background(), b)
	if err != nil {
		t.Fatal("another key must not wait")
	}
	other()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := locks.Lock(ctx, a); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a waiter must stop with its request: %v", err)
	}
	unlock()
	again, err := locks.Lock(context.Background(), a)
	if err != nil {
		t.Fatal(err)
	}
	again()
	if len(locks.held) != 0 {
		t.Fatalf("released keys must not accumulate: %d", len(locks.held))
	}
}
