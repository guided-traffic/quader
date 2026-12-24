package rubygems

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
)

// TestR_GEMS_011_ADeployIsDecidedBeforeItsBodyIsKept (Q-GEMS-100): a deploy whose path names a gem the caller may not write is refused in a
// push's words with nothing of the body kept; an allowed one asks for one coordinate only, before the body and after it; a path that names
// no gem is read, and answers where the gem belongs. Unit, a gem of under 5 KB, milliseconds.
func TestR_GEMS_011_ADeployIsDecidedBeforeItsBodyIsKept(t *testing.T) {
	gem := gemtest.Spec{Name: "acme-core", Version: "1.0.0", Platform: "x86_64-linux"}
	deploy := func(o formattest.HostOptions, p string) (*formattest.Host, error) {
		h := formattest.NewHost(New(), o)
		rq, err := h.NewRequest(t.Context(), http.MethodGet, gemtest.Path(gem), bytes.NewReader(gemtest.Gem(gem)))
		if err != nil {
			t.Fatal(err)
		}
		rq.Path = formats.Path{Path: p}
		_, err = New().RawDeploy(t.Context(), rq, formats.Digests{})
		return h, err
	}
	refusing := hostOptions()
	refusing.Allow = func(target formats.Target) error {
		if target.Package == gem.Name {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "Not yours.")
		}
		return nil
	}
	h, err := deploy(refusing, gemtest.Path(gem))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeForbidden || !strings.Contains(e.Detail, "may not publish") || h.SpooledBytes() != 0 {
		t.Errorf("refused: %v, %d bytes kept", err, h.SpooledBytes())
	}
	h, err = deploy(hostOptions(), gemtest.Path(gem))
	if err != nil || len(h.Decisions()) == 0 {
		t.Errorf("allowed: %v, decided %+v", err, h.Decisions())
	}
	for _, d := range h.Decisions() {
		if d.Package != gem.Name || d.Version != gem.Version || d.Path != gemtest.Path(gem) {
			t.Errorf("decided as %+v", d)
		}
	}
	if _, err := deploy(hostOptions(), "gems/upload.gem"); codeOf(err) != errs.CodeRubyGemsDeployPath {
		t.Errorf("a path that names no gem: %v", err)
	}
}
