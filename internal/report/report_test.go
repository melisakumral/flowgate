package report

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/flowgate/internal/bench"
	"github.com/melisakumral/flowgate/internal/sim"
	"github.com/melisakumral/flowgate/internal/traffic"
	"github.com/melisakumral/flowgate/limiter"
)

func race(t *testing.T) *sim.Race {
	t.Helper()
	p, _ := traffic.Lookup("burst")
	r, err := sim.RunProfile(p, 1, sim.DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestParseFormat(t *testing.T) {
	for in, want := range map[string]Format{"": Table, "TABLE": Table, "json": JSON, "md": Markdown, "markdown": Markdown} {
		if got, err := ParseFormat(in); err != nil || got != want {
			t.Fatalf("%q -> %q %v", in, got, err)
		}
	}
	if _, err := ParseFormat("xml"); err == nil {
		t.Fatal("xml accepted")
	}
}

func TestRaceTable(t *testing.T) {
	var b bytes.Buffer
	if err := Race(&b, race(t), Table); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	for _, want := range []string{"profile burst", "ALGORITHM", "Token bucket", "Leaky bucket", "Fixed window", "Sliding window", "OVERSHOOT", "  * "} {
		if !strings.Contains(out, want) {
			t.Fatalf("table lacks %q:\n%s", want, out)
		}
	}
}

func TestRaceMarkdownAndJSON(t *testing.T) {
	r := race(t)
	var md bytes.Buffer
	if err := Race(&md, r, Markdown); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(md.String(), "## Race: profile burst") || !strings.Contains(md.String(), "|---|") || !strings.Contains(md.String(), "\n- ") {
		t.Fatalf("markdown:\n%s", md.String())
	}
	var js bytes.Buffer
	if err := Race(&js, r, JSON); err != nil {
		t.Fatal(err)
	}
	var back sim.Race
	if err := json.Unmarshal(js.Bytes(), &back); err != nil {
		t.Fatal(err)
	}
	if len(back.Results) != 4 || back.Results[0].Algorithm != limiter.TokenBucket || len(back.Results[0].Timeline) == 0 {
		t.Fatalf("json round trip lost data: %+v", back.Results)
	}
}

func TestProfilesAllFormats(t *testing.T) {
	var rows []ProfileRow
	for _, p := range traffic.Builtin() {
		a, _ := traffic.Generate(p, 1)
		rows = append(rows, ProfileRow{Profile: p, Stats: traffic.Summarize(a, p.Duration, time.Second)})
	}
	for _, f := range []Format{Table, Markdown, JSON} {
		var b bytes.Buffer
		if err := Profiles(&b, rows, f); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), "wave") {
			t.Fatalf("%s output lacks the wave profile", f)
		}
	}
	var b bytes.Buffer
	_ = Profiles(&b, rows, Table)
	if !strings.ContainsAny(b.String(), "▁█") {
		t.Fatal("no sparkline in table")
	}
}

func TestBenchFormats(t *testing.T) {
	rs := []bench.Result{{Algorithm: limiter.FixedWindow, Title: "Fixed window", Goroutines: 2, Ops: 10, NsPerOp: 31.5, OpsPerSec: 3.1e7, Elapsed: 900 * time.Microsecond}}
	for f, want := range map[Format]string{Table: "31.5", Markdown: "| Fixed window | 2 | 10 |", JSON: `"nsPerOp": 31.5`} {
		var b bytes.Buffer
		if err := Bench(&b, rs, f); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(b.String(), want) {
			t.Fatalf("%s lacks %q:\n%s", f, want, b.String())
		}
	}
}

func TestSparklineAndEscaping(t *testing.T) {
	if got := Sparkline([]int{0, 1, 2, 3, 4, 5, 6, 7}, 8); got != "▁▂▃▄▅▆▇█" {
		t.Fatalf("sparkline = %q", got)
	}
	if got := Sparkline([]int{1, 1, 9, 9}, 2); got != "▁█" {
		t.Fatalf("downsampled = %q", got)
	}
	if Sparkline(nil, 5) != "" || Sparkline([]int{0, 0}, 4) != "▁▁" {
		t.Fatal("edge cases")
	}
	var b bytes.Buffer
	_ = grid{head: []string{"a|b"}, rows: [][]string{{"c"}}}.markdown(&b)
	if !strings.Contains(b.String(), `a\|b`) {
		t.Fatalf("pipe not escaped: %s", b.String())
	}
	if dur(0) != "0" || dur(1500*time.Microsecond) != "2ms" || dur(1234*time.Millisecond) != "1.23s" || dur(500) != "1µs" {
		t.Fatal(dur(500))
	}
}
