package limiter

import (
	"math"
	"sync"
	"time"
)

// Leaky is a leaky bucket used as a queue: requests pour in on top and
// leak out of the bottom at a constant rate. A request that fits is
// accepted and waits its turn (Decision.Delay); one that would overflow
// the bucket is rejected. Output is perfectly smooth, at the cost of
// latency under load.
type Leaky struct {
	mu       sync.Mutex
	clock    Clock
	rate     float64 // requests drained per second
	capacity float64
	level    float64
	last     time.Time
}

// NewLeakyBucket drains limit requests per window and queues up to
// capacity requests. A capacity below 1 means capacity = limit. The bucket
// starts empty.
func NewLeakyBucket(limit int, window time.Duration, capacity int, opts ...Option) *Leaky {
	checkRate(limit, window)
	if capacity < 1 {
		capacity = limit
	}
	o := buildOptions(opts)
	return &Leaky{
		clock:    o.clock,
		rate:     float64(limit) / window.Seconds(),
		capacity: float64(capacity),
		last:     o.clock.Now(),
	}
}

func (l *Leaky) drain(now time.Time) {
	if el := now.Sub(l.last).Seconds(); el > 0 {
		l.level = math.Max(0, l.level-el*l.rate)
		l.last = now
	}
}

// Allow reports whether one request may join the queue now.
func (l *Leaky) Allow() bool { return l.Take(1).Allowed }

// Take queues n requests if they fit. Delay is the time until the first of
// them leaves the bucket.
func (l *Leaky) Take(n int) Decision {
	n = atLeastOne(n)
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drain(l.clock.Now())
	need := float64(n)
	free := l.capacity - l.level
	if need > free+1e-9 {
		over := need - free
		if need > l.capacity {
			over = l.level
		}
		return Decision{RetryAfter: seconds(over / l.rate), Remaining: int(math.Max(0, free))}
	}
	d := Decision{Allowed: true, Delay: seconds(l.level / l.rate)}
	l.level += need
	d.Remaining = int(math.Max(0, l.capacity-l.level) + 1e-9)
	return d
}

// Snapshot reports how many requests are waiting in the bucket.
func (l *Leaky) Snapshot() Snapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.drain(l.clock.Now())
	return Snapshot{Algorithm: LeakyBucket, Fill: l.level, Capacity: l.capacity}
}

// Algorithm returns LeakyBucket.
func (l *Leaky) Algorithm() Algorithm { return LeakyBucket }
