package upload

import (
	"errors"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics are the series of the upload's check (R-SIG-083), in the replica that serves the upload: the checks by format and result
// (valid, the reason that refused the upload, or failed for a check that could not run) and their duration by format. No alert: a
// refused upload fails its own CI job, which shows it. A nil *Metrics records nothing.
type Metrics struct {
	checks   *prometheus.CounterVec
	duration *prometheus.HistogramVec
}

// NewMetrics registers the two families on reg; a registry that holds them already hands them back.
func NewMetrics(reg prometheus.Registerer) (*Metrics, error) {
	checks := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "quader_signatures_upload_checks_total",
		Help: "Checks of an upload's attestations while the upload waits (R-SIG-081), by format and result: valid, the reason that refused the upload, or failed.",
	}, []string{"format", "result"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "quader_signatures_upload_check_duration_seconds",
		Help:    "Duration of the check of an upload's attestations, all of them together, by format.",
		Buckets: []float64{0.001, 0.005, 0.01, 0.05, 0.1, 0.5, 1, 2.5, 5},
	}, []string{"format"})
	var err error
	if checks, err = register(reg, checks); err != nil {
		return nil, err
	}
	if duration, err = register(reg, duration); err != nil {
		return nil, err
	}
	return &Metrics{checks: checks, duration: duration}, nil
}

// register registers c, or answers the collector reg already holds under its name.
func register[C prometheus.Collector](reg prometheus.Registerer, c C) (C, error) {
	if err := reg.Register(c); err != nil {
		var are prometheus.AlreadyRegisteredError
		if errors.As(err, &are) {
			if existing, ok := are.ExistingCollector.(C); ok {
				return existing, nil
			}
		}
		return c, err
	}
	return c, nil
}

func (m *Metrics) observe(format, result string, d time.Duration) {
	if m == nil {
		return
	}
	m.checks.WithLabelValues(format, result).Inc()
	m.duration.WithLabelValues(format).Observe(d.Seconds())
}
