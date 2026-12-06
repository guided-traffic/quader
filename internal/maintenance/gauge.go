package maintenance

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/observability"
)

// MetricPausedSince is the gauge of the deletion pause (ha-and-helm.md R-HA-025, R-HA-045 QuaderDeletionsPaused).
const MetricPausedSince = "quader_deletions_paused_since_timestamp_seconds"

// GaugeSource is the deletion pause as a gauge read from PostgreSQL by every web and worker replica, once per
// metrics.db_gauge_interval (Q-OPS-18): the time the pause was set, in seconds since the epoch, while it is set, and no series while it
// is not. A pause whose stored time is not RFC 3339 (one written by hand) reports 0, so the alert of a day's pause fires at once rather
// than never.
func GaugeSource(state func(context.Context) (Pause, error)) observability.GaugeSource {
	desc := prometheus.NewDesc(MetricPausedSince,
		"When the deletion pause was set (R-HA-025), in seconds since the epoch; no series while deletions run.", nil, nil)
	return observability.GaugeSource{
		Name: "deletions-paused", Descs: []*prometheus.Desc{desc},
		Collect: func(ctx context.Context) ([]prometheus.Metric, error) {
			p, err := state(ctx)
			if err != nil || !p.Set {
				return nil, err
			}
			var at float64
			if t := p.Since(); !t.IsZero() {
				at = float64(t.UnixNano()) / 1e9
			}
			return []prometheus.Metric{prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, at)}, nil
		},
	}
}
