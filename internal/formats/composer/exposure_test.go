package composer

import (
	"strings"
	"testing"
)

// TestR_COMPOSER_027_ARangeIsAConstraintOfAtMost256Bytes: an exposure rule's range is a constraint of R-COMPOSER-004 of at most 256 bytes,
// matched as composer's solver matches a version; a version of a stability below stable is in the range of its release, since the rule's
// prereleases decides it.
func TestR_COMPOSER_027_ARangeIsAConstraintOfAtMost256Bytes(t *testing.T) {
	x := exposure{}
	long := ">=1.0 <2.0" + strings.Repeat(" ", 256-len(">=1.0 <2.0"))
	if len(long) != 256 || x.ValidateRange(long) != nil {
		t.Fatalf("a range of %d bytes was refused: %v", len(long), x.ValidateRange(long))
	}
	if err := x.ValidateRange(long + " "); err == nil {
		t.Error("a range of 257 bytes was accepted")
	}
	for _, bad := range []string{"", " ", ">=", "1.0 <<2", "^1.2 ||"} {
		if x.ValidateRange(bad) == nil {
			t.Errorf("ValidateRange(%q) accepted it", bad)
		}
	}
	for _, c := range []struct {
		rng, v string
		want   bool
	}{
		{"^1.2", "1.2.0", true},
		{"^1.2", "v1.99.0", true},
		{"^1.2", "1.1.9", false},
		{"^1.2", "2.0.0", false},
		{"^1.2", "1.3.0-RC1", true},
		{">=1.0 <2.0", "1.0.0", true},
		{">=1.0 <2.0", "1.0.0.0", true},
		{">=1.0 <2.0", "1.9.9", true},
		{">=1.0 <2.0", "2.0.0", false},
		{">=1.0 <2.0", "0.9.9", false},
		{">=1.0 <2.0", "dev-main", false},
		{long, "1.5.0", true},
		{"^1.2", "not a version", false},
		{"1.0 <<2", "1.0.0", false},
	} {
		if got := x.InRange(c.v, c.rng); got != c.want {
			t.Errorf("InRange(%s, %q) = %v, want %v", c.v, c.rng, got, c.want)
		}
	}
}
