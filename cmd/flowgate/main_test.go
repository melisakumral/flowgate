package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

func runCLI(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	code := run(args, &out, &errb)
	return code, out.String(), errb.String()
}

func TestUsageAndVersion(t *testing.T) {
	code, out, _ := runCLI(t)
	for _, c := range []string{"race", "profile", "bench", "serve"} {
		if code != 0 || !strings.Contains(out, "flowgate "+c) {
			t.Fatalf("usage lacks %s: %d\n%s", c, code, out)
		}
	}
	if code, out, _ := runCLI(t, "version"); code != 0 || !strings.HasPrefix(out, "flowgate ") {
		t.Errorf("version: %d %s", code, out)
	}
	if code, _, errs := runCLI(t, "bogus"); code != 2 || !strings.Contains(errs, "unknown command") {
		t.Errorf("unknown command: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "race", "-h"); code != 0 {
		t.Errorf("-h exit %d", code)
	}
}

func TestRace(t *testing.T) {
	code, out, _ := runCLI(t, "race", "burst", "-seed", "3")
	if code != 0 || !strings.Contains(out, "profile burst") || !strings.Contains(out, "Sliding window") || !strings.Contains(out, "seed 3") {
		t.Fatalf("race: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "race", "-profile", "all", "-format", "json", "-algos", "token,fixed,token")
	var races []struct {
		Profile struct{ Name string }
		Results []struct{ Algorithm string }
	}
	if err := json.Unmarshal([]byte(out), &races); err != nil || code != 0 {
		t.Fatalf("json: %v %d", err, code)
	}
	if len(races) != 3 || len(races[0].Results) != 2 || races[0].Results[1].Algorithm != "fixed-window" {
		t.Fatalf("races = %+v", races)
	}
	code, out, _ = runCLI(t, "race", "-profile", "wave", "-format", "markdown", "-limit", "20", "-window", "2s", "-duration", "30s", "-rate", "15")
	if code != 0 || !strings.Contains(out, "## Race: profile wave") || !strings.Contains(out, "limit 20 per 2s") || !strings.Contains(out, "over 30s") {
		t.Fatalf("markdown: %d\n%s", code, out)
	}
}

func TestRaceGateAndErrors(t *testing.T) {
	if code, _, errs := runCLI(t, "race", "-max-overshoot", "1.5"); code != 3 || !strings.Contains(errs, "the limit") {
		t.Fatalf("gate: %d %s", code, errs)
	}
	if code, _, _ := runCLI(t, "race", "-max-overshoot", "5"); code != 0 {
		t.Fatalf("loose gate failed: %d", code)
	}
	bad := [][]string{
		{"race", "-profile", "tsunami"},
		{"race", "-format", "xml"},
		{"race", "-algos", "gcra"},
		{"race", "-limit", "0"},
		{"race", "-duration", "48h"},
		{"race", "-rate", "-1"},
		{"race", "a", "b"},
	}
	for _, args := range bad {
		if code, _, _ := runCLI(t, args...); code != 1 {
			t.Errorf("%v: exit %d, want 1", args, code)
		}
	}
}

func TestProfile(t *testing.T) {
	code, out, _ := runCLI(t, "profile")
	if code != 0 || !strings.Contains(out, "burst") || !strings.Contains(out, "steady") || !strings.Contains(out, "wave") {
		t.Fatalf("profile: %d\n%s", code, out)
	}
	code, out, _ = runCLI(t, "profile", "steady", "-arrivals", "-duration", "2s")
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) < 10 || !strings.HasPrefix(lines[0], "steady\t") {
		t.Fatalf("arrivals: %d\n%s", code, out)
	}
	if code, out, _ := runCLI(t, "profile", "-format", "json", "-profile", "burst"); code != 0 || !strings.Contains(out, `"arrivals"`) {
		t.Fatalf("json: %d %s", code, out)
	}
	if code, _, _ := runCLI(t, "profile", "-bucket", "0"); code != 1 {
		t.Fatal("zero bucket accepted")
	}
}

func TestBench(t *testing.T) {
	code, out, _ := runCLI(t, "bench", "-ops", "500", "-goroutines", "2", "-format", "markdown")
	if code != 0 || !strings.Contains(out, "| Token bucket | 2 | 1000 |") {
		t.Fatalf("bench: %d\n%s", code, out)
	}
	if code, _, _ := runCLI(t, "bench", "-ops", "0"); code != 1 {
		t.Fatal("zero ops accepted")
	}
	if code, _, _ := runCLI(t, "bench", "-algos", "nope"); code != 1 {
		t.Fatal("bad algorithm accepted")
	}
	if code, _, _ := runCLI(t, "bench", "extra"); code != 1 {
		t.Fatal("positional accepted")
	}
}

func TestServeLifecycle(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	serveCtx = func() (context.Context, context.CancelFunc) { return ctx, cancel }
	addrc := make(chan string, 1)
	serveListening = func(a string) { addrc <- a }
	done := make(chan int, 1)
	var out bytes.Buffer
	go func() {
		done <- run([]string{"serve", "-addr", "127.0.0.1:0", "-token", "t0k", "-log-level", "error"}, &out, io.Discard)
	}()
	var addr string
	select {
	case addr = <-addrc:
	case <-time.After(5 * time.Second):
		t.Fatal("server did not start")
	}
	req, _ := http.NewRequest("GET", "http://"+addr+"/api/state", nil)
	req.Header.Set("X-Flowgate-Token", "t0k")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("state status %d", resp.StatusCode)
	}
	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("serve exit %d", code)
	}
	if !strings.Contains(out.String(), "?token=t0k#/overview") {
		t.Fatalf("dashboard link missing: %s", out.String())
	}
	for _, args := range [][]string{
		{"serve", "-addr", "0.0.0.0:0"},
		{"serve", "-tick", "1ms"},
		{"serve", "-log-level", "loud"},
		{"serve", "-limit", "-3"},
		{"serve", "stray"},
	} {
		if code, _, _ := runCLI(t, args...); code != 1 {
			t.Errorf("%v: exit %d, want 1", args, code)
		}
	}
}
