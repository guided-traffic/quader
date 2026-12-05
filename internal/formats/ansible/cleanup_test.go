package ansible

import "testing"

// TestVersionLineIsTheSemVerNumbers: a collection's version line is SemVer's three numbers in one line, a pre-release in its release's
// numbers, and a string that is no semantic version in no line (storage.md R-STOR-038, ADR-331). Unit, milliseconds, no data.
func TestVersionLineIsTheSemVerNumbers(t *testing.T) {
	for v, want := range map[string][4]string{
		"1.2.3": {"1", "2", "3"}, "0.10.0": {"0", "10", "0"}, "2.0.0-beta.1": {"2", "0", "0"}, "1.0.0+build": {"1", "0", "0"},
		"01.2.3": {}, "1.2": {}, "v1.2.3": {}, "": {},
	} {
		major, minor, patch, line, ok := New().VersionLine(v)
		if got := [4]string{major, minor, patch, line}; got != want || ok != (want != [4]string{}) {
			t.Errorf("VersionLine(%q) = %q, %v; want %q", v, got, ok, want)
		}
	}
}
