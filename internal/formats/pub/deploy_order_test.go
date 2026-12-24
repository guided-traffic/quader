package pub

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
)

// TestR_PUB_011_ADeployIsDecidedBeforeItsBodyIsKept (Q-PUB-100): a deploy whose path names a package the caller may not write is refused with
// nothing of the body kept; an allowed one asks for one coordinate only, before the body and after it, that of the canonical version also
// where the path writes another spelling; a path that names no package is read, and answers where the archive belongs. Unit, an archive of
// about 400 bytes, milliseconds.
func TestR_PUB_011_ADeployIsDecidedBeforeItsBodyIsKept(t *testing.T) {
	spec := pubtest.Spec{Name: "acme_core", Version: "2026.01.05"}
	const version, at = "2026.1.5", "packages/acme_core/versions/2026.1.5.tar.gz"
	deploy := func(o formattest.HostOptions, p string) (*formattest.Host, error) {
		h := formattest.NewHost(New(), o)
		rq, err := h.NewRequest(t.Context(), http.MethodGet, at, bytes.NewReader(pubtest.Archive(spec)))
		if err != nil {
			t.Fatal(err)
		}
		rq.Path = formats.Path{Path: p}
		_, err = New().RawDeploy(t.Context(), rq, formats.Digests{})
		return h, err
	}
	refusing := hostOptions()
	refusing.Allow = func(target formats.Target) error {
		if target.Package == spec.Name {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "Not yours.")
		}
		return nil
	}
	for path, want := range map[string]string{at: "", pubtest.Path(spec): errs.CodeContentRefused} {
		h, err := deploy(refusing, path)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeForbidden || h.SpooledBytes() != 0 {
			t.Errorf("%s refused: %v, %d bytes kept", path, err, h.SpooledBytes())
		}
		h, err = deploy(hostOptions(), path)
		if e, ok := errs.As(err); ok != (want != "") || ok && e.Code != want || len(h.Decisions()) == 0 {
			t.Errorf("%s allowed: %v, want %q", path, err, want)
		}
		for _, d := range h.Decisions() {
			if d.Package != spec.Name || d.Version != version || d.Path != at {
				t.Errorf("%s was decided as %+v", path, d)
			}
		}
	}
	_, err := deploy(hostOptions(), "upload.tar.gz")
	if e, ok := errs.As(err); !ok || e.Extensions["canonicalPath"] != at {
		t.Errorf("a path that names no package: %v", err)
	}
}
