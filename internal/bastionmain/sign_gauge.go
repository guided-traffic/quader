package bastionmain

import (
	"context"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/observability"
)

// MetricSignOpen is the gauge of the open signs (R-BAS-9350, R-OPS-008), 1 while one is open. Every replica reads it from PostgreSQL, so
// every one says the same. Its reason is the rule.
const MetricSignOpen = "quader_bastion_sign_open"

// GaugeSource is the source of the gauge for observability.DBGauges: one statement per evaluation. A closed sign has no series.
func (s *Signs) GaugeSource() observability.GaugeSource {
	desc := prometheus.NewDesc(MetricSignOpen,
		"1 while a sign on the Bastion's registration is open: it did what no healthy Bastion does (certain), behaves unusually (likely), or an attack passes through it (through) (R-BAS-9350).",
		[]string{"bastion", "reason", "kind"}, nil)
	return observability.GaugeSource{
		Name: "bastion-signs", Descs: []*prometheus.Desc{desc},
		Collect: func(ctx context.Context) ([]prometheus.Metric, error) {
			var rows []q.BastionSignListRow
			err := s.db.Read(ctx, func(tx q.DBTX) (err error) {
				rows, err = q.New(tx).BastionSignList(ctx, "")
				return err
			})
			if err != nil {
				return nil, err
			}
			out := make([]prometheus.Metric, 0, len(rows))
			for _, r := range rows {
				out = append(out, prometheus.MustNewConstMetric(desc, prometheus.GaugeValue, 1, r.Name, r.Rule, r.Kind))
			}
			return out, nil
		},
	}
}
