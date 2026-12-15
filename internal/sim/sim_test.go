package sim

import (
	"testing"
	"time"

	"github.com/melisakumral/flowgate/internal/traffic"
	"github.com/melisakumral/flowgate/limiter"
)

func ms(v ...int) []time.Duration {
	out := make([]time.Duration, len(v))
	for i, x := range v {
		out[i] = time.Duration(x) * time.Millisecond
	}
	return out
}

func TestPercentileAndPeak(t *testing.T) {
	d := ms(10, 20, 30, 40, 50, 60, 70, 80, 90, 100)
	if Percentile(d, 0.5) != 50*time.Millisecond || Percentile(d, 0.95) != 100*time.Millisecond || Percentile(d, 0) != 10*time.Millisecond {
		t.Fatal("percentiles off")
	}
	if Percentile(nil, 0.5) != 0 {
		t.Fatal("empty percentile")
	}
	if got := PeakInWindow(ms(0, 100, 900, 1000, 1050, 1990), time.Second); got != 4 {
		t.Fatalf("peak = %d, want 4 (900..1990)", got)
	}
	if PeakInWindow(nil, time.Second) != 0 {
		t.Fatal("empty peak")
	}
}

// Ten requests just before a window boundary and ten just after: the fixed
// window takes all twenty, the others hold close to the limit.
func TestBoundaryBurstExposesFixedWindow(t *testing.T) {
	var arr []time.Duration
	for i := range 10 {
		arr = append(arr, time.Duration(900+i*5)*time.Millisecond)
	}
	for i := range 10 {
		arr = append(arr, time.Duration(1000+i*5)*time.Millisecond)
	}
	p := traffic.Profile{Name: "edge", Kind: traffic.Steady, Rate: 1, Duration: 2 * time.Second}
	r, err := Run(p, arr, Options{Limit: 10, Window: time.Second, Burst: 10})
	if err != nil {
		t.Fatal(err)
	}
	fixed := r.Result(limiter.FixedWindow)
	if fixed.Accepted != 20 || fixed.Overshoot != 2 {
		t.Fatalf("fixed window = %d accepted, overshoot %.2f", fixed.Accepted, fixed.Overshoot)
	}
	for _, a := range []limiter.Algorithm{limiter.SlidingWindow, limiter.LeakyBucket} {
		if x := r.Result(a); x.Overshoot > 1.1 {
			t.Fatalf("%s overshoot %.2f", a, x.Overshoot)
		}
	}
	if r.Best.Smoothness == limiter.FixedWindow || r.Best.Throughput != limiter.FixedWindow {
		t.Fatalf("best = %+v", r.Best)
	}
	if len(r.Notes) == 0 {
		t.Fatal("no notes")
	}
}

func TestLeakyBucketDelaysInsteadOfBursting(t *testing.T) {
	arr := make([]time.Duration, 10) // ten at once
	p := traffic.Profile{Name: "spike", Kind: traffic.Steady, Rate: 1, Duration: 3 * time.Second}
	r, err := Run(p, arr, Options{Limit: 5, Window: time.Second, Burst: 10,
		Algorithms: []limiter.Algorithm{limiter.LeakyBucket, limiter.TokenBucket}})
	if err != nil {
		t.Fatal(err)
	}
	leaky, token := r.Results[0], r.Results[1]
	if leaky.Accepted != 10 || leaky.MaxDelay != 1800*time.Millisecond || leaky.P50Delay != 800*time.Millisecond {
		t.Fatalf("leaky = %+v", leaky)
	}
	if leaky.PeakWindow != 5 {
		t.Fatalf("leaky output peak %d, want the drain rate 5", leaky.PeakWindow)
	}
	if token.Accepted != 10 || token.PeakWindow != 10 || token.MaxDelay != 0 {
		t.Fatalf("token = %+v", token)
	}
	served := 0
	for _, pt := range leaky.Timeline {
		served += pt.Served
	}
	if served != 10 || leaky.Timeline[0].Served != 3 {
		t.Fatalf("leaky served per slice: %+v", leaky.Timeline)
	}
	if r.Best.Latency != limiter.TokenBucket {
		t.Fatalf("latency winner %s", r.Best.Latency)
	}
}

func TestTimelineAndDrought(t *testing.T) {
	p := traffic.Profile{Name: "x", Kind: traffic.Steady, Rate: 1, Duration: 2 * time.Second}
	arr := ms(0, 100, 200, 300, 1500)
	r, err := Run(p, arr, Options{Limit: 2, Window: time.Second, Burst: 2,
		Algorithms: []limiter.Algorithm{limiter.FixedWindow}})
	if err != nil {
		t.Fatal(err)
	}
	f := r.Results[0]
	if len(f.Timeline) != 4 || f.Timeline[0].Accepted != 2 || f.Timeline[0].Rejected != 2 || f.Timeline[3].Accepted != 1 {
		t.Fatalf("timeline = %+v", f.Timeline)
	}
	if f.Timeline[0].Level != 1 || f.Timeline[2].Level != 0 {
		t.Fatalf("levels = %+v", f.Timeline)
	}
	if f.LongestDrought != 1400*time.Millisecond {
		t.Fatalf("drought = %v, want 1.4s (100ms..1500ms)", f.LongestDrought)
	}
	if f.MeanRetry != 750*time.Millisecond {
		t.Fatalf("mean retry = %v", f.MeanRetry)
	}
}

func TestRunProfileDeterministic(t *testing.T) {
	p, _ := traffic.Lookup("burst")
	a, err := RunProfile(p, 42, DefaultOptions())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := RunProfile(p, 42, DefaultOptions())
	if len(a.Results) != 4 || a.Arrivals == 0 || a.Seed != 42 {
		t.Fatalf("race = %+v", a)
	}
	for i := range a.Results {
		if a.Results[i].Accepted != b.Results[i].Accepted || a.Results[i].P95Delay != b.Results[i].P95Delay {
			t.Fatal("same seed, different outcome")
		}
		if x := a.Results[i]; x.Accepted+x.Rejected != a.Arrivals {
			t.Fatalf("%s lost requests", x.Algorithm)
		}
	}
}

func TestRunRejectsBadInput(t *testing.T) {
	p := traffic.Profile{Name: "x", Kind: traffic.Steady, Rate: 1, Duration: time.Second}
	if _, err := Run(p, ms(5, 1), DefaultOptions()); err == nil {
		t.Fatal("unsorted arrivals accepted")
	}
	if _, err := Run(p, nil, Options{Limit: 0, Window: time.Second}); err == nil {
		t.Fatal("zero limit accepted")
	}
	if _, err := RunProfile(traffic.Profile{Name: "bad"}, 1, DefaultOptions()); err == nil {
		t.Fatal("invalid profile accepted")
	}
	if r, _ := Run(p, nil, DefaultOptions()); r.Result("nope") != nil || r.Results[0].AcceptRatio != 0 {
		t.Fatal("empty run")
	}
}
