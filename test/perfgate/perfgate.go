// Package perfgate is the performance switch and the percentile of every test that bounds a tail (Q-ARCH-1394, Q-ARCH-1397): the unit
// tests of internal/, the integration harness, the end-to-end tests and the vulnerability performance run read them here. It imports
// the standard library only, so that a unit test of a package the integration harness depends on imports it without a cycle and the
// end-to-end tests link no package of the product.
package perfgate

import (
	"cmp"
	"math"
	"os"
	"slices"
)

// Env is the switch of the bounds of the reference environment: a tail (a p99, a maximum) or a tight median is enforced only where
// it is "1", in `make test-performance` and the jobs of the workflow "HA and Performance (nightly)". A test on a push shares its runner
// with other jobs, whose CPU throttling stalls a whole process for 100 ms and more at a time (Q-ARCH-220), so it checks what such a
// stall cannot explain and logs the tail (Q-ARCH-1298).
const Env = "QUADER_PERF_GATE"

// On reports whether the switch is set.
func On() bool { return os.Getenv(Env) == "1" }

// Percentile returns the nearest-rank q-quantile (0 < q ≤ 1) of the samples, the zero value for none: the smallest sample that at
// least q of them do not exceed. With fewer than 100 samples the p99 is the maximum, the strictest reading; with 100 it is the second
// largest. The samples are not reordered.
func Percentile[T cmp.Ordered](samples []T, q float64) T {
	if len(samples) == 0 {
		var zero T
		return zero
	}
	s := slices.Clone(samples)
	slices.Sort(s)
	i := int(math.Ceil(q*float64(len(s))-1e-9)) - 1
	return s[min(max(i, 0), len(s)-1)]
}
