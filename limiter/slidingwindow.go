package limiter

import (
	"math"
	"sync"
	"time"
)

// Sliding is a sliding window counter. It keeps the counts of the current
// and the previous fixed window and estimates the requests in the last
// full window as
//
//	previous * (1 - elapsed/window) + current
//
// This smooths out the boundary burst of a fixed window while storing only
// two counters.
type Sliding struct {
	mu     sync.Mutex
	clock  Clock
	limit  int
	window time.Duration
	start  time.Time
	prev   int
	cur    int
}

// NewSlidingWindow admits about limit requests in any window-long span.
func NewSlidingWindow(limit int, window time.Duration, opts ...Option) *Sliding {
	checkRate(limit, window)
	o := buildOptions(opts)
	return &Sliding{clock: o.clock, limit: limit, window: window, start: o.clock.Now().Truncate(window)}
}

func (s *Sliding) roll(now time.Time) {
	st := now.Truncate(s.window)
	switch {
	case !st.After(s.start):
		return
	case st.Sub(s.start) == s.window:
		s.prev, s.cur = s.cur, 0
	default: // more than one window passed: nothing left to remember
		s.prev, s.cur = 0, 0
	}
	s.start = st
}

// estimate returns the weighted request count.
func (s *Sliding) estimate(now time.Time) float64 {
	w := 1 - float64(now.Sub(s.start))/float64(s.window)
	return float64(s.prev)*w + float64(s.cur)
}

// Allow reports whether one request may proceed now.
func (s *Sliding) Allow() bool { return s.Take(1).Allowed }

// Take counts n requests if the weighted estimate stays within the limit.
func (s *Sliding) Take(n int) Decision {
	n = atLeastOne(n)
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	s.roll(now)
	est := s.estimate(now)
	limit := float64(s.limit)
	if est+float64(n) > limit+1e-9 {
		return Decision{RetryAfter: s.retryAfter(now, n), Remaining: int(math.Max(0, limit-est))}
	}
	s.cur += n
	return Decision{Allowed: true, Remaining: int(math.Max(0, limit-est-float64(n)) + 1e-9)}
}

// retryAfter finds when the previous window's weight has decayed enough
// for n more requests to fit.
func (s *Sliding) retryAfter(now time.Time, n int) time.Duration {
	if n > s.limit {
		return 0
	}
	frac := func(f float64) time.Duration { return time.Duration(math.Ceil(f * float64(s.window))) }
	var at time.Time
	switch room := s.limit - s.cur - n; {
	case room >= 0 && s.prev > 0:
		// Still in this window: wait until prev*w <= room.
		at = s.start.Add(frac(1 - float64(room)/float64(s.prev)))
	case room >= 0:
		at = s.start.Add(s.window)
	default:
		// The current count alone is too high. In the next window it
		// becomes the decaying previous count: wait until cur*w + n fits.
		at = s.start.Add(s.window + frac(1-float64(s.limit-n)/float64(s.cur)))
	}
	if d := at.Sub(now); d > 0 {
		return d
	}
	return 0
}

// Snapshot reports the weighted request count of the sliding window.
func (s *Sliding) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.clock.Now()
	s.roll(now)
	est := s.estimate(now)
	return Snapshot{Algorithm: SlidingWindow, Fill: est, Capacity: float64(s.limit)}
}

// Algorithm returns SlidingWindow.
func (s *Sliding) Algorithm() Algorithm { return SlidingWindow }
