package quota

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/observability"
)

// MetricUsedRatio is the capacity guard's gauge (R-STOR-029, operations-and-observability.md R-OPS-008): the live blobs' plain bytes
// over the stated capacity. Every replica with the main pool reads it in the background (observability.DBGauges) against its own
// configuration's capacity; a replica whose configuration states none exports no series.
const MetricUsedRatio = "quader_storage_quota_used_ratio"

// GaugeSource is the source of the gauge for observability.DBGauges: two primary-key reads and the unfolded deltas per evaluation.
func GaugeSource(svc func() *Service) observability.GaugeSource {
	desc := prometheus.NewDesc(MetricUsedRatio,
		"The stored bytes over the smallest capacity a connection without drain states (R-STOR-029); the warning and the refusal level are percent of it.",
		nil, nil)
	return observability.GaugeSource{
		Name: "storage-capacity", Descs: []*prometheus.Desc{desc},
		Collect: func(ctx context.Context) ([]prometheus.Metric, error) {
			s := svc()
			if s == nil || s.o.DB == nil || s.o.CapacityBytes <= 0 {
				return nil, nil
			}
			c, err := s.Capacity(ctx)
			if err != nil {
				return nil, err
			}
			return []prometheus.Metric{
				prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, float64(c.Used)/float64(c.Bytes)),
			}, nil
		},
	}
}
