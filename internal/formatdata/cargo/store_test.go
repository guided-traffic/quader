package cargo

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/cargo/rows"
)

// TestR_ARCH_028_TheFactsOfACrateAreCleaned: the facts of a version's own row hold no U+0000, which jsonb refuses; its line, which clients
// read, stays as it is. Unit, bytes, microseconds.
func TestR_ARCH_028_TheFactsOfACrateAreCleaned(t *testing.T) {
	const line = `{"name":"acme","links":"a\u0000b"}`
	p := versionRow(rows.Version{Facts: []byte(`{"description":"a\u0000b"}`), Line: []byte(line)})
	if want := `{"description":"a\ufffdb"}`; string(p.Facts) != want || string(p.Line) != line {
		t.Errorf("facts %s, line %s, want %s and the line as written", p.Facts, p.Line, want)
	}
}
