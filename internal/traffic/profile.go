// Package traffic describes synthetic request loads (steady, bursty and
// wave-shaped) and turns them into deterministic arrival times. Nothing
// here touches the network: arrivals are offsets on a virtual time line.
package traffic

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// Kind is the shape of a traffic profile.
type Kind string

// The supported shapes.
const (
	Steady Kind = "steady"
	Burst  Kind = "burst"
	Wave   Kind = "wave"
)

// Profile is a request rate as a function of time.
type Profile struct {
	Name        string        `json:"name"`
	Kind        Kind          `json:"kind"`
	Description string        `json:"description"`
	Rate        float64       `json:"rate"` // base requests per second
	Duration    time.Duration `json:"duration"`

	// Burst: every Every, the rate jumps to Rate*Factor for Length.
	Every  time.Duration `json:"every,omitempty"`
	Length time.Duration `json:"length,omitempty"`
	Factor float64       `json:"factor,omitempty"`

	// Wave: the rate swings by Amplitude (0..1) of Rate over Period.
	Period    time.Duration `json:"period,omitempty"`
	Amplitude float64       `json:"amplitude,omitempty"`
}

// Builtin returns the three demo profiles. They have nearly the same mean
// rate, so a race shows how each algorithm copes with the shape of the
// load rather than its size.
func Builtin() []Profile {
	return []Profile{
		{
			Name: "burst", Kind: Burst, Rate: 6, Duration: time.Minute,
			Every: 15 * time.Second, Length: 2 * time.Second, Factor: 8,
			Description: "Quiet baseline with a short spike at eight times the rate every 15 seconds, like a flash sale or a retry storm.",
		},
		{
			Name: "steady", Kind: Steady, Rate: 12, Duration: time.Minute,
			Description: "Constant random arrivals slightly above the limit, like a busy but healthy API.",
		},
		{
			Name: "wave", Kind: Wave, Rate: 12, Duration: time.Minute,
			Period: 20 * time.Second, Amplitude: 0.85,
			Description: "Load that rises and falls on a 20 second cycle, like daily traffic compressed into seconds.",
		},
	}
}

// Lookup finds a built-in profile by name.
func Lookup(name string) (Profile, error) {
	names := make([]string, 0, 3)
	for _, p := range Builtin() {
		if strings.EqualFold(p.Name, name) {
			return p, nil
		}
		names = append(names, p.Name)
	}
	sort.Strings(names)
	return Profile{}, fmt.Errorf("unknown traffic profile %q (want %s)", name, strings.Join(names, ", "))
}

// Validate reports a profile that cannot generate traffic.
func (p Profile) Validate() error {
	switch {
	case p.Rate <= 0:
		return fmt.Errorf("profile %s: rate must be positive", p.Name)
	case p.Duration <= 0:
		return fmt.Errorf("profile %s: duration must be positive", p.Name)
	}
	switch p.Kind {
	case Steady:
	case Burst:
		if p.Every <= 0 || p.Length <= 0 || p.Length > p.Every || p.Factor < 1 {
			return fmt.Errorf("profile %s: burst needs 0 < length <= every and factor >= 1", p.Name)
		}
	case Wave:
		if p.Period <= 0 || p.Amplitude < 0 || p.Amplitude > 1 {
			return fmt.Errorf("profile %s: wave needs a positive period and amplitude in [0, 1]", p.Name)
		}
	default:
		return fmt.Errorf("profile %s: unknown kind %q", p.Name, p.Kind)
	}
	return nil
}

// inSpike reports whether t falls inside a burst. Spikes start a third of
// the way into each cycle so the run opens on the baseline.
func (p Profile) inSpike(t time.Duration) bool {
	phase := t % p.Every
	start := p.Every / 3
	return phase >= start && phase < start+p.Length
}

// RateAt returns the target request rate at offset t.
func (p Profile) RateAt(t time.Duration) float64 {
	switch p.Kind {
	case Burst:
		if p.inSpike(t) {
			return p.Rate * p.Factor
		}
		return p.Rate
	case Wave:
		// Start at the trough so the first cycle visibly builds up.
		x := 2 * math.Pi * t.Seconds() / p.Period.Seconds()
		return p.Rate * (1 - p.Amplitude*math.Cos(x))
	}
	return p.Rate
}

// PeakRate returns the highest rate the profile asks for.
func (p Profile) PeakRate() float64 {
	switch p.Kind {
	case Burst:
		return p.Rate * p.Factor
	case Wave:
		return p.Rate * (1 + p.Amplitude)
	}
	return p.Rate
}

// MeanRate returns the long-run average rate.
func (p Profile) MeanRate() float64 {
	if p.Kind == Burst && p.Every > 0 {
		f := float64(p.Length) / float64(p.Every)
		return p.Rate * (1 + (p.Factor-1)*f)
	}
	return p.Rate
}
