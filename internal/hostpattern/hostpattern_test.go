package hostpattern

import (
	"strings"
	"testing"
)

// TestR_REPO_034_AHostPatternIsCheckedByOneRule: the patterns of a remote's extraHosts and of a client certificate's hosts are refused
// by the same rule (R-REPO-024, R-REPO-034). Microseconds, a dozen short strings.
func TestR_REPO_034_AHostPatternIsCheckedByOneRule(t *testing.T) {
	for raw, ok := range map[string]bool{
		"registry.example":        true,
		" *.Partner.Example ":     true,
		"mirror-?.corp_x.example": true,
		"10.0.0.7":                true,
		"":                        false,
		"registry.example:443":    false,
		"registry.example/v2":     false,
		"[::1]":                   false,
		"a b.example":             false,
		"*.ünicode.example":       false,
		"\\":                      false,
	} {
		p := Normalize(raw)
		if got := Check(p) == ""; got != ok {
			t.Errorf("Check(%q) valid = %v, want %v (%s)", p, got, ok, Check(p))
		}
	}
	if long := strings.Repeat("a", 254); Check(long) == "" || Check(long[:253]) != "" {
		t.Error("the bound of 253 characters does not hold")
	}
}
