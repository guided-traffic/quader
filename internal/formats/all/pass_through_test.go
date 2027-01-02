package all

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_044_EveryRemoteFormatPassesArtifactsThrough: every format with the class remote takes cache.storeArtifacts false, as the save
// reads from the catalog's facts (Q-REPO-595). A format that cannot says why in NoPassThrough, and is named here. Unit tier, no data.
func TestR_REPO_044_EveryRemoteFormatPassesArtifactsThrough(t *testing.T) {
	for _, f := range formats.List() {
		if facts := formats.CatalogEntry(f).Facts; facts.Supports(formats.Remote) && !facts.PassThrough {
			t.Errorf("%s does not pass artifacts through: %q", facts.ID, facts.NoPassThrough)
		}
	}
}
