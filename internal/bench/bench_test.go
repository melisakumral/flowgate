package bench

import (
	"testing"

	"github.com/melisakumral/flowgate/limiter"
)

func TestRunMeasuresEveryAlgorithm(t *testing.T) {
	// Enough work to register on coarse timers (Windows ticks at ~0.5ms).
	rs, err := Run(Options{Goroutines: 4, Ops: 50000})
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 4 {
		t.Fatalf("got %d results", len(rs))
	}
	for _, r := range rs {
		if r.Ops != 200000 || r.Allowed != 200000 || r.Goroutines != 4 {
			t.Fatalf("%s: %+v", r.Algorithm, r)
		}
		if r.Elapsed <= 0 || r.NsPerOp <= 0 || r.OpsPerSec <= 0 || r.Title == "" {
			t.Fatalf("%s: missing timing %+v", r.Algorithm, r)
		}
	}
}

func TestRunDefaultsAndLimits(t *testing.T) {
	rs, err := Run(Options{Ops: 10, Algorithms: []limiter.Algorithm{limiter.LeakyBucket}})
	if err != nil || len(rs) != 1 || rs[0].Goroutines != 1 {
		t.Fatalf("defaults: %+v %v", rs, err)
	}
	if _, err := Run(Options{Goroutines: 5000}); err == nil {
		t.Fatal("too many goroutines accepted")
	}
	if _, err := Run(Options{Algorithms: []limiter.Algorithm{"bogus"}}); err == nil {
		t.Fatal("unknown algorithm accepted")
	}
}

func BenchmarkTake(b *testing.B) {
	for _, a := range limiter.Algorithms() {
		b.Run(string(a), func(b *testing.B) {
			l, _ := limiter.New(limiter.Config{Algorithm: a, Limit: 1 << 30, Window: 1e9})
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					l.Take(1)
				}
			})
		})
	}
}
