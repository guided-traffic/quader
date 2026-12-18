package apk

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_APK_025_TheRangeOfARuleIsApksOrder holds the dimensions and the range syntax of an exposure rule to apk's order (R-APK-025,
// R-APK-005, Q-APK-76): names and versions, a remote whole (Q-APK-75), the indexes cut (Q-APK-74); a range admits what lies inside it,
// refuses what lies outside, and a text that is no range admits nothing. Microseconds, no data.
func TestR_APK_025_TheRangeOfARuleIsApksOrder(t *testing.T) {
	x := exposure{}
	if d := x.Dimensions(); !d.Packages || !d.Versions || d.Tags || !d.Documents || len(d.Whole) != 1 || d.Whole[formats.Remote] == "" {
		t.Errorf("the dimensions are %+v; want names and versions, the indexes cut, a remote whole", d)
	}
	for _, c := range []struct {
		expr    string
		in, out []string
	}{
		{">=1.0-r0 <2", []string{"1.0-r0", "1.0-r1", "1.0_p1", "1.9.9", "1.0a"}, []string{"2", "0.9", "1.0_rc1", "1.0", "2.0_alpha1"}},
		{"=1.0-r0", []string{"1.0-r0"}, []string{"1.0-r1", "1.0"}},
		{">9f-r0", []string{"9g-r0", "10"}, []string{"9f-r0", "9e"}},
	} {
		if err := x.ValidateRange(c.expr); err != nil {
			t.Fatalf("ValidateRange(%q) = %v", c.expr, err)
		}
		for _, v := range c.in {
			if !x.InRange(v, c.expr) {
				t.Errorf("InRange(%q, %q) is false", v, c.expr)
			}
		}
		for _, v := range c.out {
			if x.InRange(v, c.expr) {
				t.Errorf("InRange(%q, %q) is true", v, c.expr)
			}
		}
	}
	for _, bad := range []string{"", ">=v1.0", ">=1.0  <2", "~1.0", ">= 1.0", ">=1.0-rx", ">=1.0 " + strings.Repeat("<9.9.9 ", 40)} {
		if x.ValidateRange(bad) == nil || x.InRange("1.0", bad) {
			t.Errorf("the range %q is taken", bad)
		}
	}
}
