package cran

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_CUR_034_ARemotesFileIsRefusedByItsReaderOrIsAnother: a fetched file that Quader's reader refuses is Quader's refusal, one that
// reads and is another package than its path names is not. Milliseconds, archives of a few hundred bytes.
func TestR_CUR_034_ARemotesFileIsRefusedByItsReaderOrIsAnother(t *testing.T) {
	path := formats.Path{Path: "src/contrib/" + crantest.SourceFile(crantest.Source("acmehello", "1.0.0"))}
	for _, c := range []struct {
		name    string
		body    []byte
		refused bool
	}{
		{"no archive", []byte("no archive"), true},
		{"another version", crantest.Build(crantest.Source("acmehello", "2.0.0")), false},
	} {
		_, err := remoteAdapter{f: New()}.InspectFill(t.Context(), formats.RemoteContext{}, path, formattest.Spool(c.body))
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamPackageMismatch {
			t.Errorf("%s: %v, want 502 %s", c.name, err, errs.CodeUpstreamPackageMismatch)
		}
		if _, refused := errs.RefusalOf(err); refused != c.refused {
			t.Errorf("%s: read as the reader's refusal: %t, want %t", c.name, refused, c.refused)
		}
	}
}
