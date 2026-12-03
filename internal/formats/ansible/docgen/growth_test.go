package docgen

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/cputime"
)

// growthFactor is how much more input big gets than small. Linear work takes about eight times as long on eight times the input and
// quadratic work sixty-four times; the bound between them, 24, leaves linear work a threefold margin for a slower core or a busy cache.
const growthFactor = 8

// growth reports whether work grows linearly with its input: it runs small and big (growthFactor times the input of small) five times
// each, alternating, and compares the least CPU time of each. It measures the CPU time of its own thread, not the wall clock: on a host
// at a load of 40 to 60 a conversion of 0.14 s took 8 s of wall clock, waiting for a processor, and the ratio of two wall clocks
// measured the host (Q-ARCH-702). A big run under floor passes: its ratio means nothing, and quadratic work at the sizes of the tests
// takes 0.4 to 15 s.
func growth(t *testing.T, what string, small, big func()) {
	t.Helper()
	const (
		ratio = 24
		runs  = 5
		floor = 20 * time.Millisecond
	)
	cpu, done := cputime.Thread()
	defer done()
	timed := func(run func()) time.Duration {
		start := cpu()
		run()
		return cpu() - start
	}
	s, b := time.Duration(1<<63-1), time.Duration(1<<63-1)
	for range runs {
		s = min(s, timed(small))
		b = min(b, timed(big))
	}
	if b > floor && b > ratio*s {
		t.Errorf("%s: %d times the input took %v of CPU time against %v, %.1f times as long (linear work takes about %d, quadratic %d)",
			what, growthFactor, b, s, float64(b)/float64(s), growthFactor, growthFactor*growthFactor)
	}
}
