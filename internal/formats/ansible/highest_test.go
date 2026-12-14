package ansible

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
)

// TestR_ANS_017_TheHighestVersionIsTheHighestReleaseAPreReleaseOnlyWithoutOne: the highest_version a remote's collection document names
// from the delivered or held versions (highestOf) and the comparison of a held version with the upstream's (higher) take a release over
// every pre-release, and a pre-release only where no release is listed (Q-ANS-158). A string that is no version never wins.
func TestR_ANS_017_TheHighestVersionIsTheHighestReleaseAPreReleaseOnlyWithoutOne(t *testing.T) {
	list := func(vs ...string) []galaxydoc.VersionEntry {
		out := make([]galaxydoc.VersionEntry, len(vs))
		for i, v := range vs {
			out[i] = galaxydoc.VersionEntry{Version: v}
		}
		return out
	}
	for _, c := range []struct {
		entries []string
		want    string
	}{
		{[]string{"1.2.0", "2.0.0-rc.1", "1.10.0"}, "1.10.0"},
		{[]string{"2.0.0-beta.1", "2.0.0-rc.1"}, "2.0.0-rc.1"},
		{[]string{"not-a-version", "0.1.0-alpha"}, "0.1.0-alpha"},
		{nil, ""},
	} {
		if got := highestOf(list(c.entries...)); got != c.want {
			t.Errorf("highestOf(%v) = %q, want %q", c.entries, got, c.want)
		}
	}
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"1.9.0", "2.0.0-rc.1", true},
		{"2.0.0-rc.1", "1.9.0", false},
		{"2.0.0-rc.2", "2.0.0-rc.1", true},
		{"1.10.0", "1.9.0", true},
		{"1.0.0", "garbage", true},
		{"garbage", "1.0.0", false},
	} {
		if got := higher(c.a, c.b); got != c.want {
			t.Errorf("higher(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}
