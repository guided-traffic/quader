package deb

import (
	"slices"
	"strings"
	"testing"
)

// The levels Read the index takes (formats/debian.md R-DEB-036, remote-curation.md Q-CUR-270): a suite, its component, a component's
// architecture, each part by the archive's naming; the subject is the path as the levels API spells it and reads back to the same
// path. Unit tier, microseconds, no data.
func TestR_DEB_036_ReadTheIndexTakesASuiteAComponentOrAnArchitecture(t *testing.T) {
	a := remoteAdapter{}
	for _, c := range []struct {
		path    []string
		subject string
	}{
		{[]string{"trixie"}, "trixie"},
		{[]string{"trixie", "main"}, "trixie/main"},
		{[]string{"noble-updates", "universe", "amd64"}, "noble-updates/universe/amd64"},
		{[]string{"bookworm-security", "updates/main"}, "bookworm-security/updates%2Fmain"},
	} {
		s, ok := a.IndexLevel(c.path)
		if !ok || s != c.subject {
			t.Fatalf("IndexLevel(%q) = %q %v, want %q", c.path, s, ok, c.subject)
		}
		if back, ok := levelOfSubject(s); !ok || !slices.Equal(back, c.path) {
			t.Fatalf("the subject %q reads back as %q %v", s, back, ok)
		}
	}
	for _, p := range [][]string{
		nil,
		{""},
		{"trixie", "main", "amd64", "extra"},
		{"../etc"},
		{"trixie", "main", "AMD64"},
		{"trixie", "-main"},
		{strings.Repeat("a", maxLevelPart+1)},
	} {
		if s, ok := a.IndexLevel(p); ok {
			t.Fatalf("IndexLevel(%q) = %q, want refused", p, s)
		}
	}
	if _, ok := levelOfSubject("trixie/main%2"); ok {
		t.Fatal("a subject that does not unescape reads as a level")
	}
}
