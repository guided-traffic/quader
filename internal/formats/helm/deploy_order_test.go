package helm

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_HELM_011_ADeployIsDecidedBeforeItsBodyIsKept (Q-HELM-80): a deploy whose path names a chart the caller may not write is refused with
// nothing of the body kept, an archive and a provenance file alike; an allowed one asks for one coordinate only, before the body and after
// it; a path that names no chart is read, and answers where the archive belongs. Unit, a chart of under 1 KB, milliseconds.
func TestR_HELM_011_ADeployIsDecidedBeforeItsBodyIsKept(t *testing.T) {
	data := chartOf("nginx", "1.0.0+a", "x")
	at := ArchivePath("nginx", "1.0.0+a")
	deploy := func(h *formattest.Host, p string, body []byte) error {
		rq, err := h.NewRequest(t.Context(), http.MethodPost, pathUploadCharts, bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if rq.Path, err = repository.CleanPath(p); err != nil {
			t.Fatal(err)
		}
		rq.ContentLength = int64(len(body))
		_, err = New().RawDeploy(t.Context(), rq, formats.Digests{})
		return err
	}
	refusing := hostOptions()
	refusing.Allow = func(target formats.Target) error {
		if target.Package == "nginx" {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "Not yours.")
		}
		return nil
	}
	allowed := newHost()
	for _, c := range []struct {
		path string
		body []byte
	}{{at, data}, {at + suffixProvenance, provFor("nginx", "1.0.0+a", data)}} {
		h := formattest.NewHost(New(), refusing)
		if err := deploy(h, c.path, c.body); !hasCode(err, errs.CodeForbidden) || h.SpooledBytes() != 0 {
			t.Errorf("%s refused: %v, %d bytes kept", c.path, err, h.SpooledBytes())
		}
		before := len(allowed.Decisions())
		if err := deploy(allowed, c.path, c.body); err != nil {
			t.Errorf("%s allowed: %v", c.path, err)
		}
		for _, d := range allowed.Decisions()[before:] {
			if d.Package != "nginx" || d.Version != canonical("1.0.0+a") || d.Path != c.path {
				t.Errorf("%s was decided as %+v", c.path, d)
			}
		}
	}
	if err := deploy(formattest.NewHost(New(), hostOptions()), "chart.tgz", data); !hasCode(err, errs.CodeInvalidChart) {
		t.Errorf("a path that names no chart: %v", err)
	}
}
