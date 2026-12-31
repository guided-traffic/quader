package docgen

import (
	"fmt"
	"strings"
	"testing"
)

// TestR_ANS_053_AChangelogOfManyCategoriesConvertsInLinearTime: changelog.yaml is converted in the publish request. A release whose changes
// hold many categories of their own made the converter look each one up again among all of them, so the work grew with their square:
// 12,000 keys took 4.8 s and 48,000 took 71 s on one core of an Apple M1 Ultra. The test compares 2,500 categories with 20,000 (growth);
// 20,000 keys are 40,000 of the 100,000 nodes, 340 KiB.
func TestR_ANS_053_AChangelogOfManyCategoriesConvertsInLinearTime(t *testing.T) {
	reader := func(keys int) *ChangelogReader {
		var b strings.Builder
		b.WriteString("releases:\n  1.0.0:\n    changes:\n")
		for i := range keys {
			fmt.Fprintf(&b, "      k%06d: x\n", i)
		}
		c := NewChangelogReader(t.Context())
		c.Take(changelogYAML, []byte(b.String()))
		return c
	}
	small, big := reader(20_000/growthFactor), reader(20_000)
	growth(t, "a changelog's categories", func() { _, _ = small.Changelog("ns.coll") }, func() { _, _ = big.Changelog("ns.coll") })
	if cl, err := big.Changelog("ns.coll"); err != nil || cl == nil || !strings.Contains(cl.Body, "### K019999\n\n- x\n") {
		t.Fatalf("the last category is missing: %v", cl)
	}
}
