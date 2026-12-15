package limiter

import (
	"testing"
	"time"
)

func TestFixedWindowCountsAndResets(t *testing.T) {
	c := NewManualClock(epoch.Add(200 * time.Millisecond))
	f := NewFixedWindow(3, time.Second, WithClock(c))
	for i := range 3 {
		if d := f.Take(1); !d.Allowed || d.Remaining != 2-i {
			t.Fatalf("request %d = %+v", i, d)
		}
	}
	d := f.Take(1)
	if d.Allowed || d.RetryAfter != 800*time.Millisecond {
		t.Fatalf("over the limit = %+v, want retry 800ms", d)
	}
	c.Advance(800 * time.Millisecond) // next window starts exactly now
	if !f.Allow() {
		t.Fatal("new window did not reset the count")
	}
	if s := f.Snapshot(); s.Fill != 1 || s.Capacity != 3 {
		t.Fatalf("snapshot = %+v", s)
	}
}

// The weakness the dashboard shows: limit requests at the end of one window
// and limit more at the start of the next are all accepted.
func TestFixedWindowBoundaryBurst(t *testing.T) {
	c := NewManualClock(epoch.Add(900 * time.Millisecond))
	f := NewFixedWindow(5, time.Second, WithClock(c))
	n := 0
	for range 5 {
		if f.Allow() {
			n++
		}
	}
	c.Advance(150 * time.Millisecond)
	for range 5 {
		if f.Allow() {
			n++
		}
	}
	if n != 10 {
		t.Fatalf("accepted %d within 150ms, want 10 (twice the limit)", n)
	}
}

func TestFixedWindowOversized(t *testing.T) {
	f := NewFixedWindow(2, time.Second, WithClock(NewManualClock(epoch)))
	if d := f.Take(3); d.Allowed || d.RetryAfter != 0 {
		t.Fatalf("Take(3) on limit 2 = %+v", d)
	}
	if f.Algorithm() != FixedWindow {
		t.Fatal(f.Algorithm())
	}
}
