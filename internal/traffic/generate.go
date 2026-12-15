package traffic

import (
	"math"
	"math/rand/v2"
	"time"
)

// Generate returns the arrival offsets of p, sorted and within
// [0, p.Duration). The same profile and seed always give the same
// arrivals. Arrivals follow a Poisson process whose rate follows
// p.RateAt, drawn by thinning a process at the peak rate.
func Generate(p Profile, seed uint64) ([]time.Duration, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	// Reproducible simulation noise, not a secret: a seeded PRNG is the point.
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15)) // #nosec G404
	peak := p.PeakRate()
	out := make([]time.Duration, 0, int(p.MeanRate()*p.Duration.Seconds()*1.1)+8)
	var t float64 // seconds
	end := p.Duration.Seconds()
	for {
		t += rng.ExpFloat64() / peak
		if t >= end {
			return out, nil
		}
		at := time.Duration(t * float64(time.Second))
		if rng.Float64()*peak <= p.RateAt(at) {
			out = append(out, at)
		}
	}
}

// Stats summarises a list of arrivals.
type Stats struct {
	Arrivals int     `json:"arrivals"`
	MeanRate float64 `json:"meanRate"` // observed requests per second
	PeakRate float64 `json:"peakRate"` // busiest bucket, per second
	// CV is the coefficient of variation of the per-bucket counts: 0 for
	// perfectly even traffic, higher for burstier traffic.
	CV float64 `json:"cv"`
	// Counts holds the arrivals per bucket.
	Counts []int         `json:"counts"`
	Bucket time.Duration `json:"bucket"`
}

// Summarize counts arrivals in buckets of the given width over duration.
func Summarize(arrivals []time.Duration, duration, bucket time.Duration) Stats {
	if bucket <= 0 {
		bucket = time.Second
	}
	n := int((duration + bucket - 1) / bucket)
	if n < 1 {
		n = 1
	}
	s := Stats{Arrivals: len(arrivals), Counts: make([]int, n), Bucket: bucket}
	for _, a := range arrivals {
		i := int(a / bucket)
		if i >= 0 && i < n {
			s.Counts[i]++
		}
	}
	if duration > 0 {
		s.MeanRate = float64(len(arrivals)) / duration.Seconds()
	}
	var sum, sq float64
	peak := 0
	for _, c := range s.Counts {
		sum += float64(c)
		sq += float64(c) * float64(c)
		peak = max(peak, c)
	}
	s.PeakRate = float64(peak) / bucket.Seconds()
	mean := sum / float64(n)
	if mean > 0 {
		s.CV = math.Sqrt(math.Max(0, sq/float64(n)-mean*mean)) / mean
	}
	return s
}
