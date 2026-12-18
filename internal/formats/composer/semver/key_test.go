package semver

import (
	"bytes"
	"strings"
	"testing"
)

// order is the order Key must keep: a string that does not normalize first and by its bytes, then the versions by Compare over their
// normalized forms, the version as written breaking a tie.
func order(a, b string) int {
	na, ea := Normalize(a)
	nb, eb := Normalize(b)
	switch {
	case ea != nil && eb != nil:
		return strings.Compare(a, b)
	case ea != nil:
		return -1
	case eb != nil:
		return 1
	}
	if c := Compare(na, nb); c != 0 {
		return c
	}
	return strings.Compare(a, b)
}

// R-COMPOSER-004, R-API-029: the stored sort key orders versions as Compare does, every pair of a list that holds each stability, the
// patch versions, branches, the end of a version against a further part, leading zeros, a number past 64 bits, date versions, two
// spellings of one version and strings that are no versions. Strings only, under a millisecond.
func TestR_COMPOSER_004_TheSortKeyOrdersVersionsAsCompare(t *testing.T) {
	vs := []string{
		"1.0.0", "v1.0.0", "1.0", "1.0.0.0", "1.0.0-dev", "1.0.0-alpha", "1.0.0-alpha2", "1.0.0-alpha10", "1.0.0-a3", "1.0.0-beta",
		"1.0.0-beta.1", "1.0.0-b2", "1.0.0-RC1", "1.0.0-rc2", "1.0.0-patch1", "1.0.0-p2", "1.0.0-pl3", "1.0.1", "1.0.01", "1.10.0",
		"1.9.0", "10.0.0", "0.1", "2.x-dev", "2.0.x-dev", "dev-main", "dev-feature", "dev-a", "2026.12.18", "2026.12.18.1",
		"99999999999999999999999.0", "99999999999999999998.0", "1.0.0-beta1-dev", "1.0.0-stable", "not a version", "", "x",
	}
	for _, a := range vs {
		for _, b := range vs {
			got := sign(bytes.Compare(Key(a), Key(b)))
			if want := order(a, b); got != want {
				t.Errorf("Key(%q) against Key(%q) = %d, Compare's order %d", a, b, got, want)
			}
			if a != b && bytes.HasPrefix(Key(b), Key(a)) {
				t.Errorf("Key(%q) is a prefix of Key(%q)", a, b)
			}
		}
	}
}
