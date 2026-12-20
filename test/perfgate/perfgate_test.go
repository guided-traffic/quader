package perfgate

import (
	"slices"
	"testing"
	"time"
)

func TestR_ARCH_027_APercentileIsTheNearestRank(t *testing.T) {
	series := func(n int) []time.Duration {
		out := make([]time.Duration, n)
		for i := range out {
			out[i] = time.Duration(n-i) * time.Millisecond // descending: the order of the samples does not matter
		}
		return out
	}
	for _, c := range []struct {
		n    int
		q    float64
		want time.Duration
	}{
		{12, 0.99, 12 * time.Millisecond},  // fewer than 100: the maximum
		{100, 0.99, 99 * time.Millisecond}, // the second largest
		{200, 0.99, 198 * time.Millisecond},
		{2000, 0.99, 1980 * time.Millisecond},
		{150, 0.99, 149 * time.Millisecond}, // 148.5 rounds up
		{20, 0.95, 19 * time.Millisecond},
		{5, 0.5, 3 * time.Millisecond}, // the median of five
		{12, 0.5, 6 * time.Millisecond},
		{40, 1, 40 * time.Millisecond},
	} {
		s := series(c.n)
		if got := Percentile(s, c.q); got != c.want {
			t.Errorf("Percentile of %d samples at %v = %s, want %s", c.n, c.q, got, c.want)
		}
		if !slices.Equal(s, series(c.n)) {
			t.Errorf("Percentile of %d samples reordered them", c.n)
		}
	}
	if got := Percentile([]float64{0.4, 0.1, 0.3, 0.2}, 0.5); got != 0.2 {
		t.Errorf("Percentile of four floats at 0.5 = %v, want 0.2", got)
	}
	if Percentile([]time.Duration(nil), 0.99) != 0 {
		t.Error("the percentile of no samples is not 0")
	}
}

func TestR_ARCH_027_TheSwitchIsOnOnlyAtOne(t *testing.T) {
	for v, want := range map[string]bool{"1": true, "": false, "0": false, "true": false, " 1": false} {
		t.Setenv(Env, v)
		if On() != want {
			t.Errorf("%s=%q: On() = %t, want %t", Env, v, !want, want)
		}
	}
}
