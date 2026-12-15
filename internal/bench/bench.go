// Package bench measures the real cost of each limiter: how many Take
// calls per second it sustains on the wall clock, alone and under
// contention from many goroutines.
package bench

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/melisakumral/flowgate/limiter"
)

// Options configures a benchmark run.
type Options struct {
	Goroutines int // concurrent callers per limiter (default 1)
	Ops        int // Take calls per goroutine (default 100000)
	Algorithms []limiter.Algorithm
}

// Result is the measurement for one algorithm.
type Result struct {
	Algorithm  limiter.Algorithm `json:"algorithm"`
	Title      string            `json:"title"`
	Goroutines int               `json:"goroutines"`
	Ops        int               `json:"ops"`
	Allowed    int64             `json:"allowed"`
	Elapsed    time.Duration     `json:"elapsed"`
	NsPerOp    float64           `json:"nsPerOp"`
	OpsPerSec  float64           `json:"opsPerSec"`
}

// Run benchmarks each algorithm in turn. The limit is set high enough
// that most calls take the allow path, which is the common case in a
// healthy service.
func Run(o Options) ([]Result, error) {
	if o.Goroutines < 1 {
		o.Goroutines = 1
	}
	if o.Ops < 1 {
		o.Ops = 100000
	}
	if o.Goroutines > 1024 {
		return nil, errors.New("bench: at most 1024 goroutines")
	}
	if len(o.Algorithms) == 0 {
		o.Algorithms = limiter.Algorithms()
	}
	out := make([]Result, 0, len(o.Algorithms))
	for _, a := range o.Algorithms {
		l, err := limiter.New(limiter.Config{Algorithm: a, Limit: 1 << 30, Window: time.Second})
		if err != nil {
			return nil, err
		}
		out = append(out, measure(l, o))
	}
	return out, nil
}

func measure(l limiter.Limiter, o Options) Result {
	var allowed atomic.Int64
	var wg sync.WaitGroup
	start := make(chan struct{})
	for range o.Goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			n := int64(0)
			for range o.Ops {
				if l.Take(1).Allowed {
					n++
				}
			}
			allowed.Add(n)
		}()
	}
	t0 := time.Now()
	close(start)
	wg.Wait()
	el := time.Since(t0)
	total := o.Goroutines * o.Ops
	r := Result{
		Algorithm: l.Algorithm(), Title: l.Algorithm().Title(),
		Goroutines: o.Goroutines, Ops: total, Allowed: allowed.Load(), Elapsed: el,
	}
	if el > 0 {
		r.NsPerOp = float64(el.Nanoseconds()) / float64(total)
		r.OpsPerSec = float64(total) / el.Seconds()
	}
	return r
}
