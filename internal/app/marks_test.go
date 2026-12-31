package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formatdata/marks"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_HA_054_EveryFormatThatMarksAVersionRepeatsItAfterARestore: a format whose versions are yanked or deprecated in a local repository
// (R-API-085) has its part in the journal's one handler of package.metadata_changed; npm journals its deprecation as an event of its own
// (Q-NPM-14280). The bounds of an entry's texts are those of the operations. Unit, no data.
func TestR_HA_054_EveryFormatThatMarksAVersionRepeatsItAfterARestore(t *testing.T) {
	n := 0
	for _, id := range formatNames() {
		c := formats.CapabilitiesFor(formats.ID(id))
		marksOne := c.Yanker != nil || c.Deprecator != nil
		if marksOne {
			n++
		}
		if want := marksOne && id != "npm"; marks.Registered(id) != want {
			t.Errorf("%s: its marks are repeated: %t, want %t", id, !want, want)
		}
	}
	if n < 10 {
		t.Errorf("%d formats yank or deprecate, want at least the ten of today", n)
	}
	if marks.MaxReason != formats.MaxYankReason || marks.MaxMessage != formats.MaxDeprecationMessage {
		t.Errorf("the bounds of an entry's texts are %d and %d, the operations' %d and %d",
			marks.MaxReason, marks.MaxMessage, formats.MaxYankReason, formats.MaxDeprecationMessage)
	}
}
