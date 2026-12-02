package docgen

import (
	"testing"
	"time"
)

// growthFactor is how much more input big gets than small. Linear work takes about eight times as long on eight times the input and
// quadratic work sixty-four times; the bound between them, 24, leaves linear work a threefold margin for a loaded machine and the race
// detector, where a bound in milliseconds measures the machine (four times the input against a bound of 8 failed at 8.3 to 10.9 under the
// race detector on a host with a load of 50 to 70).
const growthFactor = 8

// growth reports whether work grows linearly with its input: it runs small and big (growthFactor times the input of small) five times
// each, alternating so that a burst of load falls on both, and compares the fastest runs. A big run under floor is too short for its
// ratio to mean anything and passes.
func growth(t *testing.T, what string, small, big func()) {
	t.Helper()
	const (
		ratio = 24
		runs  = 5
		floor = 20 * time.Millisecond
	)
	timed := func(run func()) time.Duration {
		start := time.Now()
		run()
		return time.Since(start)
	}
	s, b := time.Duration(1<<63-1), time.Duration(1<<63-1)
	for range runs {
		s = min(s, timed(small))
		b = min(b, timed(big))
	}
	if b > floor && b > ratio*s {
		t.Errorf("%s: %d times the input took %v against %v, %.1f times as long (linear work takes about %d, quadratic %d)",
			what, growthFactor, b, s, float64(b)/float64(s), growthFactor, growthFactor*growthFactor)
	}
}
