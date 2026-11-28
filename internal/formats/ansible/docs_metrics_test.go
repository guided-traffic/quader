package ansible

import (
	"testing"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/observability"
)

// TestR_ANS_045_TheDocumentationFamiliesAreRegisteredOncePerRegistry: the format's binding, the management operations and the job take
// the same families of one registry, so a process that runs all of them registers them once (a second registration would panic); a read
// counts by operation and outcome, an error of another kind counts nothing, and a nil DocsMetrics counts nothing. Unit, microseconds.
func TestR_ANS_045_TheDocumentationFamiliesAreRegisteredOncePerRegistry(t *testing.T) {
	m := observability.NewMetrics("all")
	d := DocsMetricsOf(m)
	if DocsMetricsOf(m) != d {
		t.Fatal("a second call registered the families again")
	}
	f := New()
	f.Bind(formattest.NewHost(f, hostOptions()), &config.Config{}, m)
	d.Read(ReadDocsTree, nil)
	d.Read(ReadDocsEntry, errs.E(errs.NotFound, errs.CodeNotFound, "gone"))
	d.Read(ReadDocsFile, errs.E(errs.Forbidden, errs.CodeForbidden, "no"))
	d.Read(ReadDocsFile, errs.E(errs.Internal, errs.CodeInternal, "broken"))
	d.Fill("none")
	for _, c := range []struct {
		labels map[string]string
		want   float64
	}{
		{map[string]string{"operation": ReadDocsTree, "outcome": "ok"}, 1},
		{map[string]string{"operation": ReadDocsEntry, "outcome": "not_found"}, 1},
		{map[string]string{"operation": ReadDocsFile, "outcome": "denied"}, 1},
		{map[string]string{"operation": ReadDocsFile}, 1},
	} {
		if got := counted(t, m, metricDocsRead, c.labels); got != c.want {
			t.Errorf("%v = %v, want %v", c.labels, got, c.want)
		}
	}
	if got := counted(t, m, metricDocsFill, map[string]string{"outcome": "none"}); got != 1 {
		t.Errorf("fill none = %v", got)
	}
	var none *DocsMetrics
	none.Read(ReadDocsTree, nil)
	none.Fill("none")
	if DocsMetricsOf(nil) != nil {
		t.Error("a nil registry has families")
	}
}
