package traffic

import (
	"math"
	"slices"
	"testing"
	"time"
)

func TestGenerateIsDeterministicAndSorted(t *testing.T) {
	for _, p := range Builtin() {
		a, err := Generate(p, 7)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := Generate(p, 7)
		if !slices.Equal(a, b) {
			t.Fatalf("%s: same seed gave different arrivals", p.Name)
		}
		c, _ := Generate(p, 8)
		if slices.Equal(a, c) {
			t.Fatalf("%s: different seeds gave identical arrivals", p.Name)
		}
		if !slices.IsSorted(a) || a[0] < 0 || a[len(a)-1] >= p.Duration {
			t.Fatalf("%s: arrivals unsorted or out of range", p.Name)
		}
	}
}

func TestGenerateMatchesMeanRate(t *testing.T) {
	for _, p := range Builtin() {
		p.Duration = 20 * time.Minute
		a, _ := Generate(p, 1)
		got := float64(len(a)) / p.Duration.Seconds()
		if want := p.MeanRate(); math.Abs(got-want)/want > 0.05 {
			t.Fatalf("%s: observed %.2f/s, want about %.2f/s", p.Name, got, want)
		}
	}
}

func TestBuiltinsShareTheLoad(t *testing.T) {
	var rates []float64
	for _, p := range Builtin() {
		rates = append(rates, p.MeanRate())
	}
	lo, hi := slices.Min(rates), slices.Max(rates)
	if hi/lo > 1.1 {
		t.Fatalf("built-in mean rates differ too much: %v", rates)
	}
}

func TestShapes(t *testing.T) {
	burst, _ := Lookup("BURST")
	if burst.RateAt(0) != 6 || burst.RateAt(5*time.Second+time.Millisecond) != 48 || burst.RateAt(8*time.Second) != 6 {
		t.Fatal("burst spike not where expected")
	}
	if burst.PeakRate() != 48 {
		t.Fatal(burst.PeakRate())
	}
	wave, _ := Lookup("wave")
	if math.Abs(wave.RateAt(0)-12*0.15) > 1e-9 || math.Abs(wave.RateAt(10*time.Second)-12*1.85) > 1e-9 {
		t.Fatalf("wave trough %.2f crest %.2f", wave.RateAt(0), wave.RateAt(10*time.Second))
	}
	steady, _ := Lookup("steady")
	if steady.RateAt(time.Hour) != 12 || steady.PeakRate() != 12 || steady.MeanRate() != 12 {
		t.Fatal("steady is not constant")
	}
	if _, err := Lookup("tsunami"); err == nil {
		t.Fatal("unknown profile accepted")
	}
}

func TestValidate(t *testing.T) {
	bad := []Profile{
		{Name: "a", Kind: Steady, Rate: 0, Duration: time.Second},
		{Name: "b", Kind: Steady, Rate: 1},
		{Name: "c", Kind: Burst, Rate: 1, Duration: time.Second, Every: time.Second, Length: 2 * time.Second, Factor: 2},
		{Name: "d", Kind: Wave, Rate: 1, Duration: time.Second, Period: time.Second, Amplitude: 2},
		{Name: "e", Kind: "zigzag", Rate: 1, Duration: time.Second},
	}
	for _, p := range bad {
		if _, err := Generate(p, 1); err == nil {
			t.Fatalf("profile %s accepted", p.Name)
		}
	}
}

func TestSummarize(t *testing.T) {
	arr := []time.Duration{0, 100 * time.Millisecond, 1500 * time.Millisecond, 3 * time.Second}
	s := Summarize(arr, 2*time.Second, time.Second)
	if s.Arrivals != 4 || !slices.Equal(s.Counts, []int{2, 1}) {
		t.Fatalf("summary = %+v", s)
	}
	if s.MeanRate != 2 || s.PeakRate != 2 {
		t.Fatalf("rates = %v %v", s.MeanRate, s.PeakRate)
	}
	if math.Abs(s.CV-1.0/3) > 1e-9 {
		t.Fatalf("cv = %v", s.CV)
	}
	if z := Summarize(nil, 0, 0); z.CV != 0 || len(z.Counts) != 1 {
		t.Fatalf("empty = %+v", z)
	}
}

func TestBurstierProfilesHaveHigherCV(t *testing.T) {
	cv := map[string]float64{}
	for _, p := range Builtin() {
		a, _ := Generate(p, 3)
		cv[p.Name] = Summarize(a, p.Duration, time.Second).CV
	}
	if !(cv["burst"] > cv["wave"] && cv["wave"] > cv["steady"]) {
		t.Fatalf("cv ordering = %v", cv)
	}
}
