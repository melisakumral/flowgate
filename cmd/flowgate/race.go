package main

import (
	"fmt"
	"io"

	"github.com/melisakumral/flowgate/internal/report"
	"github.com/melisakumral/flowgate/internal/sim"
)

func init() {
	register(command{
		name:    "race",
		usage:   "race [flags] [profile]",
		summary: "run every algorithm against the same traffic and compare",
		run:     runRace,
	})
}

func runRace(args []string, stdout, stderr io.Writer) error {
	var pol policy
	var ld load
	fs := newFlagSet("race", stderr)
	pol.bind(fs)
	ld.bind(fs, "burst")
	format := formatFlag(fs)
	maxOver := fs.Float64("max-overshoot", 0, "exit with status 3 if any algorithm lets more than this multiple of the limit through in one window (0 = off)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) == 1 {
		ld.profile = pos[0]
	} else if err := noPositional(pos); err != nil {
		return err
	}
	f, err := parseFormat(*format)
	if err != nil {
		return err
	}
	opt, err := pol.options()
	if err != nil {
		return err
	}
	ps, err := ld.profiles()
	if err != nil {
		return err
	}
	var races []*sim.Race
	for _, p := range ps {
		r, err := sim.RunProfile(p, ld.seed, opt)
		if err != nil {
			return err
		}
		races = append(races, r)
	}
	if err := writeRaces(stdout, races, f); err != nil {
		return err
	}
	if *maxOver > 0 {
		for _, r := range races {
			for _, x := range r.Results {
				if x.Overshoot > *maxOver {
					_, _ = fmt.Fprintf(stderr, "flowgate race: %s on %s reached %.2fx the limit (max %.2fx)\n",
						x.Title, r.Profile.Name, x.Overshoot, *maxOver)
					return exitError{code: 3}
				}
			}
		}
	}
	return nil
}

func writeRaces(w io.Writer, races []*sim.Race, f report.Format) error {
	if f == report.JSON && len(races) > 1 {
		// One JSON document, not a stream of them.
		return report.RaceList(w, races)
	}
	for i, r := range races {
		if i > 0 {
			_, _ = fmt.Fprintln(w)
		}
		if err := report.Race(w, r, f); err != nil {
			return err
		}
	}
	return nil
}
