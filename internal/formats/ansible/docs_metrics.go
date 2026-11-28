package ansible

import (
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/observability"
)

// The metric families of the documentation (R-ANS-045). No label holds the name of a repository or a collection: the outcomes are a closed
// set.
const (
	metricDocsGenerated = "quader_ansible_docs_generated_total"
	metricDocsFill      = "quader_ansible_docs_fill_total"
	metricDocsRead      = "quader_ansible_docs_read_total"
)

// The outcomes of a generation, of a fill and of a read.
const (
	docsCompleted = "completed"
	docsTruncated = "truncated"
	docsRefused   = "refused"
	fillAvailable = "available"
	fillNone      = "none"
	readOK        = "ok"
	readNotFound  = "not_found"
	readDenied    = "denied"
)

// The operations of quader_ansible_docs_read_total: the route and the three management operations (R-ANS-036).
const (
	ReadDocsBlob  = "docs_blob"
	ReadDocsTree  = "docs_tree"
	ReadDocsEntry = "docs_entry"
	ReadDocsFile  = "docs_file"
)

// DocsMetrics are the families of the documentation. They are registered once per metrics registry (DocsMetricsOf), so the format's
// route, the management operations and the job ansible-docs-fill of one process count into the same families, whatever roles it runs.
// Every method of a nil DocsMetrics counts nothing.
type DocsMetrics struct {
	generated, fill, read *prometheus.CounterVec
}

var docsFamilies = struct {
	sync.Mutex
	of map[*observability.Metrics]*DocsMetrics
}{of: map[*observability.Metrics]*DocsMetrics{}}

// DocsMetricsOf returns the documentation families of the registry m, registering them on the first call; nil for a nil m.
func DocsMetricsOf(m *observability.Metrics) *DocsMetrics {
	if m == nil {
		return nil
	}
	docsFamilies.Lock()
	defer docsFamilies.Unlock()
	if d, ok := docsFamilies.of[m]; ok {
		return d
	}
	d := &DocsMetrics{
		generated: m.NewCounterVec(metricDocsGenerated, "Documentations generated from the archive of a published collection by outcome: completed, truncated or refused (R-ANS-045).", "outcome"),
		fill:      m.NewCounterVec(metricDocsFill, "Documentations of a remote repository's versions kept from the upstream by outcome: available, none, upstream_error, too_large or invalid_document (R-ANS-045).", "outcome"),
		read:      m.NewCounterVec(metricDocsRead, "Reads of the documentation by operation (docs_blob, docs_tree, docs_entry, docs_file) and outcome: ok, not_found or denied (R-ANS-045).", "operation", "outcome"),
	}
	docsFamilies.of[m] = d
	return d
}

// Fill counts the outcome of the fill of a remote's documentation: available, none or the reason it is unavailable.
func (d *DocsMetrics) Fill(outcome string) {
	if d != nil {
		d.fill.WithLabelValues(outcome).Inc()
	}
}

// Read counts a read of the operation by the outcome of err: ok, not_found, or denied; an error of another kind counts nothing.
func (d *DocsMetrics) Read(operation string, err error) {
	if d == nil {
		return
	}
	outcome := readOK
	if err != nil {
		switch errs.KindOf(err) {
		case errs.NotFound:
			outcome = readNotFound
		case errs.Forbidden, errs.Unauthenticated:
			outcome = readDenied
		default:
			return
		}
	}
	d.read.WithLabelValues(operation, outcome).Inc()
}

type docsKey struct{}

func init() {
	registerBinder(func(r *replica, m *observability.Metrics) { r.ext[docsKey{}] = DocsMetricsOf(m) })
}

func (f *Format) docsMetricsOf(r *replica) *DocsMetrics {
	if r == nil {
		return nil
	}
	m, _ := r.ext[docsKey{}].(*DocsMetrics)
	return m
}

// countGenerated counts the generation of a publish.
func (f *Format) countGenerated(port any, truncated bool) {
	m := f.docsMetricsOf(f.replicaOfPort(port))
	if m == nil {
		return
	}
	if truncated {
		m.generated.WithLabelValues(docsTruncated).Inc()
		return
	}
	m.generated.WithLabelValues(docsCompleted).Inc()
}

// countFill counts the outcome of the fill of a remote's documentation.
func (f *Format) countFill(port any, outcome string) {
	f.docsMetricsOf(f.replicaOfPort(port)).Fill(outcome)
}

// countRead counts a read of the route by the outcome of its handler.
func (f *Format) countRead(h formats.Host, err error) {
	f.docsMetricsOf(f.replicaOf(h)).Read(ReadDocsBlob, err)
}
