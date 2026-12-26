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

// Stalls are the times this process stood still: a goroutine that sleeps 1 ms at a time woke stallMin or more later, because the
// machine gave the process no CPU. A bound on one call that a mechanism ends by a timer (valkey.command_timeout) is checked on the
// time the process ran (Ran): a stall ends every timer late, and no code of the call can end it sooner (Q-HA-12860).
type Stalls struct {
	stop, done chan struct{}
	spans      []stall // written by watch, read once done is closed
}

type stall struct{ from, to time.Time }

const stallMin = 10 * time.Millisecond

// WatchStalls records the stalls from now until Stop.
func WatchStalls() *Stalls {
	s := &Stalls{stop: make(chan struct{}), done: make(chan struct{})}
	go s.watch()
	return s
}

func (s *Stalls) watch() {
	defer close(s.done)
	for from := time.Now(); ; {
		select {
		case <-s.stop:
			return
		default:
		}
		time.Sleep(time.Millisecond)
		to := time.Now()
		if to.Sub(from) >= stallMin {
			s.spans = append(s.spans, stall{from, to})
		}
		from = to
	}
}

// Stop ends the watch; Ran and Longest are read after it. The caller stops once: the calls it asks about have returned by then, so
// a stall that held one of them is recorded.
func (s *Stalls) Stop() {
	close(s.stop)
	<-s.done
}

// Ran is the time between from and to without the stalls in it.
func (s *Stalls) Ran(from, to time.Time) time.Duration {
	ran := to.Sub(from)
	for _, st := range s.spans {
		lo, hi := st.from, st.to
		if lo.Before(from) {
			lo = from
		}
		if hi.After(to) {
			hi = to
		}
		if hi.After(lo) {
			ran -= hi.Sub(lo)
		}
	}
	return ran
}

// Longest is the longest stall, zero without one.
func (s *Stalls) Longest() time.Duration {
	var longest time.Duration
	for _, st := range s.spans {
		longest = max(longest, st.to.Sub(st.from))
	}
	return longest
}
