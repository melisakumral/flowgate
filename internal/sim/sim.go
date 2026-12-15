// Package sim races rate limiting algorithms against the same arrivals on
// virtual time. Each limiter gets its own ManualClock, which is moved to
// every arrival in turn, so a minute of traffic is simulated in
// microseconds and every run is reproducible.
package sim

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/melisakumral/flowgate/internal/traffic"
	"github.com/melisakumral/flowgate/limiter"
)

// Epoch is the virtual start time. It sits on a whole minute so window
// boundaries fall on round offsets.
var Epoch = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

// Options is the policy every algorithm in a race is held to.
type Options struct {
	Limit  int           `json:"limit"`
	Window time.Duration `json:"window"`
	Burst  int           `json:"burst"`
	// Bucket is the width of a timeline point (default 500ms).
	Bucket time.Duration `json:"bucket"`
	// Algorithms to race; empty means all four.
	Algorithms []limiter.Algorithm `json:"algorithms"`
}

// DefaultOptions is 10 requests per second with bursts of 10.
func DefaultOptions() Options {
	return Options{Limit: 10, Window: time.Second, Burst: 10, Bucket: 500 * time.Millisecond}
}

func (o *Options) normalize() error {
	if o.Bucket <= 0 {
		o.Bucket = 500 * time.Millisecond
	}
	if len(o.Algorithms) == 0 {
		o.Algorithms = limiter.Algorithms()
	}
	for _, a := range o.Algorithms {
		if err := (limiter.Config{Algorithm: a, Limit: o.Limit, Window: o.Window, Burst: o.Burst}).Validate(); err != nil {
			return err
		}
	}
	return nil
}

// Point is one slice of the timeline.
type Point struct {
	T        float64 `json:"t"` // seconds since the start, at the end of the slice
	Arrived  int     `json:"arrived"`
	Accepted int     `json:"accepted"`
	Rejected int     `json:"rejected"`
	Served   int     `json:"served"` // requests that reached the backend in this slice
	Level    float64 `json:"level"`  // bucket or window fill in [0, 1]
}

// Result is how one algorithm handled the arrivals.
type Result struct {
	Algorithm   limiter.Algorithm `json:"algorithm"`
	Title       string            `json:"title"`
	Arrivals    int               `json:"arrivals"`
	Accepted    int               `json:"accepted"`
	Rejected    int               `json:"rejected"`
	AcceptRatio float64           `json:"acceptRatio"`
	// Delays of accepted requests (non-zero only for the leaky bucket).
	MeanDelay time.Duration `json:"meanDelay"`
	P50Delay  time.Duration `json:"p50Delay"`
	P95Delay  time.Duration `json:"p95Delay"`
	P99Delay  time.Duration `json:"p99Delay"`
	MaxDelay  time.Duration `json:"maxDelay"`
	// MeanRetry is the average RetryAfter given to rejected requests.
	MeanRetry time.Duration `json:"meanRetry"`
	// PeakWindow is the most requests the backend received in any
	// window-long span; Overshoot is PeakWindow / Limit.
	PeakWindow int     `json:"peakWindow"`
	Overshoot  float64 `json:"overshoot"`
	// LongestDrought is the longest stretch with arrivals but no
	// accepted request: how long clients were locked out.
	LongestDrought time.Duration `json:"longestDrought"`
	Timeline       []Point       `json:"timeline"`
}

// Race is the outcome of one simulation.
type Race struct {
	Profile  traffic.Profile `json:"profile"`
	Seed     uint64          `json:"seed"`
	Options  Options         `json:"options"`
	Arrivals int             `json:"arrivals"`
	Results  []Result        `json:"results"`
	Best     Best            `json:"best"`
	Notes    []string        `json:"notes"`
}

