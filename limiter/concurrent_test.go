package limiter

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Under concurrent callers every algorithm must hand out exactly its
// allowance while the clock stands still. Run with -race.
func TestConcurrentCallersNeverOverAdmit(t *testing.T) {
	for _, a := range Algorithms() {
		t.Run(string(a), func(t *testing.T) {
			c := NewManualClock(epoch)
			l, err := New(Config{Algorithm: a, Limit: 250, Window: time.Hour}, WithClock(c))
			if err != nil {
				t.Fatal(err)
			}
			var allowed atomic.Int64
			var wg sync.WaitGroup
			for range 20 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for range 100 {
						if l.Allow() {
							allowed.Add(1)
						}
						_ = l.Snapshot()
					}
				}()
			}
			wg.Wait()
			if got := allowed.Load(); got != 250 {
				t.Fatalf("allowed %d of 2000, want exactly 250", got)
			}
		})
	}
}

// A moving clock read concurrently with Take must not trip the race
// detector or let a limiter admit more than its rate allows.
func TestConcurrentWithAdvancingClock(t *testing.T) {
	for _, a := range Algorithms() {
		t.Run(string(a), func(t *testing.T) {
			c := NewManualClock(epoch)
			l, _ := New(Config{Algorithm: a, Limit: 100, Window: time.Second}, WithClock(c))
			var allowed atomic.Int64
			var wg sync.WaitGroup
			stop := make(chan struct{})
			go func() {
				for range 1000 {
					c.Advance(time.Millisecond)
				}
				close(stop)
			}()
			for range 8 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					for {
						select {
						case <-stop:
							return
						default:
							if l.Allow() {
								allowed.Add(1)
							}
						}
					}
				}()
			}
			wg.Wait()
			// One second of virtual time: at most one window of initial
			// allowance plus one second of rate.
			if got := allowed.Load(); got > 201 {
				t.Fatalf("allowed %d in one virtual second", got)
			}
		})
	}
}
