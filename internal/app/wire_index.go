package app

import (
	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexbuild"
)

// indexMetrics are the metrics every format that builds its index shares (R-REPO-081), registered once on the replica's registry and
// labelled with the format, the class of the repository (local, virtual) and the outcome of a build (indexbuild.Outcome*).
type indexMetrics struct {
	builds         *prometheus.CounterVec
	seconds, delay *prometheus.HistogramVec
}

// The buckets of the build metrics: a build takes from milliseconds to a minute, and the delay is the index delay (1 s to 60 s) plus a
// build.
func indexBuildBuckets() []float64 {
	return []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30, 60}
}

func indexDelayBuckets() []float64 { return []float64{0.5, 1, 2, 3, 4, 5, 7, 10, 15, 30, 60, 120} }

// indexObserver is the observer of one format's index builds over the shared metrics: the format's builder gives the class and the
// outcome, the observer adds the format.
func (a *App) indexObserver(format formats.ID) indexObserver {
	a.indexMxOnce.Do(func() {
		m := a.tele.metrics
		a.indexMx = indexMetrics{
			builds: m.NewCounterVec("quader_index_builds_total", "Builds of an index unit (a Debian suite, an RPM root) by format, class and outcome (R-REPO-081).",
				"format", "class", "outcome"),
			seconds: m.NewHistogramVec("quader_index_build_seconds", "Duration of the build of an index unit that did not end unchanged (R-REPO-081).",
				indexBuildBuckets(), "format", "class"),
			delay: m.NewHistogramVec("quader_index_delay_seconds", "From the first change a published generation of an index unit covers to its commit (R-REPO-081).",
				indexDelayBuckets(), "format", "class"),
		}
	})
	return indexObserver{m: a.indexMx, format: string(format)}
}

// indexObserver implements the Observer of a format's builder (indexjob.Observer).
type indexObserver struct {
	m      indexMetrics
	format string
}

func (o indexObserver) Build(class, outcome string, seconds float64) {
	o.m.builds.WithLabelValues(o.format, class, outcome).Inc()
	if outcome != indexbuild.OutcomeUnchanged {
		o.m.seconds.WithLabelValues(o.format, class).Observe(seconds)
	}
}

func (o indexObserver) Delay(class string, seconds float64) {
	o.m.delay.WithLabelValues(o.format, class).Observe(seconds)
}
