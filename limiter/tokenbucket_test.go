package limiter

import (
	"testing"
	"time"
)

func TestTokenBucketBurstThenRate(t *testing.T) {
	c := NewManualClock(epoch)
	b := NewTokenBucket(10, time.Second, 5, WithClock(c))
	for i := range 5 {
		if !b.Allow() {
			t.Fatalf("request %d of the initial burst rejected", i)
		}
	}
	d := b.Take(1)
	if d.Allowed {
		t.Fatal("sixth request allowed with an empty bucket")
	}
	if d.RetryAfter != 100*time.Millisecond {
		t.Fatalf("RetryAfter = %v, want 100ms", d.RetryAfter)
	}
	c.Advance(100 * time.Millisecond)
	if !b.Allow() {
		t.Fatal("refilled token not available after 100ms")
	}
	if b.Allow() {
		t.Fatal("second token available too early")
	}
}

func TestTokenBucketCapsAtCapacity(t *testing.T) {
	c := NewManualClock(epoch)
	b := NewTokenBucket(10, time.Second, 3, WithClock(c))
	c.Advance(time.Hour)
	if s := b.Snapshot(); s.Fill != 3 || s.Capacity != 3 || s.Level() != 1 {
		t.Fatalf("snapshot after idle = %+v", s)
	}
	n := 0
	for b.Allow() {
		n++
	}
	if n != 3 {
		t.Fatalf("burst after a long idle = %d, want 3", n)
	}
}

func TestTokenBucketTakeN(t *testing.T) {
	c := NewManualClock(epoch)
	b := NewTokenBucket(4, time.Second, 4, WithClock(c))
	if d := b.Take(3); !d.Allowed || d.Remaining != 1 {
		t.Fatalf("Take(3) = %+v", d)
	}
	if d := b.Take(2); d.Allowed || d.RetryAfter != 250*time.Millisecond {
		t.Fatalf("Take(2) with one token = %+v", d)
	}
	if d := b.Take(9); d.Allowed {
		t.Fatalf("request larger than the bucket allowed: %+v", d)
	}
	if d := b.Take(0); !d.Allowed || d.Remaining != 0 {
		t.Fatalf("Take(0) should count as one: %+v", d)
	}
}

func TestTokenBucketDefaultsAndAlgorithm(t *testing.T) {
	b := NewTokenBucket(7, time.Minute, 0)
	if s := b.Snapshot(); s.Capacity != 7 {
		t.Fatalf("burst 0 should default to the limit, got %v", s.Capacity)
	}
	if b.Algorithm() != TokenBucket {
		t.Fatal(b.Algorithm())
	}
}

func TestInvalidRatePanics(t *testing.T) {
	for name, fn := range map[string]func(){
		"zero limit":  func() { NewTokenBucket(0, time.Second, 1) },
		"zero window": func() { NewTokenBucket(1, 0, 1) },
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Fatal("expected a panic")
				}
			}()
			fn()
		})
	}
}
