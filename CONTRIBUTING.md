# Contributing

Thanks for taking the time to improve flowgate.

## Development

flowgate uses only the Go standard library. You need Go 1.25 or newer and,
for linting, golangci-lint v2.

```sh
make fmt vet lint test   # or the individual go commands
make race                # the limiter package must stay clean under -race
make demo                # dashboard on 127.0.0.1:7979, token "demo"
```

The dashboard lives in `internal/server/ui` as plain HTML, CSS and
JavaScript. There is no build step: edit, rebuild the binary, reload.

## Guidelines

- Keep commits small and focused; use Conventional Commit messages
  (`feat(limiter): ...`, `fix(ui): ...`, `test(sim): ...`).
- Every limiter reads time only through its `limiter.Clock`. Tests use
  `limiter.NewManualClock` and never sleep.
- A new algorithm implements `limiter.Limiter`, is added to
  `limiter.Algorithms()` and `limiter.New`, and gets a table entry in
  `concurrent_test.go` and an `Example` function.
- The public API is the `limiter` package; everything under `internal/` may
  change freely.
- Do not add third-party dependencies.
