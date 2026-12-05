package nuget

import "testing"

// TestVersionLineIsTheFirstThreeNumbers: NuGet's version line is the first three numbers in one line, a missing one 0 and a fourth below
// the patch, a pre-release in its release's numbers, and a string that is no NuGet version in no line (storage.md R-STOR-038, ADR-331).
// Unit, milliseconds, no data.
func TestVersionLineIsTheFirstThreeNumbers(t *testing.T) {
	for v, want := range map[string][4]string{
		"1.2.3": {"1", "2", "3"}, "1.2.3.4": {"1", "2", "3"}, "1": {"1", "0", "0"}, "1.2": {"1", "2", "0"}, "01.002.03": {"1", "2", "3"},
		"2.0.0-beta.1": {"2", "0", "0"}, "1.0.0+meta": {"1", "0", "0"}, "1.2.3.4.5": {}, "latest": {}, "": {},
	} {
		major, minor, patch, line, ok := New().VersionLine(v)
		if got := [4]string{major, minor, patch, line}; got != want || ok != (want != [4]string{}) {
			t.Errorf("VersionLine(%q) = %q, %v; want %q", v, got, ok, want)
		}
	}
}
