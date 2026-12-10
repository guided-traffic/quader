package terraform

import "testing"

// TestR_STOR_038_TheVersionLineOfAModule: a version's line is its three numbers, a pre-release in the numbers of its release, and a string
// that is no version has none (storage.md R-STOR-038, ADR-331).
func TestR_STOR_038_TheVersionLineOfAModule(t *testing.T) {
	for _, c := range []struct {
		in                  string
		major, minor, patch string
		ok                  bool
	}{
		{"1.2.3", "1", "2", "3", true},
		{"10.0.0-rc.1", "10", "0", "0", true},
		{"v1.2.3", "", "", "", false},
		{"1.2", "", "", "", false},
	} {
		major, minor, patch, line, ok := Format{}.VersionLine(c.in)
		if ok != c.ok || major != c.major || minor != c.minor || patch != c.patch || line != "" {
			t.Errorf("VersionLine(%q) = %q %q %q %q %v", c.in, major, minor, patch, line, ok)
		}
	}
}
