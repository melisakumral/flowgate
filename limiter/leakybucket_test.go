package limiter

import (
	"testing"
	"time"
)

func TestLeakyBucketQueuesWithDelay(t *testing.T) {
	c := NewManualClock(epoch)
	l := NewLeakyBucket(4, time.Second, 3, WithClock(c)) // drains one every 250ms
	want := []time.Duration{0, 250 * time.Millisecond, 500 * time.Millisecond}
	for i, w := range want {
		d := l.Take(1)
		if !d.Allowed || d.Delay != w {
			t.Fatalf("request %d = %+v, want delay %v", i, d, w)
		}
	}
	d := l.Take(1)
	if d.Allowed {
		t.Fatal("request allowed into a full queue")
	}
	if d.RetryAfter != 250*time.Millisecond {
		t.Fatalf("RetryAfter = %v, want 250ms", d.RetryAfter)
	}
	c.Advance(250 * time.Millisecond)
	if d := l.Take(1); !d.Allowed || d.Delay != 500*time.Millisecond {
		t.Fatalf("after one drain = %+v", d)
	}
}

func TestLeakyBucketDrainsToEmpty(t *testing.T) {
	c := NewManualClock(epoch)
	l := NewLeakyBucket(10, time.Second, 0, WithClock(c))
	for range 10 {
		l.Allow()
	}
	if s := l.Snapshot(); s.Fill != 10 || s.Level() != 1 {
		t.Fatalf("full snapshot = %+v", s)
	}
	c.Advance(500 * time.Millisecond)
	if s := l.Snapshot(); s.Fill != 5 {
		t.Fatalf("half drained = %+v", s)
	}
	c.Advance(time.Minute)
	if s := l.Snapshot(); s.Fill != 0 {
		t.Fatalf("level below zero or stuck: %+v", s)
	}
	if d := l.Take(1); d.Delay != 0 {
		t.Fatalf("empty bucket should serve at once: %+v", d)
	}
}

func TestLeakyBucketOversizedRequest(t *testing.T) {
	c := NewManualClock(epoch)
	l := NewLeakyBucket(2, time.Second, 4, WithClock(c))
	if d := l.Take(5); d.Allowed || d.Remaining != 4 {
		t.Fatalf("Take(5) on capacity 4 = %+v", d)
	}
	if l.Algorithm() != LeakyBucket {
		t.Fatal(l.Algorithm())
	}
}
