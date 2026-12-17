package cargo

import (
	"strings"
	"testing"
)

// TestR_CARGO_024_AnAdvisoryMeetsACrateByItsCanonicalNameAndSemVerOrder: OSV's crates.io names a crate as crates.io spells it and the
// scanning meets the canonical name; an advisory's versions are SemVer versions compared by R-CARGO-005's order.
func TestR_CARGO_024_AnAdvisoryMeetsACrateByItsCanonicalNameAndSemVerOrder(t *testing.T) {
	f := &Format{}
	if f.Ecosystem() != "crates.io" {
		t.Errorf("Ecosystem = %q", f.Ecosystem())
	}
	for in, want := range map[string]string{"Tokio-Tar": "tokio_tar", "time": "time", "serde_json": "serde_json"} {
		if got, ok := f.AdvisoryName(in); !ok || got != want {
			t.Errorf("AdvisoryName(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "1time", "acme/core", strings.Repeat("a", 65)} {
		if got, ok := f.AdvisoryName(in); ok {
			t.Errorf("AdvisoryName(%q) = %q, want refused", in, got)
		}
	}
	if got, ok := f.AdvisoryVersion("0.1.43"); !ok || got != "0.1.43" {
		t.Errorf("AdvisoryVersion(0.1.43) = %q, %v", got, ok)
	}
	for _, in := range []string{"0.1", "v1.0.0", "1.0.0.0"} {
		if got, ok := f.AdvisoryVersion(in); ok {
			t.Errorf("AdvisoryVersion(%q) = %q, want refused", in, got)
		}
	}
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.1.43", "0.2.23", -1},
		{"1.0.0-rc.1", "1.0.0", -1},
		{"1.0.0-alpha.2", "1.0.0-alpha.10", -1},
		{"1.0.1+build.5", "1.0.1", 0},
		{"2.0.0", "1.99.99", 1},
	} {
		if got, err := f.CompareVersions(c.a, c.b); err != nil || got != c.want {
			t.Errorf("CompareVersions(%s, %s) = %d, %v; want %d", c.a, c.b, got, err, c.want)
		}
	}
	if _, err := f.CompareVersions("1.0", "1.0.0"); err == nil {
		t.Error("CompareVersions accepted a version that is no SemVer version")
	}
}
