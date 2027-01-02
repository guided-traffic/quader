package jobs

import (
	"errors"

	"github.com/prometheus/client_golang/prometheus"
)

// Outcomes of an attempt, the values of the outcome label of
// quader_jobs_completed_total (R-OPS-008).
const (
	OutcomeSucceeded = "succeeded"
	OutcomeFailed    = "failed"
	OutcomeRetried   = "retried"
	// OutcomeWaited is an attempt that failed for the installation's reason and not the job's: it counts for nothing and the job waits
	// (KindSpec.Waits).
	OutcomeWaited    = "waited"
	OutcomeCancelled = "cancelled"
	OutcomeReleased  = "released"
	OutcomeLost      = "lost"
	OutcomeReaped    = "reaped"
)

type metrics struct {
	completed *prometheus.CounterVec
	claimed   *prometheus.CounterVec
	running   *prometheus.GaugeVec
	duration  *prometheus.HistogramVec
	claimErrs prometheus.Counter
	// slots and busy are the worker slots in force and those that hold a job, by queue (R-OPS-008, Q-OPS-507).
	slots *prometheus.GaugeVec
	busy  *prometheus.GaugeVec
}

func newMetrics(reg prometheus.Registerer) (*metrics, error) {
	m := &metrics{
		completed: prometheus.NewCounterVec(prometheus.CounterOpts{Name: "quader_jobs_completed_total", Help: "Job attempts that ended, by kind and outcome (succeeded, failed, retried, waited, cancelled, released, lost, reaped)."}, []string{"kind", "outcome"}),
		claimed:   prometheus.NewCounterVec(prometheus.CounterOpts{Name: "quader_jobs_claimed_total", Help: "Jobs claimed by this replica, by kind."}, []string{"kind"}),
		running:   prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_jobs_running", Help: "Jobs running on this replica, by kind."}, []string{"kind"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "quader_jobs_duration_seconds", Help: "Duration of a job attempt by kind.",
			Buckets: []float64{0.01, 0.1, 1, 10, 60, 600, 3600},
		}, []string{"kind"}),
		claimErrs: prometheus.NewCounter(prometheus.CounterOpts{Name: "quader_jobs_claim_errors_total", Help: "Claim attempts that failed."}),
		slots:     prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_jobs_slots", Help: "Worker slots of this replica by queue: of a long queue the number the instance administrator chose, at most the replica's maximum."}, []string{"queue"}),
		busy:      prometheus.NewGaugeVec(prometheus.GaugeOpts{Name: "quader_jobs_slots_busy", Help: "Worker slots of this replica that hold a running job, by queue."}, []string{"queue"}),
	}
	if reg == nil {
		return m, nil
	}
	for _, c := range []prometheus.Collector{m.completed, m.claimed, m.running, m.duration, m.claimErrs, m.slots, m.busy} {
		if err := reg.Register(c); err != nil {
			var are prometheus.AlreadyRegisteredError
			if errors.As(err, &are) {
				return nil, errors.New("jobs: metrics are already registered on this registerer")
			}
			return nil, err
		}
	}
	return m, nil
}

// exportOutcomes exports the outcomes the chart's alerts read for a kind at 0 before the first attempt ends: increase() over a
// series that appears with its first count reads no increase, so the first failure of a process would stay silent (R-VULN-024).
func (m *metrics) exportOutcomes(kind string) {
	for _, o := range []string{OutcomeSucceeded, OutcomeFailed, OutcomeReaped} {
		m.completed.WithLabelValues(kind, o)
	}
}

// setSlots and setBusy export the slots in force of a queue and those that hold a job; a worker without metrics exports none.
func (m *metrics) setSlots(queue string, n int) {
	if m != nil {
		m.slots.WithLabelValues(queue).Set(float64(n))
	}
}

func (m *metrics) setBusy(queue string, n int) {
	if m != nil {
		m.busy.WithLabelValues(queue).Set(float64(n))
	}
}
