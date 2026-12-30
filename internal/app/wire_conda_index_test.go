package app

import (
	"testing"

	"github.com/guided-traffic/quader/internal/auth"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/formats"
	condaformat "github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/virtual"
)

// TestR_CONDA_018_AFilteredIndexIsHeldUpToWhatTheCacheKeeps: the format host's wiring gives the Conda format an eighth of
// cache.rendition_bytes as the bound of a filtered index it holds, and 0 where the cache keeps nothing. Unit tier, the wiring of a replica
// over areas that hold nothing, milliseconds, no data.
func TestR_CONDA_018_AFilteredIndexIsHeldUpToWhatTheCacheKeeps(t *testing.T) {
	f, ok := formats.Lookup(string(condaformat.ID))
	if !ok {
		t.Fatal("the format is not registered")
	}
	conda := f.(*condaformat.Format)
	before := conda.Bounds()
	t.Cleanup(func() { conda.SetBounds(before) })
	for budget, want := range map[string]int{"32MiB": 4 << 20, "0": 0, "256MiB": 32 << 20} {
		a := appFor(t, "web")
		a.cfg = loadCfg(t, "web", baseEnv(t, map[string]string{"QUADER_CACHE_RENDITION_BYTES": budget})).Config
		caches, err := cache.NewRegistry(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := a.wireFormatHost(t.Context(), infra{db: &postgres.DB{}, caches: caches}, formatsArea{},
			repositoryArea{reader: &repository.SnapshotReader{}}, exposureArea{ceiling: &authz.ExposureCeiling{}},
			filesArea{items: &items.Store{}, decider: &authz.Engine{}, standing: &auth.JobStanding{}}, proxyEngineArea{},
			virtualEngineArea{engine: &virtual.Resolver{}}, vulnArea{}, malwareArea{}, signaturesArea{}, downloadLinksArea{}); err != nil {
			t.Fatal(err)
		}
		if got := conda.Bounds().KeptIndex; got != want {
			t.Errorf("cache.rendition_bytes %s: a filtered index is held up to %d bytes, want %d", budget, got, want)
		}
	}
}
