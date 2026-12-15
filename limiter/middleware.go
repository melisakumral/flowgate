package limiter

import (
	"math"
	"net"
	"net/http"
	"strconv"
)

// KeyFunc picks the rate limiting key for a request.
type KeyFunc func(*http.Request) string

// RemoteIP keys requests by the client address without its port. It does
// not trust forwarding headers; behind a proxy, supply your own KeyFunc.
func RemoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// Middleware rejects requests over the limit with 429 Too Many Requests
// and a Retry-After header. Allowed requests get an X-RateLimit-Remaining
// header. A leaky bucket delay is not slept here, so the handler
// is never blocked by the limiter.
func Middleware(k *Keyed, key KeyFunc, next http.Handler) http.Handler {
	if key == nil {
		key = RemoteIP
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := k.Take(key(r), 1)
		h := w.Header()
		h.Set("X-RateLimit-Remaining", strconv.Itoa(d.Remaining))
		if !d.Allowed {
			secs := int(math.Ceil(d.RetryAfter.Seconds()))
			if secs < 1 {
				secs = 1
			}
			h.Set("Retry-After", strconv.Itoa(secs))
			http.Error(w, http.StatusText(http.StatusTooManyRequests), http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
