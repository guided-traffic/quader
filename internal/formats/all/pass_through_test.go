package all

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_REPO_044_WhichFormatsPassArtifactsThrough: of the formats with the class remote, those whose routes need a stored copy refuse
// cache.storeArtifacts false, and every other one takes it, as the save reads from the catalog's facts (Q-REPO-595). Unit tier, no data.
func TestR_REPO_044_WhichFormatsPassArtifactsThrough(t *testing.T) {
	needsACopy := []catalog.ID{"conan", "vsx"}
	for _, f := range formats.List() {
		facts := formats.CatalogEntry(f).Facts
		if !facts.Supports(formats.Remote) {
			continue
		}
		if want := !slices.Contains(needsACopy, facts.ID); facts.PassThrough != want {
			t.Errorf("%s: PassThrough = %t, want %t", facts.ID, facts.PassThrough, want)
		}
	}
}
