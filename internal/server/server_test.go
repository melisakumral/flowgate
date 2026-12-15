package server

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/melisakumral/flowgate/internal/sim"
	"github.com/melisakumral/flowgate/limiter"
)

func newTestServer(t *testing.T) *Server {
	t.Helper()
	s, err := New(Config{
		Addr:    "127.0.0.1:0",
		Token:   "secret",
		Seed:    1,
		Tick:    20 * time.Millisecond,
		Version: "test",
		Now:     func() time.Time { return time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC) },
		Logger:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestCheckBind(t *testing.T) {
	for _, a := range []string{"127.0.0.1:7979", "[::1]:80", "localhost:1"} {
		if err := CheckBind(a, false); err != nil {
			t.Errorf("%s: %v", a, err)
		}
	}
	for _, a := range []string{"0.0.0.0:7979", ":7979", "192.0.2.10:80", "example.com:80"} {
		if err := CheckBind(a, false); err == nil || !strings.Contains(err.Error(), "-allow-remote") {
			t.Errorf("%s should be refused, got %v", a, err)
		}
		if err := CheckBind(a, true); err != nil {
			t.Errorf("%s with allow-remote: %v", a, err)
		}
	}
	if err := CheckBind("nonsense", true); err == nil {
		t.Error("malformed address accepted")
	}
}

func TestNewDefaultsAndToken(t *testing.T) {
	if _, err := New(Config{Addr: "0.0.0.0:1"}); err == nil {
		t.Fatal("remote bind accepted without AllowRemote")
	}
	s, err := New(Config{Addr: "127.0.0.1:1", Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Token()) != 32 {
		t.Fatalf("token %q", s.Token())
	}
	st := s.State()
	if st.Version != "dev" || st.Options.Limit != sim.DefaultOptions().Limit || len(st.Races) != 3 || len(st.Profiles) != 3 {
		t.Fatalf("state = %+v", st)
	}
	if len(st.Algorithms) != 4 || st.Algorithms[0].ID != limiter.TokenBucket {
		t.Fatalf("algorithms = %+v", st.Algorithms)
	}
	if _, err := New(Config{Addr: "127.0.0.1:1", Options: sim.Options{Limit: 5, Window: 0}}); err == nil {
		t.Fatal("invalid policy accepted")
	}
}

func TestTokenGuardAndHeaders(t *testing.T) {
	h := newTestServer(t).Handler()
	cases := []struct {
		name   string
		setup  func(r *http.Request)
		target string
		want   int
	}{
		{"none", func(*http.Request) {}, "/api/state", 401},
		{"wrong", func(r *http.Request) { r.Header.Set(TokenHeader, "nope") }, "/api/state", 401},
		{"header", func(r *http.Request) { r.Header.Set(TokenHeader, "secret") }, "/api/state", 200},
		{"bearer", func(r *http.Request) { r.Header.Set("Authorization", "Bearer secret") }, "/api/state", 200},
		{"query", func(*http.Request) {}, "/api/state?token=secret", 200},
		{"race needs token", func(*http.Request) {}, "/api/race?profile=burst", 401},
		{"static is public", func(*http.Request) {}, "/", 200},
		{"script", func(*http.Request) {}, "/buckets.js", 200},
	}
	for _, c := range cases {
		r := httptest.NewRequest("GET", c.target, nil)
		c.setup(r)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != c.want {
			t.Errorf("%s: status %d, want %d", c.name, w.Code, c.want)
		}
		if w.Header().Get("Cache-Control") != "no-cache" || w.Header().Get("X-Frame-Options") != "DENY" {
			t.Errorf("%s: missing security headers", c.name)
		}
	}
}

func get(t *testing.T, h http.Handler, target string, v any) int {
	t.Helper()
	r := httptest.NewRequest("GET", target, nil)
	r.Header.Set(TokenHeader, "secret")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if v != nil && w.Code == 200 {
		if err := json.Unmarshal(w.Body.Bytes(), v); err != nil {
			t.Fatalf("%s: %v\n%s", target, err, w.Body.String())
		}
	}
	return w.Code
}

func TestStateAPI(t *testing.T) {
	h := newTestServer(t).Handler()
	var st State
	if code := get(t, h, "/api/state", &st); code != 200 {
		t.Fatalf("status %d", code)
	}
	if st.Version != "test" || st.Seed != 1 || len(st.Races) != 3 {
		t.Fatalf("state = %+v", st)
	}
	burst := st.Races[0]
	if burst.Profile.Name != "burst" || len(burst.Results) != 4 || len(burst.Results[0].Timeline) != 120 {
		t.Fatalf("burst race = %+v", burst.Profile)
	}
	if p := st.Profiles[2]; p.Name != "wave" || len(p.Curve) != 120 || p.Stats.Arrivals != st.Races[2].Arrivals {
		t.Fatalf("wave profile = %+v", p.Profile)
	}
}

func TestRaceAPI(t *testing.T) {
	h := newTestServer(t).Handler()
	var r sim.Race
	if code := get(t, h, "/api/race?profile=steady&limit=20&window=2s&burst=5&seed=9&rate=30", &r); code != 200 {
		t.Fatalf("status %d", code)
	}
	if r.Profile.Name != "steady" || r.Profile.Rate != 30 || r.Seed != 9 || r.Options.Limit != 20 || r.Options.Window != 2*time.Second || r.Options.Burst != 5 {
		t.Fatalf("race = %+v %+v", r.Profile, r.Options)
	}
	bad := []string{
		"/api/race?profile=nope",
		"/api/race?profile=burst&limit=0",
		"/api/race?profile=burst&limit=abc",
		"/api/race?profile=burst&window=1h",
		"/api/race?profile=burst&window=10ms",
		"/api/race?profile=burst&rate=1000",
		"/api/race?profile=burst&seed=-1",
		"/api/race?profile=burst&burst=99999",
	}
	for _, target := range bad {
		if code := get(t, h, target, nil); code != 400 {
			t.Errorf("%s: status %d, want 400", target, code)
		}
	}
}

func TestReplayStepsThroughProfiles(t *testing.T) {
	s := newTestServer(t)
	frames := len(s.State().Races[0].Results[0].Timeline)
	var last Frame
	for range frames {
		msg := s.step()
		data := strings.TrimPrefix(strings.Split(string(msg), "\n")[1], "data: ")
		if err := json.Unmarshal([]byte(data), &last); err != nil {
			t.Fatal(err)
		}
	}
	if last.Profile != "steady" || last.Index != 0 {
		t.Fatalf("after one full race the replay should start the next profile, got %s #%d", last.Profile, last.Index)
	}
	f := frameAt(s.State().Races[0], 9)
	if len(f.Algos) != 4 || f.Frames != frames || f.T != 5 {
		t.Fatalf("frame = %+v", f)
	}
	sum := 0
	for _, p := range s.State().Races[0].Results[0].Timeline[:10] {
		sum += p.Accepted
	}
	if f.Totals[0].Accepted != sum {
		t.Fatalf("running total %d, want %d", f.Totals[0].Accepted, sum)
	}
	if out := frameAt(s.State().Races[0], frames+5); len(out.Algos) != 0 {
		t.Fatal("frame past the end should be empty")
	}
}

func TestServeStreamsFrames(t *testing.T) {
	s := newTestServer(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- s.Serve(ctx, ln) }()

	req, _ := http.NewRequest("GET", "http://"+ln.Addr().String()+"/api/events?token=secret", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	events := map[string]int{}
	deadline := time.After(3 * time.Second)
	for events["frame"] < 3 {
		select {
		case <-deadline:
			t.Fatalf("events so far: %v", events)
		default:
		}
		if !sc.Scan() {
			t.Fatalf("stream ended: %v", sc.Err())
		}
		if name, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
			events[name]++
		}
	}
	if events["hello"] != 1 {
		t.Fatalf("events = %v", events)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := s.Serve(context.Background(), nil); err == nil {
		t.Fatal("nil listener accepted")
	}
}
