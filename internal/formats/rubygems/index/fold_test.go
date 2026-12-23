package index

import (
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/test/cputime"
)

// TestR_GEMS_020_TheLinesOfAGemAddUpAsAClientAddsThem: an entry adds its version, "-" takes it out, one added again moves to the end, a platform
// is a version's own, and the last line's MD5 stands.
func TestR_GEMS_020_TheLinesOfAGemAddUpAsAClientAddsThem(t *testing.T) {
	for _, c := range []struct {
		name, want string
		lines      []string
	}{
		{"nothing", " ", nil},
		{"added", "1.0,2.0 b", []string{"g 1.0 a", "g 2.0 b"}},
		{"removed", "2.0 a", []string{"g 1.0,2.0,-1.0 a"}},
		{"removed before it is there", "1.0 a", []string{"g -1.0,1.0 a"}},
		{"added again", "2.0,1.0 a", []string{"g 1.0,2.0,1.0 a"}},
		{"removed and added again", "2.0,1.0 c", []string{"g 1.0,2.0 a", "g -1.0 b", "g 1.0 c"}},
		{"a platform apart", "1.0,1.0-x86-linux a", []string{"g 1.0,1.0-java,1.0-x86-linux,-1.0-java a"}},
		{"all removed", " b", []string{"g 1.0 a", "g -1.0 b"}},
		{"no MD5 on the last line", "1.0,2.0 ", []string{"g 1.0 a", "g 2.0"}},
	} {
		var lines []VersionsLine
		for _, l := range c.lines {
			p, err := ParseVersionsLine(l)
			if err != nil {
				t.Fatal(err)
			}
			lines = append(lines, p)
		}
		g := Fold("g", lines)
		if got := JoinEntries(g.Versions) + " " + g.MD5; got != c.want || g.Name != "g" {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestR_GEMS_020_TheLinesOfAGemAddUpInLinearTime: a gem's versions are the upstream's to choose. Until this held, each entry was compared with all
// before it (SR-045): 16,000 took 0.4 s, 64,000 7.6 s. The test compares 2,000 with 16,000, each added, half of them removed.
func TestR_GEMS_020_TheLinesOfAGemAddUpInLinearTime(t *testing.T) {
	lines := func(n int) []VersionsLine {
		added, removed := VersionsLine{Name: "g"}, VersionsLine{Name: "g"}
		for i := range n {
			e := Entry{Version: strconv.Itoa(i)}
			added.Versions = append(added.Versions, e)
			if e.Removed = true; i%2 == 0 {
				removed.Versions = append(removed.Versions, e)
			}
		}
		return []VersionsLine{added, removed}
	}
	small, big := lines(16_000/cputime.GrowthFactor), lines(16_000)
	cputime.Linear(t, "the entries of a gem", func() { Fold("g", small) }, func() { Fold("g", big) })
}
