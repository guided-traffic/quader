package formathost

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// appendOnlyVersions names the one document `versions` append-only, as a RubyGems remote will.
type appendOnlyVersions struct{}

func (appendOnlyVersions) AppendsOnly(p formats.Path, variant string) bool {
	return p.Path == "versions" && variant == ""
}

// TestR_GEMS_016_AdapterPassesTheAppendOnlyDocumentsOfTheFormat: the engine's AppendOnly over a format's adapter asks the format for the
// path and the variant; a format without the interface has no document refreshed by its tail.
func TestR_GEMS_016_AdapterPassesTheAppendOnlyDocumentsOfTheFormat(t *testing.T) {
	a := newTestAdapter(formats.RemoteCaps{AppendOnly: appendOnlyVersions{}})
	if !a.AppendsOnly("versions", "") || a.AppendsOnly("info/rack", "") || a.AppendsOnly("versions", "gz") {
		t.Fatal("the format's answer was not passed through")
	}
	if newTestAdapter(formats.RemoteCaps{}).AppendsOnly("versions", "") {
		t.Fatal("a format without the interface named a document append-only")
	}
}
