package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_REPO_080_NoRepositoryTheProductSwitchesOnNeedsAKey: `quader migrate` has no key ring, so it creates a repository whose format signs
// what it serves switched off, and the act that switches it on makes its key (Q-REPO-249560). A system repository is on from its creation:
// one of a format with keys would serve without one.
func TestR_REPO_080_NoRepositoryTheProductSwitchesOnNeedsAKey(t *testing.T) {
	keyed := map[string]*formats.SigningKeys{}
	for _, d := range formats.Descriptors() {
		if d.SigningKeys != nil {
			keyed[string(d.ID)] = d.SigningKeys
		}
	}
	presets := 0
	for _, d := range wellknown.Declared(nil) {
		k := keyed[string(d.Format)]
		if k == nil || (!d.Local() && !k.Remotes) {
			continue
		}
		if d.Kind != wellknown.KindPreset {
			t.Errorf("upstream/%s of the format %s is switched on without an act that makes its signing key", d.Key, d.Format)
			continue
		}
		presets++
	}
	if presets == 0 {
		t.Error("no preset of a format whose remotes have keys: the test reads nothing")
	}
}
