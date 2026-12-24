package rubygems

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// TestR_ARCH_028_TheSpecificationOfAGemIsCleaned: the specification of a file's own row holds no U+0000, which jsonb refuses. Unit, bytes,
// microseconds.
func TestR_ARCH_028_TheSpecificationOfAGemIsCleaned(t *testing.T) {
	p := fileRow(rows.File{Spec: []byte(`{"summary":"a\u0000b"}`)})
	if want := `{"summary":"a\ufffdb"}`; string(p.Spec) != want {
		t.Errorf("spec %s, want %s", p.Spec, want)
	}
}
