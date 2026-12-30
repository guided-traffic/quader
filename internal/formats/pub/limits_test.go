package pub

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_PUB_004_AnArchiveHoldsAsManyEntriesAsTheRegistryAdmits holds the bound of the entries a publish and a remote's fill read with:
// the public registry's 65,536 in place of the shared default. Every other bound is the shared default. No archive is built.
func TestR_PUB_004_AnArchiveHoldsAsManyEntriesAsTheRegistryAdmits(t *testing.T) {
	want := untrusted.DefaultLimits()
	want.Entries = 65_536
	if got := New().limits(); got != want {
		t.Errorf("the bounds of an archive are %+v, want %+v", got, want)
	}
	if got := archiveLimits(untrusted.Limits{Entries: 7}).Entries; got != 7 {
		t.Errorf("a descriptor that allows 7 entries leaves %d", got)
	}
}