// Run races the configured algorithms over the given arrivals, which must
// be sorted offsets within the profile's duration.
func Run(p traffic.Profile, arrivals []time.Duration, opt Options) (*Race, error) {
	if err := opt.normalize(); err != nil {
		return nil, err
	}
	if !slices.IsSorted(arrivals) {
		return nil, errors.New("sim: arrivals must be sorted")
	}
	r := &Race{Profile: p, Options: opt, Arrivals: len(arrivals)}
	for _, a := range opt.Algorithms {
		res, err := runOne(a, p.Duration, arrivals, opt)
		if err != nil {
			return nil, err
		}
		r.Results = append(r.Results, res)
	}
	r.Best = pickBest(r.Results)
	r.Notes = notes(r)
	return r, nil
}

// RunProfile generates the arrivals for p with seed and races them.
func RunProfile(p traffic.Profile, seed uint64, opt Options) (*Race, error) {
	arr, err := traffic.Generate(p, seed)
	if err != nil {
		return nil, err
	}
	r, err := Run(p, arr, opt)
	if err != nil {
		return nil, err
	}
	r.Seed = seed
	return r, nil
}

func runOne(a limiter.Algorithm, duration time.Duration, arrivals []time.Duration, opt Options) (Result, error) {
	clock := limiter.NewManualClock(Epoch)
	l, err := limiter.New(limiter.Config{Algorithm: a, Limit: opt.Limit, Window: opt.Window, Burst: opt.Burst}, limiter.WithClock(clock))
	if err != nil {
		return Result{}, err
	}
	res := Result{Algorithm: a, Title: a.Title(), Arrivals: len(arrivals)}
	n := int((duration + opt.Bucket - 1) / opt.Bucket)
	if last := len(arrivals); last > 0 && arrivals[last-1] >= duration {
		n = int(arrivals[last-1]/opt.Bucket) + 1
	}
	res.Timeline = make([]Point, max(n, 1))
	var delays []time.Duration
	var served []time.Duration // when each accepted request reaches the backend
	var retrySum time.Duration
	var lastOK, droughtFrom time.Duration = -1, -1
	i := 0
	for b := range res.Timeline {
		end := time.Duration(b+1) * opt.Bucket
		pt := &res.Timeline[b]
		pt.T = end.Seconds()
		for ; i < len(arrivals) && arrivals[i] < end; i++ {
			at := arrivals[i]
			clock.Set(Epoch.Add(at))
			d := l.Take(1)
			pt.Arrived++
			if d.Allowed {
				pt.Accepted++
				res.Accepted++
				delays = append(delays, d.Delay)
				served = append(served, at+d.Delay)
				if droughtFrom >= 0 {
					res.LongestDrought = max(res.LongestDrought, at-droughtFrom)
				}
				lastOK, droughtFrom = at, -1
			} else {
				pt.Rejected++
				res.Rejected++
				retrySum += d.RetryAfter
				if droughtFrom < 0 {
					droughtFrom = at
					if lastOK >= 0 {
						droughtFrom = lastOK
					}
				}
			}
		}
		clock.Set(Epoch.Add(end))
		pt.Level = l.Snapshot().Level()
	}
	if droughtFrom >= 0 && len(arrivals) > 0 {
		res.LongestDrought = max(res.LongestDrought, arrivals[len(arrivals)-1]-droughtFrom)
	}
	for _, s := range served {
		if b := int(s / opt.Bucket); b < len(res.Timeline) {
			res.Timeline[b].Served++
		}
	}
	if res.Arrivals > 0 {
		res.AcceptRatio = float64(res.Accepted) / float64(res.Arrivals)
	}
	if res.Rejected > 0 {
		res.MeanRetry = retrySum / time.Duration(res.Rejected)
	}
	fillDelays(&res, delays)
	slices.Sort(served)
	res.PeakWindow = PeakInWindow(served, opt.Window)
	res.Overshoot = float64(res.PeakWindow) / float64(opt.Limit)
	return res, nil
}

