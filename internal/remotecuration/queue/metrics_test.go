package queue

import (
	"context"
	"maps"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
)

// The gauge quader_remote_delivery_requests_open (remote-curation.md R-CUR-019, Q-CUR-271): the dispatch task sets it from the open
// entries of the delivery requests by repository (DeliveryRequestsOpenCounts through Maintenance.OpenRequests), names each repository
// by its qualified name and drops a repository that has none any more. Unit tier, milliseconds, no data.
func TestR_CUR_019_TheOpenRequestsGaugeReadsTheOpenEntriesAtTheDispatch(t *testing.T) {
	f := newFixture(t, Settings{PerRepository: 1, MaxWaiting: 10, MaxAttempts: 1})
	reg := prometheus.NewRegistry()
	names := map[int64]string{1: "web/apt-remote", 2: "web/npm-remote"}
	m, err := NewMetrics(reg, nil, func(id int64) string { return names[id] })
	if err != nil {
		t.Fatal(err)
	}
	f.svc.o.Metrics = m
	dispatch := func(open []GaugeRow) map[string]float64 {
		t.Helper()
		f.store.openRequests = open
		if _, err := f.svc.Dispatch(context.Background(), nil); err != nil {
			t.Fatal(err)
		}
		return openSeries(t, reg)
	}
	got := dispatch([]GaugeRow{{RepoID: 1, State: "open", N: 3}, {RepoID: 2, State: "open", N: 1}, {RepoID: 9, State: "open", N: 5}})
	if want := map[string]float64{"web/apt-remote": 3, "web/npm-remote": 1}; !maps.Equal(got, want) {
		t.Fatalf("%s = %v, want %v: a repository the snapshot does not hold has no series", MetricRequestsOpen, got, want)
	}
	// The next dispatch reads again: the repository whose entries all ended leaves the gauge.
	if got, want := dispatch([]GaugeRow{{RepoID: 2, State: "open", N: 4}}), map[string]float64{"web/npm-remote": 4}; !maps.Equal(got, want) {
		t.Fatalf("%s after the entries of web/apt-remote ended = %v, want %v", MetricRequestsOpen, got, want)
	}
}

// openSeries are the series of the gauge by their label repo.
func openSeries(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	mfs, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]float64{}
	for _, mf := range mfs {
		if mf.GetName() != MetricRequestsOpen {
			continue
		}
		for _, mt := range mf.GetMetric() {
			for _, l := range mt.GetLabel() {
				if l.GetName() == "repo" {
					out[l.GetValue()] = mt.GetGauge().GetValue()
				}
			}
		}
	}
	return out
}
