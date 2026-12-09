package npm

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// repoValues returns the values of the label repo over every family of the registry.
func repoValues(t *testing.T, m *observability.Metrics) map[string]bool {
	t.Helper()
	fams, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, f := range fams {
		for _, s := range f.GetMetric() {
			for _, l := range s.GetLabel() {
				if l.GetName() == "repo" {
					out[l.GetValue()] = true
				}
			}
		}
	}
	return out
}

// counted is the sum of a counter family's series that carry every label of pairs (name, value, name, value, ...); 0 without one.
func counted(t *testing.T, m *observability.Metrics, family string, pairs ...string) float64 {
	t.Helper()
	fams, err := m.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	sum := 0.0
	for _, f := range fams {
		if f.GetName() != family {
			continue
		}
		for _, s := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range s.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			match := true
			for i := 0; i+1 < len(pairs); i += 2 {
				match = match && labels[pairs[i]] == pairs[i+1]
			}
			if match {
				sum += s.GetCounter().GetValue()
			}
		}
	}
	return sum
}

// boundMetrics binds f on h with the default configuration and a registry whose repository label admits repos (R-OPS-007).
func boundMetrics(t *testing.T, f *Format, h formats.Host, repos ...string) *observability.Metrics {
	t.Helper()
	m := observability.NewMetrics("web")
	labels := make([]observability.RepoLabel, 0, len(repos))
	for _, r := range repos {
		labels = append(labels, observability.RepoLabel{Name: r})
	}
	f.Bind(h, defaultConfig(t), m)
	m.Repos().UpdateRepositories(labels)
	return m
}

// R-OPS-007: the series of a repository that leaves the snapshot (deleted, or moved under another name) are deleted with
// its name; those of the repositories that stay remain.
func TestR_OPS_007_NPMSeriesLeaveWithTheRepository(t *testing.T) {
	m := observability.NewMetrics("web")
	mm := newMetrics(m)
	m.Repos().UpdateRepositories([]observability.RepoLabel{{Name: "p/old"}, {Name: "p/stay"}})
	for _, name := range []string{"p/old", "p/stay"} {
		mm.retryAcknowledged(name)
		mm.versionConflicts(name, 1)
		mm.removedVersions(name, 1)
		mm.staleDocument(name)
		mm.revalidation(name, "revalidated")
		mm.auditWithheld(name, map[string]int{withheldReasons()[0]: 1})
	}
	if got := repoValues(t, m); !got["p/old"] || !got["p/stay"] {
		t.Fatalf("the series before the move: %v", got)
	}
	m.Repos().UpdateRepositories([]observability.RepoLabel{{Name: "q/new"}, {Name: "p/stay"}})
	if got := repoValues(t, m); got["p/old"] || !got["p/stay"] {
		t.Errorf("the repo values after the repository left the snapshot: %v", got)
	}
}
