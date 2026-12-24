package pypi

import (
	"bytes"
	"net/http"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_PYPI_011_ADeployIsDecidedBeforeItsBodyIsKept (Q-PYPI-112): a deploy of a project the caller may not write is refused on the name of
// its file, whatever folder the path has, with nothing of the body kept; an allowed one is decided once for each file it stores. Unit, a
// wheel of under 2 KB, milliseconds.
func TestR_PYPI_011_ADeployIsDecidedBeforeItsBodyIsKept(t *testing.T) {
	deploy := func(o formattest.HostOptions) (*formattest.Host, error) {
		h := formattest.NewHost(New(), o)
		data := wheelOf("six", "1.17.0", "x")
		rq, err := h.NewRequest(t.Context(), http.MethodPost, "", bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if rq.Path, err = repository.CleanPath("anything/" + sixWheel); err != nil {
			t.Fatal(err)
		}
		rq.ContentLength = int64(len(data))
		_, err = New().RawDeploy(t.Context(), rq, formats.Digests{})
		return h, err
	}
	refusing := hostOptions()
	refusing.Allow = func(target formats.Target) error {
		if target.Package == "six" {
			return errs.E(errs.Forbidden, errs.CodeForbidden, "Not yours.")
		}
		return nil
	}
	if h, err := deploy(refusing); !isCode(err, errs.CodeForbidden) || h.SpooledBytes() != 0 {
		t.Errorf("refused: %v, %d bytes kept", err, h.SpooledBytes())
	}
	h, err := deploy(hostOptions())
	var decided []string
	for _, d := range h.Decisions() {
		decided = append(decided, d.Path)
	}
	if want := []string{FilePath("six", sixWheel), MetadataPath("six", sixWheel)}; err != nil || !slices.Equal(decided, want) {
		t.Errorf("allowed: %v, decided %q, want %q", err, decided, want)
	}
}
