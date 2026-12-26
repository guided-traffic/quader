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

// TestR_REPO_024_ACredentialsPatternStaysBelowOneDomain: a pattern whose hosts receive a credential is one host, or a wildcard in front
// of a domain of two labels at least.
func TestR_REPO_024_ACredentialsPatternStaysBelowOneDomain(t *testing.T) {
	for p, ok := range map[string]bool{
		"registry.example.com":   true,
		"registry":               true,
		"10.0.0.7":               true,
		"*.example.com":          true,
		"registry-?.example.com": true,
		"*.svc.cluster.local":    true,
		"*.co.uk":                true,
		"*":                      false,
		"*.com":                  false,
		"*.corp":                 false,
		"*example.com":           false,
		"registry.example.*":     false,
		"*.example.com.":         false,
		"*..com":                 false,
		"10.0.0.*":               false,
		"10.*.0.1":               false,
	} {
		if got := Confined(p); got != ok {
			t.Errorf("Confined(%q) = %v, want %v", p, got, ok)
		}
	}
}

// TestR_ARCH_035_APatternMatchesANameOfACertificate: without regard to case and a last dot; the name is text, so a wildcard in it stands
// for nothing.
func TestR_ARCH_035_APatternMatchesANameOfACertificate(t *testing.T) {
	for _, c := range []struct {
		pattern, name string
		want          bool
	}{
		{"*.hosts.example", "Web-1.Hosts.Example.", true},
		{"*.hosts.example", "a.b.hosts.example", true},
		{"web-?.hosts.example", "web-1.hosts.example", true},
		{"web-?.hosts.example", "web-10.hosts.example", false},
		{"web-1.hosts.example", "*.hosts.example", false},
		{"*.hosts.example", "hosts.example", false},
		{"*.hosts.example", "web.hosts.example.org", false},
		{"*", "", true},
	} {
		if got := Match(c.pattern, c.name); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.name, got, c.want)
		}
	}
}
