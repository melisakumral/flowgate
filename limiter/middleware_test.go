package limiter

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestMiddlewareRejectsWith429(t *testing.T) {
	c := NewManualClock(epoch)
	k := NewKeyed(func() Limiter { return NewTokenBucket(1, 2*time.Second, 2, WithClock(c)) })
	h := Middleware(k, nil, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	do := func(addr string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.RemoteAddr = addr
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	for range 2 {
		if w := do("192.0.2.7:1234"); w.Code != http.StatusNoContent {
			t.Fatalf("status = %d", w.Code)
		}
	}
	w := do("192.0.2.7:5678")
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429", w.Code)
	}
	if got := w.Header().Get("Retry-After"); got != "2" {
		t.Fatalf("Retry-After = %q, want 2", got)
	}
	if got := w.Header().Get("X-RateLimit-Remaining"); got != "0" {
		t.Fatalf("remaining = %q", got)
	}
	if w := do("198.51.100.4:80"); w.Code != http.StatusNoContent {
		t.Fatal("another client was limited by the first one's usage")
	}
}

func TestMiddlewareCustomKeyAndMinimumRetry(t *testing.T) {
	c := NewManualClock(epoch.Add(999 * time.Millisecond))
	k := NewKeyed(func() Limiter { return NewFixedWindow(1, time.Second, WithClock(c)) })
	h := Middleware(k, func(r *http.Request) string { return r.Header.Get("X-Api-Key") },
		http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Api-Key", "k1")
	h.ServeHTTP(httptest.NewRecorder(), r)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Fatalf("code %d retry %q", w.Code, w.Header().Get("Retry-After"))
	}
}

func TestRemoteIP(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "[2001:db8::1]:443"
	if got := RemoteIP(r); got != "2001:db8::1" {
		t.Fatalf("RemoteIP = %q", got)
	}
	r.RemoteAddr = "unix"
	if got := RemoteIP(r); got != "unix" {
		t.Fatalf("RemoteIP without port = %q", got)
	}
}
