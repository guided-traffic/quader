package testenv

import (
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/perfgate"
)

// PerfGateEnv is the performance switch of perfgate.Env: a tail or a tight median is enforced only where it is set.
const PerfGateEnv = perfgate.Env

// PerfGate reports whether the switch is on (perfgate.On).
func PerfGate() bool { return perfgate.On() }

// Percentile is the nearest-rank q-quantile of the samples (perfgate.Percentile).
func Percentile(d []time.Duration, q float64) time.Duration { return perfgate.Percentile(d, q) }

// Report logs the number of samples, their p50, p99 and maximum, and returns the p50 and the p99.
func Report(tb testing.TB, what string, d []time.Duration) (p50, p99 time.Duration) {
	tb.Helper()
	p50, p99 = Percentile(d, 0.5), Percentile(d, 0.99)
	tb.Logf("%s: n=%d p50=%s p99=%s max=%s", what, len(d), p50.Round(time.Microsecond), p99.Round(time.Microsecond),
		Percentile(d, 1).Round(time.Microsecond))
	return p50, p99
}

// CheckTail applies a bound of the reference environment to a tail or a tight median: above it a test fails with the switch
// (PerfGate) and logs the value without it.
func CheckTail(tb testing.TB, what string, got, bound time.Duration) {
	tb.Helper()
	switch {
	case got <= bound:
	case !PerfGate():
		tb.Logf("%s %s above %s; enforced with %s=1 (Q-ARCH-220)", what, got, bound, PerfGateEnv)
	default:
		tb.Errorf("%s %s above the bound %s", what, got, bound)
	}
}

// CheckWoken asserts that a notification and not the poll carried the work: what is the name of the samples ("pick-ups",
// "changes"), carried the thing that was carried. The poll runs every poll and a sample it finds waited a uniform share of
// that period, so one that took a fifth of a poll or more did not start on the notification (with the poll at 5 s a fifth is
// 1 s, ten times what a woken job needs on a quiet machine). A broken wake-up leaves four in five samples there; one in ten is
// the room a stalled runner gets for the samples in flight while it stands still (Q-ARCH-468, Q-ARCH-495).
func CheckWoken(tb testing.TB, what, carried string, lat []time.Duration, poll time.Duration) {
	tb.Helper()
	window := poll / 5
	var late int
	for _, d := range lat {
		if d >= window {
			late++
		}
	}
	tb.Logf("%s not woken by the notification (at least %s): %d of %d", what, window, late, len(lat))
	if late > len(lat)/10 {
		tb.Fatalf("%d of %d %s took %s or more with the poll at %s: the %s were found by the poll, not woken by the notification",
			late, len(lat), what, window, poll, carried)
	}
}

// CheckPolled asserts that the poll carried the work while the notification cannot: a sample the poll finds waited at most
// one poll interval and its own work, so one above the bound missed a poll. A poll that stopped or runs at a fraction of its
// rate leaves many samples there; one in ten is the room a stalled runner gets for the samples in flight while it stands
// still. The bound as a p99 is a statement about the machine and is enforced with the switch (CheckTail, Q-ARCH-1298).
func CheckPolled(tb testing.TB, what string, lat []time.Duration, bound time.Duration) {
	tb.Helper()
	var late int
	for _, d := range lat {
		if d > bound {
			late++
		}
	}
	tb.Logf("%s above %s: %d of %d", what, bound, late, len(lat))
	if late > len(lat)/10 {
		tb.Fatalf("%d of %d %s took more than %s: the poll did not carry them", late, len(lat), what, bound)
	}
}
