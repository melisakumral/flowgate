<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/wordmark-dark.svg">
    <img alt="flowgate" src="docs/assets/wordmark-light.svg" width="380">
  </picture>
</p>

<p align="center">Race rate limiting algorithms under the same crowd, and use the winner as a Go library.</p>

<p align="center">
  <a href="https://github.com/melisakumral/flowgate/actions/workflows/ci.yml"><img alt="CI" src="https://github.com/melisakumral/flowgate/actions/workflows/ci.yml/badge.svg"></a>
  <a href="https://github.com/melisakumral/flowgate/actions/workflows/codeql.yml"><img alt="CodeQL" src="https://github.com/melisakumral/flowgate/actions/workflows/codeql.yml/badge.svg"></a>
  <a href="https://pkg.go.dev/github.com/melisakumral/flowgate/limiter"><img alt="Go reference" src="https://pkg.go.dev/badge/github.com/melisakumral/flowgate/limiter.svg"></a>
  <img alt="Go 1.25" src="https://img.shields.io/badge/go-1.25-00ADD8">
  <a href="LICENSE"><img alt="MIT license" src="https://img.shields.io/badge/license-MIT-blue"></a>
</p>

## What it does

When thousands of requests hit a service at once, it falls over. A rate
limiter is the bouncer at the door: "at most 100 requests per minute per
client". There are several classic ways to enforce that, and they behave
very differently under the same load.

flowgate implements four of them behind one interface (token bucket, leaky
bucket, fixed window and sliding window), generates bursty, steady and
wave-shaped traffic, and races all four against exactly the same arrivals on
virtual time. For each algorithm it measures the accept rate, how far the
backend overshoots the limit in any window, how long requests wait in a
queue and how long clients are locked out. A minute of traffic is simulated
in well under a millisecond and every run is reproducible from a seed. No
network traffic is ever generated.

The algorithms live in a public, dependency-free package,
[`limiter`](limiter), which is safe for concurrent use and reads time through
an injectable clock, so you can drop the one that fits into your own service.

```
$ flowgate race burst
profile burst, 718 arrivals over 1m0s, limit 10 per 1s, burst 10, seed 1

ALGORITHM       ACCEPTED  REJECTED  ACCEPT  PEAK/WINDOW  OVERSHOOT  P95 DELAY  MAX DELAY  LOCKOUT
Token bucket    461       257       64.2%   19           1.90x      0          0          513ms
Leaky bucket    461       257       64.2%   11           1.10x      892ms      899ms      513ms
Fixed window    424       294       59.1%   18           1.80x      0          0          1.09s
Sliding window  400       318       55.7%   12           1.20x      0          0          741ms

  * Token bucket let 19 requests through in one 1s span, 1.9x the limit.
  * Leaky bucket kept the backend at the limit but queued requests for up to 899ms (p95 892ms).
  * Fixed window let 18 requests through in one 1s span, 1.8x the limit.
  * Token bucket accepted the most traffic: 64.2% of 718 requests.
  * Token bucket had the shortest lockout: clients waited at most 513ms for an accepted request.
```

## Library

```sh
go get github.com/melisakumral/flowgate/limiter
```

```go
package main

import (
	"fmt"
	"net/http"
	"time"

	"github.com/melisakumral/flowgate/limiter"
)

func main() {
	// One limiter per client IP: 100 requests per minute, bursts of 20.
	perClient := limiter.NewKeyed(func() limiter.Limiter {
		return limiter.NewTokenBucket(100, time.Minute, 20)
	})

	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fmt.Fprintln(w, "ok")
	})
	// Over the limit: 429 Too Many Requests with a Retry-After header.
	http.Handle("/api/", limiter.Middleware(perClient, limiter.RemoteIP, api))

	// Forget clients that have been quiet for ten minutes.
	go func() {
		for range time.Tick(time.Minute) {
			perClient.Prune(10 * time.Minute)
		}
	}()
	_ = http.ListenAndServe("127.0.0.1:8080", nil)
}
```

Every algorithm implements the same interface:

```go
type Limiter interface {
	Allow() bool
	Take(n int) Decision // Allowed, Delay, RetryAfter, Remaining
	Snapshot() Snapshot  // current fill and capacity
	Algorithm() Algorithm
}
```

| Constructor | Holds | Good at | Watch out for |
|---|---|---|---|
| `NewTokenBucket(limit, window, burst)` | tokens | absorbing short bursts, no delay | a full bucket passes `burst` requests at once |
| `NewLeakyBucket(limit, window, queue)` | queued requests | perfectly smooth output | latency grows with the queue (`Decision.Delay`) |
| `NewFixedWindow(limit, window)` | a counter per window | cheapest in CPU and memory | up to 2x the limit across a window boundary |
| `NewSlidingWindow(limit, window)` | two counters | smooths the boundary burst | an estimate, slightly strict or lenient |

