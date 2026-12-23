package docgen

import (
	"testing"

	"github.com/guided-traffic/quader/test/cputime"
)

// growthFactor is how much more input big gets than small.
const growthFactor = cputime.GrowthFactor

// growth fails the test when work takes longer than in proportion to its input (cputime.Linear). At the sizes of the tests quadratic work
// takes 0.4 to 15 s.
func growth(t *testing.T, what string, small, big func()) {
	t.Helper()
	cputime.Linear(t, what, small, big)
}
