package v1

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/generic"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GENERIC_012_TheLookupTriesReleasesBeforePreReleasesHighestFirst: the lookup tries a module's version folders in Maven Resolver's
// order, every release from the highest down before any pre-release, and leaves out a folder that is no version; only a local repository
// whose module layout names one has a layout. Unit, microseconds, strings.
func TestR_GENERIC_012_TheLookupTriesReleasesBeforePreReleasesHighestFirst(t *testing.T) {
	ml := generic.Format{}.ModuleLayout([]byte(`{"generic":{"moduleLayout":"maven"}}`))
	got := latestCandidates([]string{"1.9", "2.0-SNAPSHOT", "1.10", "2.0-rc1", "not a version", "1.10.1-beta"}, ml)
	if want := []string{"1.10", "1.9", "2.0-SNAPSHOT", "2.0-rc1", "1.10.1-beta"}; !slices.Equal(got, want) {
		t.Fatalf("candidates %v, want %v", got, want)
	}
	local := repository.Repository{Format: "generic", Class: repository.Local, Config: []byte(`{"generic":{"moduleLayout":"maven"}}`)}
	if moduleLayoutOf(local) == nil {
		t.Fatal("a generic local repository in the Maven 2 layout has no layout")
	}
	for name, r := range map[string]repository.Repository{
		"none":   {Format: "generic", Class: repository.Local, Config: []byte(`{"generic":{"moduleLayout":"none"}}`)},
		"remote": {Format: "generic", Class: repository.Remote, Config: local.Config},
		"npm":    {Format: "npm", Class: repository.Local, Config: local.Config},
	} {
		if moduleLayoutOf(r) != nil {
			t.Errorf("%s has a layout", name)
		}
	}
}
