package limiter

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// Config describes a limiter independently of its algorithm, so the same
// policy can be tried with each one.
type Config struct {
	Algorithm Algorithm
	// Limit requests are allowed per Window.
	Limit  int
	Window time.Duration
	// Burst is the bucket size for the token bucket (largest burst) and
	// the leaky bucket (longest queue). Zero means Limit. The window
	// algorithms ignore it.
	Burst int
}

// Validate reports a configuration that New would refuse.
func (c Config) Validate() error {
	if _, err := ParseAlgorithm(string(c.Algorithm)); err != nil {
		return err
	}
	if c.Limit < 1 {
		return fmt.Errorf("limit must be at least 1, got %d", c.Limit)
	}
	if c.Window <= 0 {
		return fmt.Errorf("window must be positive, got %v", c.Window)
	}
	if c.Burst < 0 {
		return errors.New("burst must not be negative")
	}
	return nil
}

// New builds the limiter that c describes.
func New(c Config, opts ...Option) (Limiter, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	a, _ := ParseAlgorithm(string(c.Algorithm))
	switch a {
	case TokenBucket:
		return NewTokenBucket(c.Limit, c.Window, c.Burst, opts...), nil
	case LeakyBucket:
		return NewLeakyBucket(c.Limit, c.Window, c.Burst, opts...), nil
	case FixedWindow:
		return NewFixedWindow(c.Limit, c.Window, opts...), nil
	default:
		return NewSlidingWindow(c.Limit, c.Window, opts...), nil
	}
}

var aliases = map[string]Algorithm{
	"token": TokenBucket, "token-bucket": TokenBucket, "tokenbucket": TokenBucket, "tb": TokenBucket,
	"leaky": LeakyBucket, "leaky-bucket": LeakyBucket, "leakybucket": LeakyBucket, "lb": LeakyBucket,
	"fixed": FixedWindow, "fixed-window": FixedWindow, "fixedwindow": FixedWindow, "fw": FixedWindow,
	"sliding": SlidingWindow, "sliding-window": SlidingWindow, "slidingwindow": SlidingWindow, "sw": SlidingWindow,
}

// ParseAlgorithm accepts an algorithm name or a short alias such as
// "token", "leaky", "fixed" or "sliding".
func ParseAlgorithm(s string) (Algorithm, error) {
	if a, ok := aliases[strings.ToLower(strings.TrimSpace(s))]; ok {
		return a, nil
	}
	return "", fmt.Errorf("unknown algorithm %q (want token, leaky, fixed or sliding)", s)
}

// Title returns a human-readable name, such as "Token bucket".
func (a Algorithm) Title() string {
	switch a {
	case TokenBucket:
		return "Token bucket"
	case LeakyBucket:
		return "Leaky bucket"
	case FixedWindow:
		return "Fixed window"
	case SlidingWindow:
		return "Sliding window"
	}
	return string(a)
}
