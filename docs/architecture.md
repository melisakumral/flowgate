# Architecture

flowgate has two faces: a small public Go package, `limiter`, and a command
line tool built on top of it that races the algorithms against synthetic
traffic on virtual time.

```mermaid
flowchart LR
    subgraph public["limiter (public package)"]
        clock["Clock<br/>SystemClock / ManualClock"]
        algos["Bucket · Leaky · Fixed · Sliding"]
        keyed["Keyed + Middleware"]
        clock --> algos --> keyed
    end
    subgraph internal
        traffic["traffic<br/>profiles, seeded arrivals"]
        sim["sim<br/>race on virtual time"]
        bench["bench<br/>wall-clock throughput"]
        report["report<br/>table · json · markdown"]
        server["server<br/>JSON API, SSE replay, token guard"]
        ui["ui (embedded)<br/>HTML · CSS · JS"]
    end
    cli["cmd/flowgate<br/>race · profile · bench · serve"]
    traffic --> sim
    algos --> sim
    algos --> bench
    sim --> report
    bench --> report
    sim --> server
    ui --> server
    report --> cli
    server --> cli
```

## The limiter package

Every algorithm implements one interface:

```go
type Limiter interface {
    Allow() bool
    Take(n int) Decision   // Allowed, Delay, RetryAfter, Remaining
    Snapshot() Snapshot    // Fill and Capacity, for dashboards
    Algorithm() Algorithm
}
```

| Type | Algorithm | State | Notes |
|---|---|---|---|
| `Bucket` | token bucket | tokens, last refill | bursts up to its capacity, never delays |
| `Leaky` | leaky bucket (queue) | water level, last drain | smooth output; `Decision.Delay` is the queueing time |
| `Fixed` | fixed window counter | window start, count | windows aligned to multiples of the window length |
| `Sliding` | sliding window counter | window start, previous and current count | `prev * (1 - elapsed/window) + cur` |

Each type guards its state with a `sync.Mutex` and reads time only through
its `Clock`. Refill, drain and window roll-over are computed lazily on each
call from the elapsed time, so no limiter owns a goroutine or a timer.
`Keyed` keeps one limiter per key behind its own mutex and can `Prune` idle
keys. `Middleware` turns a `Keyed` into an `http.Handler` wrapper that
answers 429 with `Retry-After`.

## Simulation on virtual time

`traffic.Generate` draws arrivals from a Poisson process whose rate follows
the profile (constant, periodic spikes or a cosine wave) by thinning a
process at the peak rate. A PCG generator seeded from `-seed` makes every
run reproducible.

`sim.Run` gives each algorithm its own `ManualClock` starting at a whole
minute. For every arrival it moves the clock to that instant and calls
`Take(1)`; at the end of each 500 ms slice it records a `Snapshot`. A
minute of traffic for four algorithms takes well under a millisecond.

Metrics per algorithm:

- **accept ratio**: accepted / arrivals
- **peak window and overshoot**: the most requests that reached the backend
  in any window-long span (arrival time plus queueing delay), divided by
  the limit. This exposes the fixed window boundary burst and the token
  bucket's full-bucket burst.
- **delays**: mean, p50, p95, p99 and max queueing time of accepted requests
- **longest lockout**: the longest stretch with arrivals but no acceptance

## Dashboard

`flowgate serve` precomputes one race per built-in profile, then:

- `GET /api/state` returns the races, profiles and algorithm notes
- `GET /api/race` re-runs a race with a custom policy (bounded inputs)
- `GET /api/events` streams `frame` events: the server walks the race
  timelines slice by slice every `-tick` and broadcasts each slice to all
  subscribers, cycling through the profiles

The UI is plain HTML, CSS and JavaScript embedded with `//go:embed ui`.
The bucket view is a canvas: each frame's accepted and rejected counts
become particles that fall into the bucket or spill over its rim, and the
water level eases toward the frame's fill level. With
`prefers-reduced-motion` the canvas draws one still frame at the busiest
moment of the burst instead of animating.
