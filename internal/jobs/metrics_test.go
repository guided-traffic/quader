package jobs

import (
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// The chart's alerts read the outcomes succeeded, failed and reaped of a kind with increase(); a series that appears with its first
// count reads no increase, so they are exported at 0 before the first attempt ends.
func TestR_VULN_024_TheOutcomesTheAlertsReadAreExportedAtZero(t *testing.T) {
	reg := prometheus.NewRegistry()
	m, err := newMetrics(reg)
	if err != nil {
		t.Fatal(err)
	}
	m.exportOutcomes("vuln-evaluate")
	fams, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, f := range fams {
		if f.GetName() != "quader_jobs_completed_total" {
			continue
		}
		for _, s := range f.GetMetric() {
			labels := map[string]string{}
			for _, l := range s.GetLabel() {
				labels[l.GetName()] = l.GetValue()
			}
			if labels["kind"] == "vuln-evaluate" {
				got[labels["outcome"]] = s.GetCounter().GetValue()
			}
		}
	}
	for _, o := range []string{OutcomeSucceeded, OutcomeFailed, OutcomeReaped} {
		if v, ok := got[o]; !ok || v != 0 {
			t.Errorf("outcome %s: exported %v, value %v; want it exported at 0", o, ok, v)
		}
	}
	if len(got) != 3 {
		t.Errorf("outcomes %v, want only succeeded, failed and reaped", got)
	}
}
