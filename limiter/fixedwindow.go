package limiter

import (
	"sync"
	"time"
)

// Fixed is a fixed window counter: time is cut into back-to-back windows
// and each window admits up to limit requests. It is the cheapest
// algorithm, but a client can send limit requests at the end of one window
// and limit more at the start of the next, briefly doubling the rate.
type Fixed struct {
	mu     sync.Mutex
	clock  Clock
	limit  int
	window time.Duration
	start  time.Time
	count  int
}

// NewFixedWindow admits limit requests per window. Windows are aligned to
// multiples of window since the zero time, so two limiters with the same
// window share boundaries.
func NewFixedWindow(limit int, window time.Duration, opts ...Option) *Fixed {
	checkRate(limit, window)
	o := buildOptions(opts)
	now := o.clock.Now()
	return &Fixed{clock: o.clock, limit: limit, window: window, start: now.Truncate(window)}
}

func (f *Fixed) roll(now time.Time) {
	if s := now.Truncate(f.window); s.After(f.start) {
		f.start, f.count = s, 0
	}
}

// Allow reports whether one request may proceed now.
func (f *Fixed) Allow() bool { return f.Take(1).Allowed }

// Take counts n requests against the current window if they fit.
func (f *Fixed) Take(n int) Decision {
	n = atLeastOne(n)
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.clock.Now()
	f.roll(now)
	if f.count+n > f.limit {
		retry := f.start.Add(f.window).Sub(now)
		if n > f.limit {
			retry = 0 // can never fit; nothing to wait for
		}
		return Decision{RetryAfter: retry, Remaining: f.limit - f.count}
	}
	f.count += n
	return Decision{Allowed: true, Remaining: f.limit - f.count}
}

// Snapshot reports the requests counted in the current window.
func (f *Fixed) Snapshot() Snapshot {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.roll(f.clock.Now())
	return Snapshot{Algorithm: FixedWindow, Fill: float64(f.count), Capacity: float64(f.limit)}
}

// Algorithm returns FixedWindow.
func (f *Fixed) Algorithm() Algorithm { return FixedWindow }
