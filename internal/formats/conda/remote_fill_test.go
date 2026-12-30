package conda

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CUR_034_ARemotesFileIsRefusedByItsReaderOrIsAnother: a fetched file that Quader's reader refuses is Quader's refusal, one that
// reads and is another package than its path names is not. Milliseconds, packages of a few hundred bytes.
func TestR_CUR_034_ARemotesFileIsRefusedByItsReaderOrIsAnother(t *testing.T) {
	cp, ok := parsePath("noarch/acme-own-1.0-py_0.conda")
	if !ok {
		t.Fatal("the path does not parse")
	}
	for _, c := range []struct {
		name    string
		body    []byte
		refused bool
	}{
		{"no archive", []byte("no archive"), true},
		{"another version", condatest.Package("acme-own", "2.0", "py_0", "noarch"), false},
		{"another subdir", condatest.Package("acme-own", "1.0", "py_0", "linux-64"), false},
	} {
		_, err := New().inspectFile(t.Context(), cp, fetch{}, false, formattest.Spool(c.body))
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamPackageMismatch {
			t.Errorf("%s: %v, want 502 %s", c.name, err, errs.CodeUpstreamPackageMismatch)
		}
		if _, refused := errs.RefusalOf(err); refused != c.refused {
			t.Errorf("%s: read as the reader's refusal: %t, want %t", c.name, refused, c.refused)
		}
	}
}
