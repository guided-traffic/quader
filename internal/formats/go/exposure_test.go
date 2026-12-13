package gomod

import (
	"strings"
	"testing"
)

// TestR_GO_021_TheRangeGrammarIsGosComparisonsJoinedBySpaces: a range is comparators with canonical versions joined by single spaces, at
// most 256 bytes; a version without its v, two spaces, a space after the operator and 257 bytes are refused, and a range admits a version
// that satisfies every comparator (R-GO-021, Q-GO-20). Strings; microseconds.
func TestR_GO_021_TheRangeGrammarIsGosComparisonsJoinedBySpaces(t *testing.T) {
	x := exposure{}
	for expr, ok := range map[string]bool{
		">=v1.2.0 <v2.0.0": true, ">=1.2.0": false, ">=v1.2.0  <v2.0.0": false, ">= v1.2.0": false, " >=v1.2.0": false,
		"<=v0.0.0-20261213101500-0123456789ab": true, "=v3.1.0+incompatible": true, ">=v1.2.0+build": false, "^v1.2.0": false,
		">=v1.2.0 <<v2.0.0": false, "": false,
	} {
		if err := x.ValidateRange(expr); (err == nil) != ok {
			t.Errorf("ValidateRange(%q) = %v, want ok %v", expr, err, ok)
		}
	}
	// A term of 8 bytes and 31 more of a space and 7 bytes: 256 bytes; one byte more is refused.
	at256 := ">=v1.2.0" + strings.Repeat(" <v9.9.9", 31)
	if len(at256) != 256 || x.ValidateRange(at256) != nil || x.ValidateRange(at256+"0") == nil {
		t.Errorf("the bound of 256 bytes: %d bytes, %v", len(at256), x.ValidateRange(at256))
	}
	for v, in := range map[string]bool{"v1.2.0": true, "v1.9.9": true, "v2.0.0": false, "v1.1.9": false, "v2.0.0-rc.1": true, "1.5.0": false} {
		if got := x.InRange(v, ">=v1.2.0 <v2.0.0"); got != in {
			t.Errorf("InRange(%q) = %v, want %v", v, got, in)
		}
	}
	if x.InRange("v1.5.0", ">=1.2.0") {
		t.Error("a range that does not parse admits a version")
	}
}
