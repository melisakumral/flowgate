package limiter_test

import (
	"fmt"
	"net/http"
	"time"

	"github.com/melisakumral/flowgate/limiter"
)

func ExampleNewTokenBucket() {
	clock := limiter.NewManualClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	// 2 requests per second on average, bursts of up to 3.
	l := limiter.NewTokenBucket(2, time.Second, 3, limiter.WithClock(clock))

	for i := 1; i <= 4; i++ {
		fmt.Printf("request %d allowed: %v\n", i, l.Allow())
	}
	d := l.Take(1)
	fmt.Println("retry after:", d.RetryAfter)

	clock.Advance(d.RetryAfter)
	fmt.Println("after waiting:", l.Allow())
	// Output:
	// request 1 allowed: true
	// request 2 allowed: true
	// request 3 allowed: true
	// request 4 allowed: false
	// retry after: 500ms
	// after waiting: true
}

func ExampleNewLeakyBucket() {
	clock := limiter.NewManualClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	// Serve 4 requests per second, queue at most 3.
	l := limiter.NewLeakyBucket(4, time.Second, 3, limiter.WithClock(clock))

	for i := 1; i <= 4; i++ {
		d := l.Take(1)
		fmt.Printf("request %d allowed: %v, waits %v\n", i, d.Allowed, d.Delay)
	}
	// Output:
	// request 1 allowed: true, waits 0s
	// request 2 allowed: true, waits 250ms
	// request 3 allowed: true, waits 500ms
	// request 4 allowed: false, waits 0s
}

func ExampleNew() {
	clock := limiter.NewManualClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	for _, a := range limiter.Algorithms() {
		l, err := limiter.New(limiter.Config{Algorithm: a, Limit: 5, Window: time.Second}, limiter.WithClock(clock))
		if err != nil {
			panic(err)
		}
		n := 0
		for range 8 {
			if l.Allow() {
				n++
			}
		}
		fmt.Printf("%-14s admitted %d of 8\n", a.Title(), n)
	}
	// Output:
	// Token bucket   admitted 5 of 8
	// Leaky bucket   admitted 5 of 8
	// Fixed window   admitted 5 of 8
	// Sliding window admitted 5 of 8
}

func ExampleKeyed() {
	clock := limiter.NewManualClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	k := limiter.NewKeyed(func() limiter.Limiter {
		return limiter.NewFixedWindow(2, time.Minute, limiter.WithClock(clock))
	}, limiter.WithClock(clock))
	fmt.Println(k.Allow("alice"), k.Allow("alice"), k.Allow("alice"), k.Allow("bob"))
	// Output: true true false true
}

func ExampleMiddleware() {
	perClient := limiter.NewKeyed(func() limiter.Limiter {
		return limiter.NewSlidingWindow(100, time.Minute)
	})
	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = fmt.Fprintln(w, "ok")
	})
	// Each client IP gets 100 requests per minute; the rest receive 429.
	http.Handle("/api/", limiter.Middleware(perClient, limiter.RemoteIP, api))
}
