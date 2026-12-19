package composer

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// metricLeftOut counts the entries of upstream documents a remote left out (R-COMPOSER-015, H-4211, H-4220): the operator's view of
// what Composer cannot install through Quader.
const metricLeftOut = "quader_composer_remote_entries_left_out_total"

// metrics are the families the remote class exports. The label that R-OPS-007 calls repository is "repo", capped by the repository limit
// of the metrics section.
type metrics struct {
	repos *observability.CappedLabels
	left  *prometheus.CounterVec
}

// Bind binds the format to the Host a replica built and to the metrics registry of the replica (the composition root calls it once per
// Host, before the replica serves): the remote's counter is kept per data port, which a fill finds in its RemoteContext.
func (f *Format) Bind(h formats.Host, _ *config.Config, m *observability.Metrics) {
	if m == nil || h == nil {
		return
	}
	if d := h.FormatData(ID); d != nil {
		f.ports.Store(d, newMetrics(m))
	}
}

// newMetrics registers the remote's families on a replica's registry; their series leave with the repository (R-OPS-007).
func newMetrics(m *observability.Metrics) *metrics {
	met := &metrics{
		repos: m.Repos(),
		left: m.NewCounterVec(metricLeftOut,
			"Entries of upstream documents a Composer remote left out, by reason: name, version, stability, no_dist, dist_type, dist_url "+
				"(R-COMPOSER-015).", "repo", "reason"),
	}
	met.repos.DeleteOnForget(met.left)
	return met
}

// metricsOf finds the metrics bound for a data port; nil (no metric) for a port nobody bound, a unit test's.
func (f *Format) metricsOf(port any) *metrics {
	if port == nil {
		return nil
	}
	if m, ok := f.ports.Load(port); ok {
		return m.(*metrics) //nolint:forcetypeassert // only Bind stores, and it stores a *metrics
	}
	return nil
}

// leftOut counts a document's entries left out, by reason.
func (m *metrics) leftOut(repoKey string, byReason map[string]int) {
	if m == nil || len(byReason) == 0 {
		return
	}
	repo := m.repos.Value(metricLeftOut, repoKey)
	for reason, n := range byReason {
		m.left.WithLabelValues(repo, reason).Add(float64(n))
	}
}
