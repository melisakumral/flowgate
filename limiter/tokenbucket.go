package limiter

import (
	"math"
	"sync"
	"time"
)

// Bucket is a token bucket: tokens drip in at a steady rate up to a
// capacity, and each request spends one. A full bucket absorbs a burst of
// up to capacity requests; after that requests pass at the refill rate.
type Bucket struct {
	mu       sync.Mutex
	clock    Clock
	rate     float64 // tokens per second
	capacity float64
	tokens   float64
	last     time.Time
}

// NewTokenBucket allows limit requests per window on average and bursts of
// up to burst requests. A burst below 1 means burst = limit. The bucket
// starts full.
func NewTokenBucket(limit int, window time.Duration, burst int, opts ...Option) *Bucket {
	checkRate(limit, window)
	if burst < 1 {
		burst = limit
	}
	o := buildOptions(opts)
	return &Bucket{
		clock:    o.clock,
		rate:     float64(limit) / window.Seconds(),
		capacity: float64(burst),
		tokens:   float64(burst),
		last:     o.clock.Now(),
	}
}

func (b *Bucket) refill(now time.Time) {
	if el := now.Sub(b.last).Seconds(); el > 0 {
		b.tokens = math.Min(b.capacity, b.tokens+el*b.rate)
		b.last = now
	}
}

// Allow reports whether one request may proceed now.
func (b *Bucket) Allow() bool { return b.Take(1).Allowed }

// Take spends n tokens if the bucket holds that many.
func (b *Bucket) Take(n int) Decision {
	n = atLeastOne(n)
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(b.clock.Now())
	need := float64(n)
	// A request larger than the bucket can never pass; RetryAfter then
	// still tells how long until the bucket is full again.
	if need > b.capacity {
		return Decision{RetryAfter: seconds((b.capacity - b.tokens) / b.rate), Remaining: int(b.tokens)}
	}
	if b.tokens+1e-9 < need {
		return Decision{RetryAfter: seconds((need - b.tokens) / b.rate), Remaining: int(b.tokens)}
	}
	b.tokens = math.Max(0, b.tokens-need)
	return Decision{Allowed: true, Remaining: int(b.tokens + 1e-9)}
}

// Snapshot reports the tokens currently in the bucket.
func (b *Bucket) Snapshot() Snapshot {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill(b.clock.Now())
	return Snapshot{Algorithm: TokenBucket, Fill: b.tokens, Capacity: b.capacity}
}

// Algorithm returns TokenBucket.
func (b *Bucket) Algorithm() Algorithm { return TokenBucket }
