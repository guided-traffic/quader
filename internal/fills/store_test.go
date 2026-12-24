package fills

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/storedtext"
)

// TestR_ARCH_028_APublicationIsStorable: a download whose version or path holds U+0000 is published cleaned, running and ended, so that it
// cannot fail every publication of its replica (R-OPS-050, R-OPS-051). Unit, two rows, microseconds.
func TestR_ARCH_028_APublicationIsStorable(t *testing.T) {
	running, ended, err := Publication{
		Running: []Entry{{ID: "1", Name: "left-pad", Version: "1\x000"}}, Ended: []Finished{{ID: "2", Name: "left-pad", Path: "a\x00b"}},
	}.documents()
	if err != nil {
		t.Fatal(err)
	}
	for what, doc := range map[string][]byte{`"version":"1\ufffd0"`: running, `"path":"a\ufffdb"`: ended} {
		if !storedtext.Storable(doc) || !strings.Contains(string(doc), what) {
			t.Errorf("published %s, want it storable with %s", doc, what)
		}
	}
}
