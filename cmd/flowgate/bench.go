package main

import (
	"fmt"
	"io"
	"runtime"

	"github.com/melisakumral/flowgate/internal/bench"
	"github.com/melisakumral/flowgate/internal/report"
)

func init() {
	register(command{
		name:    "bench",
		usage:   "bench [flags]",
		summary: "measure the real cost of each limiter, alone and under contention",
		run:     runBench,
	})
}

func runBench(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("bench", stderr)
	goroutines := fs.Int("goroutines", runtime.GOMAXPROCS(0), "concurrent callers per limiter")
	ops := fs.Int("ops", 200000, "Take calls per goroutine")
	algos := fs.String("algos", "all", "comma-separated algorithms: token, leaky, fixed, sliding")
	format := formatFlag(fs)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if err := noPositional(pos); err != nil {
		return err
	}
	f, err := parseFormat(*format)
	if err != nil {
		return err
	}
	as, err := parseAlgos(*algos)
	if err != nil {
		return err
	}
	if *ops < 1 || *ops > 100_000_000 {
		return fmt.Errorf("-ops must be between 1 and 100000000")
	}
	rs, err := bench.Run(bench.Options{Goroutines: *goroutines, Ops: *ops, Algorithms: as})
	if err != nil {
		return err
	}
	return report.Bench(stdout, rs, f)
}
