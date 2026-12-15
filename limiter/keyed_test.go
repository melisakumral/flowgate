package limiter

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestKeyedSeparatesKeys(t *testing.T) {
	c := NewManualClock(epoch)
	k := NewKeyed(func() Limiter { return NewFixedWindow(2, time.Minute, WithClock(c)) }, WithClock(c))
	for _, key := range []string{"a", "a", "b", "b"} {
		if !k.Allow(key) {
			t.Fatalf("key %s rejected within its own limit", key)
		}
	}
	if k.Allow("a") || k.Take("b", 1).Allowed {
		t.Fatal("keys exceeded their limit")
	}
	if k.Len() != 2 || k.Get("a") != k.Get("a") {
		t.Fatal("limiters not reused per key")
	}
}

func TestKeyedPrune(t *testing.T) {
	c := NewManualClock(epoch)
	k := NewKeyed(func() Limiter { return NewTokenBucket(1, time.Second, 1, WithClock(c)) }, WithClock(c))
	k.Allow("old")
	c.Advance(time.Minute)
	k.Allow("new")
	if n := k.Prune(30 * time.Second); n != 1 {
		t.Fatalf("pruned %d, want 1", n)
	}
	if k.Len() != 1 {
		t.Fatalf("len = %d", k.Len())
	}
}

func TestKeyedConcurrentExactCount(t *testing.T) {
	c := NewManualClock(epoch)
	k := NewKeyed(func() Limiter { return NewFixedWindow(100, time.Hour, WithClock(c)) })
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range 50 {
				if k.Allow(fmt.Sprintf("client-%d", (g+i)%4)) {
					allowed.Add(1)
				}
			}
		}()
	}
	wg.Wait()
	// 800 attempts over 4 keys, each capped at 100.
	if got := allowed.Load(); got != 400 {
		t.Fatalf("allowed %d, want exactly 400", got)
	}
}
