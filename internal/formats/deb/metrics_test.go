package deb

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/observability"
)

// The counters of the remote class name a repository as every family does (R-OPS-007): past metrics.label_limits.repository its name is
// _other. Unit tier, two names.
func TestR_OPS_007_TheCountersOfADebianRemoteKeepTheLimitOfRepositoryNames(t *testing.T) {
	m := observability.NewMetrics("web", observability.WithMetricsConfig(config.Metrics{
		Enabled: true, LabelLimits: config.MetricsLabelLimits{Repository: 1},
	}))
	m.Repos().UpdateRepositories([]observability.RepoLabel{
		{Name: "os/debian", Project: "os", Key: "debian"}, {Name: "os/ubuntu", Project: "os", Key: "ubuntu"},
	})
	met := newMetrics(m)
	for _, repo := range []string{"os/debian", "os/ubuntu"} {
		met.rollback(repo)
		met.signatureFailed(repo, "unknown_key")
		met.unverifiedFill(repo)
	}
	for _, repo := range []string{"os/debian", observability.OtherLabel} {
		for family, got := range map[string]float64{
			metricRollbacks:         count(t, met.rollbacks.WithLabelValues(repo)),
			metricSignatureFailures: count(t, met.sigFailures.WithLabelValues(repo, "unknown_key")),
			metricUnverifiedFills:   count(t, met.unverified.WithLabelValues(repo)),
		} {
			if got != 1 {
				t.Errorf("%s of %s = %v, want 1", family, repo, got)
			}
		}
	}
}

func count(t *testing.T, c prometheus.Counter) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}
