// Package limiter implements four classic rate limiting algorithms behind
// one interface: token bucket, leaky bucket, fixed window and sliding
// window.
//
// Every limiter is safe for concurrent use and reads time only through an
// injectable Clock, so the same code runs against the wall clock in a
// server and against a ManualClock in tests and simulations.
//
//	l := limiter.NewTokenBucket(10, time.Second, 20) // 10 per second, bursts of 20
//	if !l.Allow() {
//		// reject: HTTP 429
//	}
package limiter

import (
	"fmt"
	"math"
	"time"
)

// Algorithm names a rate limiting algorithm.
type Algorithm string

// The supported algorithms.
const (
	TokenBucket   Algorithm = "token-bucket"
	LeakyBucket   Algorithm = "leaky-bucket"
	FixedWindow   Algorithm = "fixed-window"
	SlidingWindow Algorithm = "sliding-window"
)

// Algorithms lists every supported algorithm in display order.
func Algorithms() []Algorithm {
	return []Algorithm{TokenBucket, LeakyBucket, FixedWindow, SlidingWindow}
}

// Decision is the outcome of one Take call.
type Decision struct {
	// Allowed reports whether the request may proceed.
	Allowed bool
	// Delay is how long an allowed request waits before it is served.
	// Only the leaky bucket queues requests; the others answer at once.
	Delay time.Duration
	// RetryAfter is, for a rejected request, the earliest time from now at
	// which the same request could be allowed.
	RetryAfter time.Duration
	// Remaining is how many more single requests would be allowed right
	// now, rounded down.
	Remaining int
}

// Snapshot describes the inside of a limiter at one instant.
type Snapshot struct {
	Algorithm Algorithm
	// Fill is what the bucket or window currently holds: tokens for the
	// token bucket, queued requests for the leaky bucket and counted
	// requests for the window algorithms.
	Fill float64
	// Capacity is the most Fill can reach.
	Capacity float64
}

// Level returns Fill as a fraction of Capacity in [0, 1].
func (s Snapshot) Level() float64 {
	if s.Capacity <= 0 {
		return 0
	}
	return math.Min(1, math.Max(0, s.Fill/s.Capacity))
}

// Limiter is implemented by every algorithm in this package.
type Limiter interface {
	// Allow reports whether one request may proceed now.
	Allow() bool
	// Take asks for n units at once (n < 1 is treated as 1).
	Take(n int) Decision
	// Snapshot reports the current fill level.
	Snapshot() Snapshot
	// Algorithm names the algorithm.
	Algorithm() Algorithm
}

// Option configures a limiter.
type Option func(*options)

type options struct {
	clock Clock
}

// WithClock makes the limiter read time from c instead of the wall clock.
func WithClock(c Clock) Option {
	return func(o *options) {
		if c != nil {
			o.clock = c
		}
	}
}

func buildOptions(opts []Option) options {
	o := options{clock: SystemClock()}
	for _, fn := range opts {
		fn(&o)
	}
	return o
}

func checkRate(limit int, window time.Duration) {
	if limit < 1 {
		panic(fmt.Sprintf("limiter: limit must be at least 1, got %d", limit))
	}
	if window <= 0 {
		panic(fmt.Sprintf("limiter: window must be positive, got %v", window))
	}
}

func atLeastOne(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

// seconds converts a fractional number of seconds to a Duration, rounding
// up so a caller that waits RetryAfter is never early.
func seconds(s float64) time.Duration {
	if s <= 0 {
		return 0
	}
	return time.Duration(math.Ceil(s * float64(time.Second)))
}