func fillDelays(res *Result, delays []time.Duration) {
	if len(delays) == 0 {
		return
	}
	var sum time.Duration
	for _, d := range delays {
		sum += d
	}
	res.MeanDelay = sum / time.Duration(len(delays))
	slices.Sort(delays)
	res.P50Delay = Percentile(delays, 0.50)
	res.P95Delay = Percentile(delays, 0.95)
	res.P99Delay = Percentile(delays, 0.99)
	res.MaxDelay = delays[len(delays)-1]
}

// Percentile returns the q-quantile (0..1) of sorted values using the
// nearest-rank method.
func Percentile(sorted []time.Duration, q float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	k := int(q*float64(len(sorted))+0.999999) - 1
	k = min(max(k, 0), len(sorted)-1)
	return sorted[k]
}

// PeakInWindow returns the most sorted timestamps that fall in any
// half-open span [t, t+window).
func PeakInWindow(sorted []time.Duration, window time.Duration) int {
	best, lo := 0, 0
	for hi, t := range sorted {
		for t-sorted[lo] >= window {
			lo++
		}
		best = max(best, hi-lo+1)
	}
	return best
}

// Best names the winning algorithm for each headline metric.
type Best struct {
	Throughput limiter.Algorithm `json:"throughput"` // highest accept ratio
	Smoothness limiter.Algorithm `json:"smoothness"` // lowest overshoot
	Latency    limiter.Algorithm `json:"latency"`    // lowest p95 delay, then fewest rejections
	Fairness   limiter.Algorithm `json:"fairness"`   // shortest lockout
}

func pickBest(rs []Result) Best {
	if len(rs) == 0 {
		return Best{}
	}
	pick := func(better func(a, b Result) bool) limiter.Algorithm {
		w := rs[0]
		for _, r := range rs[1:] {
			if better(r, w) {
				w = r
			}
		}
		return w.Algorithm
	}
	return Best{
		Throughput: pick(func(a, b Result) bool { return a.AcceptRatio > b.AcceptRatio }),
		Smoothness: pick(func(a, b Result) bool {
			if a.Overshoot != b.Overshoot {
				return a.Overshoot < b.Overshoot
			}
			return a.AcceptRatio > b.AcceptRatio
		}),
		Latency: pick(func(a, b Result) bool {
			if a.P95Delay != b.P95Delay {
				return a.P95Delay < b.P95Delay
			}
			return a.AcceptRatio > b.AcceptRatio
		}),
		Fairness: pick(func(a, b Result) bool { return a.LongestDrought < b.LongestDrought }),
	}
}

func notes(r *Race) []string {
	var out []string
	for _, x := range r.Results {
		switch {
		case x.Overshoot >= 1.3:
			out = append(out, fmt.Sprintf("%s let %d requests through in one %v span, %.1fx the limit.",
				x.Title, x.PeakWindow, r.Options.Window, x.Overshoot))
		case x.P95Delay > 0:
			out = append(out, fmt.Sprintf("%s kept the backend at the limit but queued requests for up to %v (p95 %v).",
				x.Title, x.MaxDelay.Round(time.Millisecond), x.P95Delay.Round(time.Millisecond)))
		}
	}
	if b := r.Result(r.Best.Throughput); b != nil {
		out = append(out, fmt.Sprintf("%s accepted the most traffic: %.1f%% of %d requests.",
			b.Title, b.AcceptRatio*100, r.Arrivals))
	}
	if b := r.Result(r.Best.Fairness); b != nil && b.LongestDrought > 0 {
		out = append(out, fmt.Sprintf("%s had the shortest lockout: clients waited at most %v for an accepted request.",
			b.Title, b.LongestDrought.Round(time.Millisecond)))
	}
	return out
}

// Result returns the result for algorithm a, or nil.
func (r *Race) Result(a limiter.Algorithm) *Result {
	for i := range r.Results {
		if r.Results[i].Algorithm == a {
			return &r.Results[i]
		}
	}
	return nil
}