`limiter.New(limiter.Config{...})` builds any of them by name. For
deterministic tests, inject a `ManualClock`; no test ever needs to sleep:

```go
clock := limiter.NewManualClock(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
l := limiter.NewTokenBucket(2, time.Second, 3, limiter.WithClock(clock))

l.Allow() // true, three times
d := l.Take(1) // d.Allowed == false, d.RetryAfter == 500ms
clock.Advance(d.RetryAfter)
l.Allow() // true
```

All limiters guard their state with a mutex and are tested under `-race`
with many goroutines. Runnable examples are in
[`limiter/example_test.go`](limiter/example_test.go) and on
[pkg.go.dev](https://pkg.go.dev/github.com/melisakumral/flowgate/limiter).

## Architecture

```mermaid
flowchart LR
    traffic["traffic<br/>seeded arrivals"] --> sim["sim<br/>race on virtual time"]
    limiter["limiter (public)<br/>4 algorithms + Clock"] --> sim
    limiter --> bench["bench<br/>wall-clock throughput"]
    sim --> report["report<br/>table / json / markdown"]
    bench --> report
    sim --> server["server<br/>API + SSE replay"]
    ui["embedded UI"] --> server
    report --> cli["flowgate CLI"]
    server --> cli
```

Each algorithm in a race gets its own `ManualClock`. The simulator moves the
clock to every arrival, calls `Take(1)` and samples the fill level at the end
of every 500 ms slice. See [docs/architecture.md](docs/architecture.md) for
the details and the exact metric definitions.

## Screenshots

The dashboard (`flowgate serve`) replays the races live over server-sent
events. The bucket view shows requests falling from the crowd: accepted ones
drop into the water and leave through the outlet to the backend, rejected
ones turn coral and spill over the rim.

| | |
|---|---|
| ![Overview](docs/screenshots/overview.png) | ![Buckets](docs/screenshots/buckets.png) |
| Overview | Buckets: the live replay |
| ![Compare](docs/screenshots/compare.png) | ![Traffic profiles](docs/screenshots/traffic.png) |
| Compare: re-race with your own policy | Traffic profiles |
| ![Results](docs/screenshots/results.png) | ![About](docs/screenshots/about.png) |
| Results matrix and winners | About |

## Install

```sh
go install github.com/melisakumral/flowgate/cmd/flowgate@latest
```

or download a binary from the [releases](https://github.com/melisakumral/flowgate/releases)
page (Linux, macOS and Windows, amd64 and arm64, with checksums).

## Usage

```sh
# Race all four algorithms on one profile (burst, steady, wave or all)
flowgate race burst
flowgate race -profile all -limit 100 -window 1m -burst 20 -format markdown
flowgate race -profile steady -algos token,sliding -seed 7 -format json

# Fail a CI job if any algorithm lets more than 1.5x the limit through
flowgate race -profile burst -algos sliding,leaky -max-overshoot 1.5

# Inspect the traffic profiles, or dump raw arrival times
flowgate profile
flowgate profile wave -arrivals -duration 10s

# Measure real Take() throughput under contention
flowgate bench -goroutines 8 -ops 500000

# Dashboard on http://127.0.0.1:7979 (the link with the token is printed)
flowgate serve
FLOWGATE_TOKEN=demo flowgate serve -limit 20 -window 2s
```

Shared flags: `-limit`, `-window`, `-burst`, `-algos`, `-profile`, `-seed`,
`-duration`, `-rate` and `-format table|json|markdown`. Run
`flowgate <command> -h` for the full list.

| Command | Purpose |
|---|---|
| `race` | run every algorithm against the same traffic and compare |
| `profile` | describe the synthetic traffic profiles and their shape |
| `bench` | measure the real cost of each limiter, alone and under contention |
| `serve` | open the dashboard on 127.0.0.1 with a live replay |

A container image and a loopback-only compose file are included:

```sh
FLOWGATE_TOKEN=change-me docker compose -f deploy/docker-compose.yml up --build
```

## Security note

- flowgate never generates network traffic; races are simulations on virtual
  time.
- `flowgate serve` binds to 127.0.0.1 by default and refuses any other
  address unless `-allow-remote` is passed.
- Every API call requires the access token, compared in constant time. A
  random token is generated when none is given.
- `limiter.Middleware` keys by the connection address and ignores
  forwarding headers by design; behind a trusted proxy, pass your own
  `KeyFunc`.

See [SECURITY.md](SECURITY.md) for reporting vulnerabilities.

## License

MIT, Copyright (c) 2026 Melisa. See [LICENSE](LICENSE).
