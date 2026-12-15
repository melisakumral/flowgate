package server

import (
	"time"

	"github.com/melisakumral/flowgate/internal/sim"
	"github.com/melisakumral/flowgate/internal/traffic"
	"github.com/melisakumral/flowgate/limiter"
)

// AlgoInfo explains one algorithm on the dashboard.
type AlgoInfo struct {
	ID      limiter.Algorithm `json:"id"`
	Title   string            `json:"title"`
	Holds   string            `json:"holds"` // what the bucket contains
	Summary string            `json:"summary"`
	Good    string            `json:"good"`
	Bad     string            `json:"bad"`
}

// Algorithms describes the four algorithms for the About and Buckets pages.
func Algorithms() []AlgoInfo {
	return []AlgoInfo{
		{limiter.TokenBucket, "Token bucket", "tokens",
			"Tokens drip into a bucket at the limit rate. Each request spends one; an empty bucket means rejection.",
			"Absorbs short bursts and never delays a request.",
			"A full bucket lets a burst of its whole size through at once."},
		{limiter.LeakyBucket, "Leaky bucket", "queued",
			"Requests pour into a bucket that leaks at a constant rate. Overflow is rejected; the rest wait their turn.",
			"Perfectly smooth output: the backend never sees more than the rate.",
			"Requests wait in line, so latency grows with the queue."},
		{limiter.FixedWindow, "Fixed window", "counted",
			"Time is cut into fixed windows, each with its own counter that resets at the boundary.",
			"One counter per key: the cheapest algorithm to run and to store.",
			"Traffic at the end of one window and the start of the next can double the rate."},
		{limiter.SlidingWindow, "Sliding window", "weighted",
			"Blends the previous and the current window counter by how far into the window we are.",
			"Smooths the boundary burst of a fixed window with only two counters.",
			"An estimate, so it can be a little too strict or a little too lenient."},
	}
}

// ProfileInfo is a traffic profile with its curve and statistics.
type ProfileInfo struct {
	traffic.Profile
	Stats traffic.Stats `json:"stats"`
	// Curve samples the target rate every half second.
	Curve    []float64 `json:"curve"`
	MeanRate float64   `json:"meanRate"`
	PeakRate float64   `json:"peakRate"`
}

// State is everything the dashboard shows.
type State struct {
	Version    string        `json:"version"`
	Seed       uint64        `json:"seed"`
	Options    sim.Options   `json:"options"`
	Algorithms []AlgoInfo    `json:"algorithms"`
	Profiles   []ProfileInfo `json:"profiles"`
	Races      []*sim.Race   `json:"races"`
	Generated  time.Time     `json:"generated"`
}

// BuildState races every built-in profile with the given policy.
func BuildState(seed uint64, opt sim.Options, version string, now time.Time) (*State, error) {
	st := &State{Version: version, Seed: seed, Options: opt, Algorithms: Algorithms(), Generated: now}
	for _, p := range traffic.Builtin() {
		arr, err := traffic.Generate(p, seed)
		if err != nil {
			return nil, err
		}
		r, err := sim.Run(p, arr, opt)
		if err != nil {
			return nil, err
		}
		r.Seed = seed
		st.Options = r.Options
		st.Races = append(st.Races, r)
		st.Profiles = append(st.Profiles, profileInfo(p, arr))
	}
	return st, nil
}

func profileInfo(p traffic.Profile, arr []time.Duration) ProfileInfo {
	n := int(p.Duration / time.Second)
	curve := make([]float64, 0, n*2)
	for t := time.Duration(0); t < p.Duration; t += 500 * time.Millisecond {
		curve = append(curve, p.RateAt(t))
	}
	return ProfileInfo{
		Profile:  p,
		Stats:    traffic.Summarize(arr, p.Duration, time.Second),
		Curve:    curve,
		MeanRate: p.MeanRate(),
		PeakRate: p.PeakRate(),
	}
}

// Frame is one live replay step sent over the event stream.
type Frame struct {
	Profile string       `json:"profile"`
	Index   int          `json:"index"`
	Frames  int          `json:"frames"`
	T       float64      `json:"t"`
	Algos   []FrameAlgo  `json:"algos"`
	Totals  []FrameTotal `json:"totals"`
}

// FrameAlgo is one algorithm's slice of the timeline.
type FrameAlgo struct {
	Algorithm limiter.Algorithm `json:"algorithm"`
	sim.Point
}

// FrameTotal is the running count since the replay of this profile began.
type FrameTotal struct {
	Accepted int `json:"accepted"`
	Rejected int `json:"rejected"`
}

// frameAt builds frame i of race r.
func frameAt(r *sim.Race, i int) Frame {
	f := Frame{Profile: r.Profile.Name, Index: i}
	for _, x := range r.Results {
		f.Frames = len(x.Timeline)
		if i >= len(x.Timeline) {
			continue
		}
		pt := x.Timeline[i]
		f.T = pt.T
		f.Algos = append(f.Algos, FrameAlgo{Algorithm: x.Algorithm, Point: pt})
		var tot FrameTotal
		for _, p := range x.Timeline[:i+1] {
			tot.Accepted += p.Accepted
			tot.Rejected += p.Rejected
		}
		f.Totals = append(f.Totals, tot)
	}
	return f
}
