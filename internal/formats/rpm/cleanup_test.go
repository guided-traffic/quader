package rpm

import "testing"

// TestR_STOR_038_AnRPMVersionLineIsTheNumbersOfItsVersionInItsEpoch (R-RPM-028, Q-RPM-82): the leading numbers of the version, the
// release left out, an epoch a line of its own; a version that starts with no number has no line.
func TestR_STOR_038_AnRPMVersionLineIsTheNumbersOfItsVersionInItsEpoch(t *testing.T) {
	f := &Format{}
	for _, c := range []struct {
		in                        string
		major, minor, patch, line string
		ok                        bool
	}{
		{"5.14.0-503.el9", "5", "14", "0", "", true},
		{"5.14.0-611.54.6.el9_7", "5", "14", "0", "", true},
		{"1.02.3.4-1", "1", "2", "3", "", true},
		{"2:1.0-1", "1", "0", "0", "2", true},
		{"0:1.0-1", "1", "0", "0", "", true},
		{"20240315-1", "20240315", "0", "0", "", true},
		{"3.0.7a-2", "3", "0", "7", "", true},
		{"git20240315-1", "", "", "", "", false},
		{"", "", "", "", "", false},
	} {
		major, minor, patch, line, ok := f.VersionLine(c.in)
		if major != c.major || minor != c.minor || patch != c.patch || line != c.line || ok != c.ok {
			t.Errorf("VersionLine(%q) = %s %s %s %q %v", c.in, major, minor, patch, line, ok)
		}
	}
}
