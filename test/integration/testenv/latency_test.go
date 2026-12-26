package testenv

import (
	"fmt"
	"testing"
	"time"
)

// verdicts records what a check reported instead of failing the test that runs it.
type verdicts struct {
	testing.TB
	failed bool
	logs   []string
}

func (v *verdicts) Helper()                    {}
func (v *verdicts) Logf(f string, args ...any) { v.logs = append(v.logs, fmt.Sprintf(f, args...)) }
func (v *verdicts) Errorf(string, ...any)      { v.failed = true }
func (v *verdicts) Fatalf(string, ...any)      { v.failed = true }

func ms(d ...int) []time.Duration {
	out := make([]time.Duration, len(d))
	for i, v := range d {
		out[i] = time.Duration(v) * time.Millisecond
	}
	return out
}

// R-ARCH-027 (P-13, Q-ARCH-1298): the checks of a push tell a stalled runner from a broken mechanism, which the tail alone does not.
// Run 50533314769 measured R-CI-019 without Valkey as 12 trials whose slowest took 1.50288786 s against cluster.epoch_poll_interval
// (500 ms) plus 1 s.
func TestR_ARCH_027_TheChecksOfAPushTellAStallFromABrokenMechanism(t *testing.T) {
	const poll, bound = 500 * time.Millisecond, 1500 * time.Millisecond
	// Eleven trials found by the poll and the one a stall held (the recorded slowest).
	stalled := append(ms(40, 120, 260, 310, 480, 90, 220, 400, 510, 150, 330), 1502887860*time.Nanosecond)
	// A poll that runs at a quarter of its rate: the trials wait up to two seconds.
	slowPoll := ms(1900, 300, 1700, 1600, 800, 2000, 1550, 100, 1800, 1650, 1200, 1950)
	// Woken by the message with the poll at 2 s: a few milliseconds, one stalled for half a second.
	woken := append(ms(4, 6, 3, 9, 5, 7, 4, 3, 8, 6, 5, 4, 3, 7, 6, 5, 4, 9, 3), 520*time.Millisecond)
	// The message lost: the poll at 2 s finds each mapping a uniform share of it later.
	polled := ms(1400, 300, 1900, 900, 1200, 80, 1700, 1500, 650, 1100, 1800, 450, 1300, 1000, 1600, 700, 1250, 1950, 850, 1450)

	check := func(name string, run func(tb testing.TB), wantFail bool) {
		t.Helper()
		v := &verdicts{TB: t}
		run(v)
		if v.failed != wantFail {
			t.Errorf("%s: failed %v, want %v; logged %q", name, v.failed, wantFail, v.logs)
		}
	}
	check("the recorded run, per change", func(tb testing.TB) { CheckPolled(tb, "mappings", stalled, bound) }, false)
	check("a poll at a quarter of its rate, per change", func(tb testing.TB) { CheckPolled(tb, "mappings", slowPoll, bound) }, true)
	check("a stalled message, per change", func(tb testing.TB) { CheckWoken(tb, "mappings", "mappings", woken, 4*poll) }, false)
	check("a lost message, per change", func(tb testing.TB) { CheckWoken(tb, "mappings", "mappings", polled, 4*poll) }, true)

	// The tail of the recorded run is past the bound: logged on a push, a failure with the switch.
	t.Setenv(PerfGateEnv, "")
	check("the recorded tail on a push", func(tb testing.TB) { CheckTail(tb, "p99", Percentile(stalled, 0.99), bound) }, false)
	t.Setenv(PerfGateEnv, "1")
	check("the recorded tail with the switch", func(tb testing.TB) { CheckTail(tb, "p99", Percentile(stalled, 0.99), bound) }, true)
	check("a tail within the bound with the switch", func(tb testing.TB) { CheckTail(tb, "p99", Percentile(stalled[:11], 0.99), bound) }, false)
}

// A call that a stall held counts the time the process ran, and one its mechanism held counts whole. The cases are measured ones of
// a command under valkey.command_timeout (500 ms) (Q-HA-12860): the runner stood still for 459.8 ms past the deadline; the caller of
// a command answered after 0.6 ms went on 727.7 ms later; the client library held a command for 997.7 ms (Q-HA-569).
func TestR_ARCH_027_AStallIsNoTimeOfACall(t *testing.T) {
	start := time.Now()
	at := func(ms float64) time.Time { return start.Add(time.Duration(ms * float64(time.Millisecond))) }
	for name, c := range map[string]struct {
		stalls []stall
		end    float64
		want   time.Duration
	}{
		"no stall":                           {nil, 500.3, 500300 * time.Microsecond},
		"a stall past the deadline":          {[]stall{{at(499), at(959.8)}}, 959.9, 499100 * time.Microsecond},
		"a stall after the answer":           {[]stall{{at(-40), at(728)}}, 728.3, 300 * time.Microsecond},
		"a stall that goes on after the end": {[]stall{{at(490), at(800)}}, 700, 490 * time.Millisecond},
		"two stalls":                         {[]stall{{at(100), at(150)}, {at(450), at(620)}}, 630, 410 * time.Millisecond},
		"stalls before and after the call":   {[]stall{{at(-90), at(-10)}, {at(600), at(700)}}, 510, 510 * time.Millisecond},
		"a call its mechanism held":          {[]stall{{at(200), at(215)}}, 997.7, 982700 * time.Microsecond},
	} {
		s := &Stalls{spans: c.stalls}
		if got := s.Ran(start, at(c.end)).Round(time.Microsecond); got != c.want {
			t.Errorf("%s: ran %s, want %s", name, got, c.want)
		}
	}

	watch := WatchStalls()
	time.Sleep(3 * time.Millisecond)
	watch.Stop() // on a machine that gives the process its CPU nothing is recorded, on another whatever was: only the end is asserted
}
