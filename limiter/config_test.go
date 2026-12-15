package limiter

import (
	"testing"
	"time"
)

func TestNewBuildsEachAlgorithm(t *testing.T) {
	for _, a := range Algorithms() {
		l, err := New(Config{Algorithm: a, Limit: 5, Window: time.Second})
		if err != nil {
			t.Fatalf("%s: %v", a, err)
		}
		if l.Algorithm() != a {
			t.Fatalf("New(%s) built %s", a, l.Algorithm())
		}
		if a.Title() == string(a) {
			t.Fatalf("%s has no title", a)
		}
	}
}

func TestParseAlgorithmAliases(t *testing.T) {
	cases := map[string]Algorithm{
		"token": TokenBucket, " Leaky ": LeakyBucket, "FW": FixedWindow,
		"sliding-window": SlidingWindow, "tokenbucket": TokenBucket,
	}
	for in, want := range cases {
		got, err := ParseAlgorithm(in)
		if err != nil || got != want {
			t.Fatalf("ParseAlgorithm(%q) = %q, %v", in, got, err)
		}
	}
	if _, err := ParseAlgorithm("gcra"); err == nil {
		t.Fatal("unknown algorithm accepted")
	}
	if Algorithm("x").Title() != "x" {
		t.Fatal("unknown title should echo the name")
	}
}

func TestConfigValidate(t *testing.T) {
	bad := []Config{
		{Algorithm: "nope", Limit: 1, Window: time.Second},
		{Algorithm: TokenBucket, Limit: 0, Window: time.Second},
		{Algorithm: TokenBucket, Limit: 1, Window: 0},
		{Algorithm: TokenBucket, Limit: 1, Window: time.Second, Burst: -1},
	}
	for _, c := range bad {
		if _, err := New(c); err == nil {
			t.Fatalf("New(%+v) accepted", c)
		}
	}
}

func TestSnapshotLevelClamps(t *testing.T) {
	if (Snapshot{Fill: 5, Capacity: 0}).Level() != 0 {
		t.Fatal("zero capacity")
	}
	if (Snapshot{Fill: 12, Capacity: 10}).Level() != 1 {
		t.Fatal("over capacity")
	}
	if (Snapshot{Fill: -1, Capacity: 10}).Level() != 0 {
		t.Fatal("negative fill")
	}
}
