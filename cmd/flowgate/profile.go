package main

import (
	"fmt"
	"io"
	"time"

	"github.com/melisakumral/flowgate/internal/report"
	"github.com/melisakumral/flowgate/internal/traffic"
)

func init() {
	register(command{
		name:    "profile",
		usage:   "profile [flags] [profile]",
		summary: "describe the synthetic traffic profiles and their shape",
		run:     runProfile,
	})
}

func runProfile(args []string, stdout, stderr io.Writer) error {
	var ld load
	fs := newFlagSet("profile", stderr)
	ld.bind(fs, "all")
	format := formatFlag(fs)
	bucket := fs.Duration("bucket", time.Second, "width of one bucket in the rate counts")
	arrivals := fs.Bool("arrivals", false, "print every arrival offset instead of a summary")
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
	if *bucket <= 0 {
		return fmt.Errorf("-bucket must be positive")
	}
	ps, err := ld.profiles()
	if err != nil {
		return err
	}
	rows := make([]report.ProfileRow, 0, len(ps))
	for _, p := range ps {
		a, err := traffic.Generate(p, ld.seed)
		if err != nil {
			return err
		}
		if *arrivals {
			for _, at := range a {
				_, _ = fmt.Fprintf(stdout, "%s\t%.3f\n", p.Name, at.Seconds())
			}
			continue
		}
		rows = append(rows, report.ProfileRow{Profile: p, Stats: traffic.Summarize(a, p.Duration, *bucket)})
	}
	if *arrivals {
		return nil
	}
	return report.Profiles(stdout, rows, f)
}
