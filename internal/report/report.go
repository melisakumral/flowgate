// Package report renders races, traffic profiles and benchmarks as an
// aligned text table, JSON or Markdown.
package report

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/melisakumral/flowgate/internal/bench"
	"github.com/melisakumral/flowgate/internal/sim"
	"github.com/melisakumral/flowgate/internal/traffic"
)

// Format is an output format.
type Format string

// The supported formats.
const (
	Table    Format = "table"
	JSON     Format = "json"
	Markdown Format = "markdown"
)

// ParseFormat accepts table, json, markdown or md.
func ParseFormat(s string) (Format, error) {
	switch strings.ToLower(s) {
	case "table", "":
		return Table, nil
	case "json":
		return JSON, nil
	case "markdown", "md":
		return Markdown, nil
	}
	return "", fmt.Errorf("unknown format %q (want table, json or markdown)", s)
}

// grid is a header plus rows, rendered by any format.
type grid struct {
	head []string
	rows [][]string
}

func (g grid) table(w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, strings.Join(g.head, "\t"))
	for _, r := range g.rows {
		_, _ = fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	return tw.Flush()
}

func (g grid) markdown(w io.Writer) error {
	esc := func(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
	line := func(cells []string) string {
		out := make([]string, len(cells))
		for i, c := range cells {
			out[i] = esc(c)
		}
		return "| " + strings.Join(out, " | ") + " |"
	}
	sep := make([]string, len(g.head))
	for i := range sep {
		sep[i] = "---"
	}
	_, err := fmt.Fprintln(w, line(g.head))
	_, _ = fmt.Fprintln(w, "|"+strings.Join(sep, "|")+"|")
	for _, r := range g.rows {
		_, _ = fmt.Fprintln(w, line(r))
	}
	return err
}

func writeJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func pct(f float64) string { return fmt.Sprintf("%.1f%%", f*100) }

func dur(d time.Duration) string {
	switch {
	case d == 0:
		return "0"
	case d < time.Millisecond:
		return d.Round(time.Microsecond).String()
	case d < time.Second:
		return d.Round(time.Millisecond).String()
	}
	return d.Round(10 * time.Millisecond).String()
}

// Race writes the comparison of every algorithm in r.
func Race(w io.Writer, r *sim.Race, f Format) error {
	if f == JSON {
		return writeJSON(w, r)
	}
	g := grid{head: []string{"ALGORITHM", "ACCEPTED", "REJECTED", "ACCEPT", "PEAK/WINDOW", "OVERSHOOT", "P95 DELAY", "MAX DELAY", "LOCKOUT"}}
	for _, x := range r.Results {
		g.rows = append(g.rows, []string{
			x.Title, fmt.Sprint(x.Accepted), fmt.Sprint(x.Rejected), pct(x.AcceptRatio),
			fmt.Sprint(x.PeakWindow), fmt.Sprintf("%.2fx", x.Overshoot),
			dur(x.P95Delay), dur(x.MaxDelay), dur(x.LongestDrought),
		})
	}
	o := r.Options
	title := fmt.Sprintf("profile %s, %d arrivals over %v, limit %d per %v, burst %d, seed %d",
		r.Profile.Name, r.Arrivals, r.Profile.Duration, o.Limit, o.Window, o.Burst, r.Seed)
	if f == Markdown {
		_, _ = fmt.Fprintf(w, "## Race: %s\n\n", title)
		if err := g.markdown(w); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(w)
		for _, n := range r.Notes {
			_, _ = fmt.Fprintf(w, "- %s\n", n)
		}
		return nil
	}
	_, _ = fmt.Fprintln(w, title)
	_, _ = fmt.Fprintln(w)
	if err := g.table(w); err != nil {
		return err
	}
	if len(r.Notes) > 0 {
		_, _ = fmt.Fprintln(w)
	}
	for _, n := range r.Notes {
		_, _ = fmt.Fprintf(w, "  * %s\n", n)
	}
	return nil
}

// RaceList writes several races as one JSON array.
func RaceList(w io.Writer, rs []*sim.Race) error { return writeJSON(w, rs) }

// ProfileRow pairs a profile with the statistics of its arrivals.
type ProfileRow struct {
	Profile traffic.Profile `json:"profile"`
	Stats   traffic.Stats   `json:"stats"`
}

// Profiles writes a summary of traffic profiles with a rate sparkline.
func Profiles(w io.Writer, rows []ProfileRow, f Format) error {
	if f == JSON {
		return writeJSON(w, rows)
	}
	g := grid{head: []string{"PROFILE", "KIND", "ARRIVALS", "MEAN/S", "PEAK/S", "CV", "SHAPE"}}
	for _, r := range rows {
		g.rows = append(g.rows, []string{
			r.Profile.Name, string(r.Profile.Kind), fmt.Sprint(r.Stats.Arrivals),
			fmt.Sprintf("%.1f", r.Stats.MeanRate), fmt.Sprintf("%.0f", r.Stats.PeakRate),
			fmt.Sprintf("%.2f", r.Stats.CV), Sparkline(r.Stats.Counts, 40),
		})
	}
	if f == Markdown {
		_, _ = fmt.Fprint(w, "## Traffic profiles\n\n")
		if err := g.markdown(w); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(w)
		for _, r := range rows {
			_, _ = fmt.Fprintf(w, "- **%s**: %s\n", r.Profile.Name, r.Profile.Description)
		}
		return nil
	}
	return g.table(w)
}

// Bench writes benchmark results.
func Bench(w io.Writer, rs []bench.Result, f Format) error {
	if f == JSON {
		return writeJSON(w, rs)
	}
	g := grid{head: []string{"ALGORITHM", "GOROUTINES", "OPS", "NS/OP", "OPS/SEC", "ELAPSED"}}
	for _, r := range rs {
		g.rows = append(g.rows, []string{
			r.Title, fmt.Sprint(r.Goroutines), fmt.Sprint(r.Ops),
			fmt.Sprintf("%.1f", r.NsPerOp), fmt.Sprintf("%.0f", r.OpsPerSec), dur(r.Elapsed),
		})
	}
	if f == Markdown {
		_, _ = fmt.Fprint(w, "## Benchmark\n\n")
		return g.markdown(w)
	}
	return g.table(w)
}

var ticks = []rune("▁▂▃▄▅▆▇█")

// Sparkline draws counts as block characters, averaging them down to at
// most width cells.
func Sparkline(counts []int, width int) string {
	if len(counts) == 0 || width < 1 {
		return ""
	}
	cells := min(width, len(counts))
	vals := make([]float64, cells)
	hi := 0.0
	for i := range cells {
		lo, up := i*len(counts)/cells, (i+1)*len(counts)/cells
		sum := 0
		for _, c := range counts[lo:up] {
			sum += c
		}
		vals[i] = float64(sum) / float64(up-lo)
		hi = max(hi, vals[i])
	}
	var b strings.Builder
	for _, v := range vals {
		k := 0
		if hi > 0 {
			k = int(v / hi * float64(len(ticks)-1))
		}
		b.WriteRune(ticks[k])
	}
	return b.String()
}
