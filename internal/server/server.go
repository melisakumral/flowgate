// Package server hosts the flowgate dashboard: the embedded UI, a JSON
// API and a server-sent event stream that replays the races live, behind
// a token guard.
package server

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/melisakumral/flowgate/internal/sim"
	"github.com/melisakumral/flowgate/internal/traffic"
)

// TokenHeader carries the access token on API requests.
const TokenHeader = "X-Flowgate-Token" // #nosec G101 -- a header name, not a secret

// Config configures a Server.
type Config struct {
	Addr        string
	Token       string // random when empty
	AllowRemote bool
	Seed        uint64
	Options     sim.Options
	// Tick is the wall-clock time between live replay frames (default
	// 250ms). Each frame is one timeline slice of virtual time.
	Tick    time.Duration
	Version string
	Now     func() time.Time
	Logger  *slog.Logger
}

// Server is the dashboard server.
type Server struct {
	cfg   Config
	state *State

	mu    sync.Mutex
	subs  map[chan []byte]struct{}
	race  int // which race the live replay is on
	frame int
}

// New validates the configuration and runs the races once.
func New(cfg Config) (*Server, error) {
	if err := CheckBind(cfg.Addr, cfg.AllowRemote); err != nil {
		return nil, err
	}
	if cfg.Token == "" {
		t, err := NewToken()
		if err != nil {
			return nil, err
		}
		cfg.Token = t
	}
	if cfg.Tick <= 0 {
		cfg.Tick = 250 * time.Millisecond
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.NewTextHandler(os.Stderr, nil))
	}
	if cfg.Options.Limit == 0 {
		cfg.Options = sim.DefaultOptions()
	}
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	st, err := BuildState(cfg.Seed, cfg.Options, cfg.Version, cfg.Now())
	if err != nil {
		return nil, err
	}
	return &Server{cfg: cfg, state: st, subs: map[chan []byte]struct{}{}}, nil
}

// Token returns the access token.
func (s *Server) Token() string { return s.cfg.Token }

// State returns the precomputed dashboard state.
func (s *Server) State() *State { return s.state }

// NewToken returns a random 128-bit hex token.
func NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// CheckBind refuses non-loopback listen addresses unless allowRemote is set.
func CheckBind(addr string, allowRemote bool) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("listen address %q: %w", addr, err)
	}
	if allowRemote || host == "localhost" {
		return nil
	}
	ip := net.ParseIP(host)
	if ip == nil || !ip.IsLoopback() {
		return fmt.Errorf("refusing to listen on %q: the dashboard binds to loopback only; pass -allow-remote to expose it", addr)
	}
	return nil
}

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	sub, err := fs.Sub(uiFS, "ui")
	if err != nil {
		panic(err) // the embedded tree is fixed at build time
	}
	mux.Handle("GET /", http.FileServer(http.FS(sub)))
	mux.Handle("GET /api/state", s.guard(http.HandlerFunc(s.handleState)))
	mux.Handle("GET /api/race", s.guard(http.HandlerFunc(s.handleRace)))
	mux.Handle("GET /api/events", s.guard(http.HandlerFunc(s.handleEvents)))
	return headers(mux)
}

func headers(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Cache-Control", "no-cache")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// guard accepts the token from the header, a bearer token or, for
// EventSource which cannot set headers, the token query parameter.
func (s *Server) guard(next http.Handler) http.Handler {
	want := []byte(s.cfg.Token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get(TokenHeader)
		if got == "" {
			got = strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		}
		if got == "" {
			got = r.URL.Query().Get("token")
		}
		if subtle.ConstantTimeCompare([]byte(got), want) != 1 {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "missing or wrong token"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.state)
}

// handleRace runs a custom race for the Compare page. Inputs are bounded
// so one request cannot ask for an unbounded simulation.
func (s *Server) handleRace(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	bad := func(msg string) { writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg}) }
	p, err := traffic.Lookup(q.Get("profile"))
	if err != nil {
		bad(err.Error())
		return
	}
	opt := s.cfg.Options
	opt.Algorithms = nil
	intParam := func(name string, lo, hi int, dst *int) bool {
		v := q.Get(name)
		if v == "" {
			return true
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < lo || n > hi {
			bad(fmt.Sprintf("%s must be an integer from %d to %d", name, lo, hi))
			return false
		}
		*dst = n
		return true
	}
	if !intParam("limit", 1, 1000, &opt.Limit) || !intParam("burst", 0, 5000, &opt.Burst) {
		return
	}
	if v := q.Get("window"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil || d < 100*time.Millisecond || d > time.Minute {
			bad("window must be a duration from 100ms to 1m")
			return
		}
		opt.Window = d
	}
	if v := q.Get("rate"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 || f > 200 {
			bad("rate must be a number above 0 and at most 200")
			return
		}
		p.Rate = f
	}
	seed := s.cfg.Seed
	if v := q.Get("seed"); v != "" {
		n, err := strconv.ParseUint(v, 10, 64)
		if err != nil {
			bad("seed must be a non-negative integer")
			return
		}
		seed = n
	}
	race, err := sim.RunProfile(p, seed, opt)
	if err != nil {
		bad(err.Error())
		return
	}
	writeJSON(w, http.StatusOK, race)
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Connection", "keep-alive")
	ch := make(chan []byte, 8)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	cur := s.currentFrame()
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}()
	_, _ = fmt.Fprintf(w, "retry: 3000\nevent: hello\ndata: {\"version\":%q,\"tick\":%d}\n\n", s.cfg.Version, s.cfg.Tick.Milliseconds())
	_, _ = w.Write(cur)
	fl.Flush()
	for {
		select {
		case <-r.Context().Done():
			return
		case msg := <-ch:
			_, _ = w.Write(msg)
			fl.Flush()
		}
	}
}

// currentFrame encodes the replay position as an SSE frame event. The
// caller holds s.mu.
func (s *Server) currentFrame() []byte {
	if len(s.state.Races) == 0 {
		return nil
	}
	b, _ := json.Marshal(frameAt(s.state.Races[s.race], s.frame))
	return []byte("event: frame\ndata: " + string(b) + "\n\n")
}

// step advances the live replay by one frame, moving to the next profile
// at the end of a race, and returns the encoded frame.
func (s *Server) step() []byte {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.state.Races) == 0 {
		return nil
	}
	s.frame++
	if r := s.state.Races[s.race]; len(r.Results) == 0 || s.frame >= len(r.Results[0].Timeline) {
		s.frame = 0
		s.race = (s.race + 1) % len(s.state.Races)
	}
	return s.currentFrame()
}

func (s *Server) broadcast(msg []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- msg:
		default: // a slow client skips a frame and catches up on the next
		}
	}
}

// Replay advances the live replay every Tick until ctx is done.
func (s *Server) Replay(ctx context.Context) {
	t := time.NewTicker(s.cfg.Tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if msg := s.step(); msg != nil {
				s.broadcast(msg)
			}
		}
	}
}

// ListenAndServe serves until ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	ln, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return err
	}
	return s.Serve(ctx, ln)
}

// Serve serves on ln until ctx is cancelled.
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if ln == nil {
		return errors.New("server: nil listener")
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		BaseContext:       func(net.Listener) context.Context { return ctx },
	}
	go s.Replay(ctx)
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()
	s.cfg.Logger.Info("dashboard ready", "addr", ln.Addr().String(), "profiles", len(s.state.Races))
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		shut, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
		return nil
	}
}
