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
		{5, 0.5, 3 * time.Millisecond}, // the median of five
		{12, 0.5, 6 * time.Millisecond},
		{40, 1, 40 * time.Millisecond},
	} {
		if got := Percentile(series(c.n), c.q); got != c.want {
			t.Errorf("Percentile of %d samples at %v = %s, want %s", c.n, c.q, got, c.want)
		}
	}
	if Percentile(nil, 0.99) != 0 {
		t.Error("the percentile of no samples is not 0")
	}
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
