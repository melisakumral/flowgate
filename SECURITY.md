# Security policy

## Supported versions

Only the latest release receives fixes.

## Reporting a vulnerability

Please open a private security advisory on GitHub
(Security tab, "Report a vulnerability") instead of a public issue. Include
the version, the steps to reproduce and the impact you observed. You will get
a reply within a week.

## Design notes

- flowgate never sends network traffic. Races run on virtual time against
  synthetic arrivals generated in memory.
- `flowgate serve` listens on 127.0.0.1 by default and refuses any other
  address unless `-allow-remote` is given.
- Every API request needs the access token (header `X-Flowgate-Token`,
  `Authorization: Bearer`, or the `token` query parameter used by the event
  stream). Tokens are compared in constant time. A random 128-bit token is
  created when none is given.
- `/api/race` bounds its inputs (limit, window, burst and rate) so a single
  request cannot ask for an unbounded simulation.
- Responses carry `Cache-Control: no-cache`, a restrictive
  Content-Security-Policy and `X-Frame-Options: DENY`.
- `limiter.Middleware` keys by `RemoteAddr` and deliberately ignores
  `X-Forwarded-For`; behind a trusted proxy, pass your own `KeyFunc`.
