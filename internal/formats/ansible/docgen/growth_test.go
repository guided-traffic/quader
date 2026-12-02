package docgen

import (
	"testing"
	"time"
)

// growth reports whether work grows linearly with its input: it runs small and big (four times the input of small) three times each and
// compares the fastest runs. Linear work takes about four times as long on four times the input and quadratic work sixteen times, on any
// machine and under the race detector alike, where a bound in milliseconds measures the machine. A big run under floor is too short for
// its ratio to mean anything and passes.
func growth(t *testing.T, what string, small, big func()) {
	t.Helper()
	const (
		ratio = 8
		floor = 20 * time.Millisecond
	)
	fastest := func(run func()) time.Duration {
		best := time.Duration(1<<63 - 1)
		for range 3 {
			start := time.Now()
			run()
			best = min(best, time.Since(start))
		}
		return best
	}
	s, b := fastest(small), fastest(big)
	if b > floor && b > ratio*s {
		t.Errorf("%s: four times the input took %v against %v, %.1f times as long (linear work takes about 4, quadratic 16)",
			what, b, s, float64(b)/float64(s))
	}
}
