package limiter

import (
	"math"
	"testing"
	"time"
)

func TestSlidingWindowWeightsPreviousWindow(t *testing.T) {
	c := NewManualClock(epoch)
	s := NewSlidingWindow(10, time.Second, WithClock(c))
	for range 10 {
		if !s.Allow() {
			t.Fatal("first window should take 10")
		}
	}
	if s.Allow() {
		t.Fatal("11th request in the first window allowed")
	}
	// 25% into the next window the previous ten weigh 7.5, leaving room
	// for two more.
	c.Advance(1250 * time.Millisecond)
	if got := s.Snapshot().Fill; math.Abs(got-7.5) > 1e-9 {
		t.Fatalf("estimate = %v, want 7.5", got)
	}
	n := 0
	for s.Allow() {
		n++
	}
	if n != 2 {
		t.Fatalf("allowed %d, want 2", n)
	}
}

func TestSlidingWindowSmoothsBoundaryBurst(t *testing.T) {
	c := NewManualClock(epoch.Add(900 * time.Millisecond))
	s := NewSlidingWindow(5, time.Second, WithClock(c))
	n := 0
	for range 5 {
		if s.Allow() {
			n++
		}
	}
	c.Advance(150 * time.Millisecond)
	for range 5 {
		if s.Allow() {
			n++
		}
	}
	if n > 6 {
		t.Fatalf("accepted %d across the boundary; the sliding estimate should hold it near 5", n)
	}
}

func TestSlidingWindowRetryAfter(t *testing.T) {
	c := NewManualClock(epoch)
	s := NewSlidingWindow(4, time.Second, WithClock(c))
	for range 4 {
		s.Allow()
	}
	// cur=4: wait for the next window and then until 4*w + 1 <= 4, w <= 0.75.
	d := s.Take(1)
	if d.Allowed || d.RetryAfter != 1250*time.Millisecond {
		t.Fatalf("decision = %+v, want retry 1.25s", d)
	}
	c.Advance(d.RetryAfter)
	if !s.Allow() {
		t.Fatal("request rejected after waiting RetryAfter")
	}
	// prev=4, cur=1 at 25%: estimate 4; room = 4-1-1 = 2, fits at w <= 0.5.
	d = s.Take(1)
	if d.Allowed || d.RetryAfter != 250*time.Millisecond {
		t.Fatalf("in-window retry = %+v, want 250ms", d)
	}
}

func TestSlidingWindowForgetsAfterIdle(t *testing.T) {
	c := NewManualClock(epoch)
	s := NewSlidingWindow(3, time.Second, WithClock(c))
	for range 3 {
		s.Allow()
	}
	c.Advance(5 * time.Second)
	if got := s.Snapshot().Fill; got != 0 {
		t.Fatalf("estimate after idle = %v", got)
	}
	if d := s.Take(4); d.Allowed || d.RetryAfter != 0 {
		t.Fatalf("oversized = %+v", d)
	}
	if s.Algorithm() != SlidingWindow {
		t.Fatal(s.Algorithm())
	}
}
