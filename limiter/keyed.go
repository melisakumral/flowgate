package limiter

import (
	"sync"
	"time"
)

// Keyed keeps one limiter per key, such as a client IP or an API key, so
// that each caller gets its own allowance. It is safe for concurrent use.
type Keyed struct {
	mu      sync.Mutex
	newFn   func() Limiter
	clock   Clock
	entries map[string]*keyedEntry
}

type keyedEntry struct {
	l    Limiter
	seen time.Time
}

// NewKeyed returns a Keyed that builds a limiter with newFn the first time
// a key is seen. The clock (wall clock by default) is used to record when
// a key was last used, for Prune.
func NewKeyed(newFn func() Limiter, opts ...Option) *Keyed {
	o := buildOptions(opts)
	return &Keyed{newFn: newFn, clock: o.clock, entries: map[string]*keyedEntry{}}
}

// Get returns the limiter for key, creating it if needed.
func (k *Keyed) Get(key string) Limiter {
	k.mu.Lock()
	defer k.mu.Unlock()
	e, ok := k.entries[key]
	if !ok {
		e = &keyedEntry{l: k.newFn()}
		k.entries[key] = e
	}
	e.seen = k.clock.Now()
	return e.l
}

// Allow reports whether one request for key may proceed now.
func (k *Keyed) Allow(key string) bool { return k.Get(key).Allow() }

// Take asks the limiter for key for n units.
func (k *Keyed) Take(key string, n int) Decision { return k.Get(key).Take(n) }

// Len returns the number of keys being tracked.
func (k *Keyed) Len() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return len(k.entries)
}

// Prune forgets keys not used for idle or longer and returns how many were
// removed. Call it periodically to bound memory.
func (k *Keyed) Prune(idle time.Duration) int {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.clock.Now()
	n := 0
	for key, e := range k.entries {
		if now.Sub(e.seen) >= idle {
			delete(k.entries, key)
			n++
		}
	}
	return n
}
