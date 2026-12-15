package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/melisakumral/flowgate/internal/report"
	"github.com/melisakumral/flowgate/internal/sim"
	"github.com/melisakumral/flowgate/internal/traffic"
	"github.com/melisakumral/flowgate/limiter"
)

func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// policy holds the limit every algorithm is held to.
type policy struct {
	limit  int
	window time.Duration
	burst  int
	algos  string
}

func (p *policy) bind(fs *flag.FlagSet) {
	d := sim.DefaultOptions()
	fs.IntVar(&p.limit, "limit", d.Limit, "requests allowed per window")
	fs.DurationVar(&p.window, "window", d.Window, "window length, e.g. 1s or 1m")
	fs.IntVar(&p.burst, "burst", d.Burst, "token bucket burst and leaky bucket queue size (0 = limit)")
	fs.StringVar(&p.algos, "algos", "all", "comma-separated algorithms: token, leaky, fixed, sliding")
}

func parseAlgos(s string) ([]limiter.Algorithm, error) {
	if strings.TrimSpace(s) == "" || strings.EqualFold(s, "all") {
		return limiter.Algorithms(), nil
	}
	var out []limiter.Algorithm
	seen := map[limiter.Algorithm]bool{}
	for _, part := range strings.Split(s, ",") {
		a, err := limiter.ParseAlgorithm(part)
		if err != nil {
			return nil, err
		}
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	return out, nil
}

func (p *policy) options() (sim.Options, error) {
	algos, err := parseAlgos(p.algos)
	if err != nil {
		return sim.Options{}, err
	}
	o := sim.DefaultOptions()
	o.Limit, o.Window, o.Burst, o.Algorithms = p.limit, p.window, p.burst, algos
	if p.limit < 1 || p.window <= 0 || p.burst < 0 {
		return o, errors.New("-limit must be at least 1, -window positive and -burst not negative")
	}
	return o, nil
}

// load holds the traffic selection shared by race and profile.
type load struct {
	profile  string
	seed     uint64
	duration time.Duration
	rate     float64
}

func (l *load) bind(fs *flag.FlagSet, def string) {
	fs.StringVar(&l.profile, "profile", def, "traffic profile: burst, steady, wave or all")
	fs.Uint64Var(&l.seed, "seed", 1, "random seed; the same seed gives the same arrivals")
	fs.DurationVar(&l.duration, "duration", 0, "simulated time (default: the profile's, 1m)")
	fs.Float64Var(&l.rate, "rate", 0, "override the profile's base requests per second")
}

// profiles resolves the selection, applying overrides.
func (l *load) profiles() ([]traffic.Profile, error) {
	var ps []traffic.Profile
	if strings.EqualFold(l.profile, "all") {
		ps = traffic.Builtin()
	} else {
		p, err := traffic.Lookup(l.profile)
		if err != nil {
			return nil, err
		}
		ps = []traffic.Profile{p}
	}
	if l.duration < 0 || l.rate < 0 {
		return nil, errors.New("-duration and -rate must not be negative")
	}
	if l.duration > 24*time.Hour {
		return nil, fmt.Errorf("-duration %v is longer than the 24h maximum", l.duration)
	}
	for i := range ps {
		if l.duration > 0 {
			ps[i].Duration = l.duration
		}
		if l.rate > 0 {
			ps[i].Rate = l.rate
		}
	}
	return ps, nil
}

func formatFlag(fs *flag.FlagSet) *string {
	return fs.String("format", "table", "output format: table, json or markdown")
}

func parseFormat(s string) (report.Format, error) { return report.ParseFormat(s) }

// parseArgs parses flags that may appear before, between or after the
// positional arguments. A lone "--" ends flag parsing.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if len(rest) == 0 {
			return pos, nil
		}
		if rest[0] == "--" {
			return append(pos, rest[1:]...), nil
		}
		pos = append(pos, rest[0])
		args = rest[1:]
	}
}

// noPositional rejects stray arguments.
func noPositional(pos []string) error {
	if len(pos) > 0 {
		return fmt.Errorf("unexpected argument %q", pos[0])
	}
	return nil
}
