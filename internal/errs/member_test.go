package errs

import (
	"fmt"
	"testing"
)

// TestR_REPO_019_AnItemHeldBackIsAnsweredByTheCodeOrTheMark: a member's refusal holds its stored item back when it is 403
// populate_not_permitted or its format marked it (formats/go.md Q-GO-17100), also below a wrapper; the same code without the mark, a
// refusal by delivery rules and every other answer do not. The mark puts the refusal into neither list of the walk. Unit, microseconds.
func TestR_REPO_019_AnItemHeldBackIsAnsweredByTheCodeOrTheMark(t *testing.T) {
	marked := E(Forbidden, CodeGoNotVerified, "x", WithHeldBack())
	for _, c := range []struct {
		name string
		err  error
		want bool
	}{
		{"marked by its format", marked, true},
		{"marked, below a wrapper", fmt.Errorf("serve check: %w", marked), true},
		{"a fill the caller may not make", E(Forbidden, CodePopulateNotPermitted, "x"), true},
		{"the same code without the mark", E(Forbidden, CodeGoNotVerified, "x"), false},
		{"the delivery rules", E(Forbidden, CodeNotAllowedInRepository, "x"), false},
		{"a missing item", E(NotFound, CodeNotFound, "x"), false},
		{"no answer of a member", fmt.Errorf("x"), false},
		{"no error", nil, false},
	} {
		if got := IsHeldBack(c.err); got != c.want {
			t.Errorf("%s: IsHeldBack = %v, want %v", c.name, got, c.want)
		}
	}
	if IsMemberMiss(marked) || IsMemberFailure(marked) || IsRuleRefusal(marked) {
		t.Error("the mark puts the refusal into one of the walk's lists")
	}
}
