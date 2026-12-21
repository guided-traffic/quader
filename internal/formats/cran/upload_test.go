package cran

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cran/crantest"
	"github.com/guided-traffic/quader/internal/formats/cran/pkgfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_CRAN_005_NeedsCompilationDerived: a source package whose DESCRIPTION lacks NeedsCompilation gets it in its entry, yes with a src/
// directory and no without, as R's write_PACKAGES derives it; a binary's DESCRIPTION is kept as written (R-CRAN-005, Q-CRAN-60). Unit,
// milliseconds, three package files of a few hundred bytes.
func TestR_CRAN_005_NeedsCompilationDerived(t *testing.T) {
	src := crantest.Source("acmehello", "1.0.0")
	compiled := src
	compiled.Src = true
	for _, c := range []struct {
		name string
		spec crantest.Spec
		want string
	}{
		{"a source package without src/", src, "no"},
		{"a source package with src/", compiled, "yes"},
		{"a binary", crantest.MacOS("acmehello", "1.0.0", "4.6.2"), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, _, a, _ := splitExt(crantest.File(c.spec))
			p, err := pkgfile.ReadTar(context.Background(), bytes.NewReader(crantest.Build(c.spec)), a, untrusted.DefaultLimits())
			if err != nil {
				t.Fatal(err)
			}
			var pairs [][2]string
			if err := json.Unmarshal(descriptionJSON(p), &pairs); err != nil {
				t.Fatal(err)
			}
			got := ""
			for _, pr := range pairs {
				if pr[0] == fieldNeedsCompilation {
					got = pr[1]
				}
			}
			if got != c.want {
				t.Errorf("NeedsCompilation %q, want %q", got, c.want)
			}
		})
	}
}
