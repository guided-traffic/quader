package composer

import (
	"testing"

	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_OPS_007_ComposerSeriesLeaveWithTheRepository: the remote's left-out series of a repository that leaves the snapshot (deleted, or
// moved under another name) are deleted with its name; those of a repository that stays remain. Unit, about 1 ms.
func TestR_OPS_007_ComposerSeriesLeaveWithTheRepository(t *testing.T) {
	m := observability.NewMetrics("web")
	met := newMetrics(m)
	m.Repos().UpdateRepositories([]observability.RepoLabel{{Name: "p/old"}, {Name: "p/stay"}})
	for _, name := range []string{"p/old", "p/stay"} {
		met.leftOut(name, map[string]int{leftNoDist: 2, leftDistType: 1})
	}
	seen := func() map[string]int {
		fams, err := m.Registry().Gather()
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]int{}
		for _, f := range fams {
			if f.GetName() != metricLeftOut {
				continue
			}
			for _, s := range f.GetMetric() {
				for _, l := range s.GetLabel() {
					if l.GetName() == "repo" {
						out[l.GetValue()]++
					}
				}
			}
		}
		return out
	}
	if got := seen(); got["p/old"] != 2 || got["p/stay"] != 2 {
		t.Fatalf("the series before the move: %v", got)
	}
	m.Repos().UpdateRepositories([]observability.RepoLabel{{Name: "q/new"}, {Name: "p/stay"}})
	if got := seen(); got["p/old"] != 0 || got["p/stay"] != 2 {
		t.Errorf("the series after the repository left the snapshot: %v", got)
	}
}
