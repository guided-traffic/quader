package docgen

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestR_ANS_053_AChangelogOfManyCategoriesConvertsInLinearTime: changelog.yaml is converted in the publish request. A release whose changes
// hold many categories of their own made the converter look each one up again among all of them, so the work grew with their square:
// 12,000 keys took 4.8 s and 48,000 took 71 s on one core of an Apple M1 Ultra. 20,000 keys (40,000 of the 100,000 nodes, 340 KiB) take
// about 30 ms now; the bound leaves a factor of thirty for a slow machine.
func TestR_ANS_053_AChangelogOfManyCategoriesConvertsInLinearTime(t *testing.T) {
	const bound = time.Second
	var b strings.Builder
	b.WriteString("releases:\n  1.0.0:\n    changes:\n")
	for i := range 20_000 {
		fmt.Fprintf(&b, "      k%06d: x\n", i)
	}
	c := NewChangelogReader()
	c.Take(changelogYAML, []byte(b.String()))
	start := time.Now()
	cl := c.Changelog("ns.coll")
	if took := time.Since(start); took > bound {
		t.Errorf("a changelog of 20,000 categories took %v, more than %v", took, bound)
	}
	if cl == nil || !strings.Contains(cl.Body, "### K019999\n\n- x\n") {
		t.Fatalf("the last category is missing: %v", cl)
	}
}
