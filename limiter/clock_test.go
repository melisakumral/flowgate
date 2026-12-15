package limiter

import (
	"sync"
	"testing"
	"time"
)

var epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestManualClockAdvanceAndSet(t *testing.T) {
	c := NewManualClock(epoch)
	if !c.Now().Equal(epoch) {
		t.Fatalf("start = %v", c.Now())
	}
	c.Advance(1500 * time.Millisecond)
	if got := c.Now().Sub(epoch); got != 1500*time.Millisecond {
		t.Fatalf("after advance = %v", got)
	}
	c.Advance(-time.Hour)
	c.Set(epoch) // earlier: ignored
	if got := c.Now().Sub(epoch); got != 1500*time.Millisecond {
		t.Fatalf("clock moved backwards: %v", got)
	}
	c.Set(epoch.Add(time.Minute))
	if got := c.Now().Sub(epoch); got != time.Minute {
		t.Fatalf("after set = %v", got)
	}
}

func TestManualClockConcurrent(t *testing.T) {
	c := NewManualClock(epoch)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 1000 {
				c.Advance(time.Millisecond)
				_ = c.Now()
			}
		}()
	}
	wg.Wait()
	if got := c.Now().Sub(epoch); got != 8*time.Second {
		t.Fatalf("total = %v, want 8s", got)
	}
}

func TestSystemClockMoves(t *testing.T) {
	c := SystemClock()
	a := c.Now()
	if c.Now().Before(a) {
		t.Fatal("system clock went backwards")
	}
}
