package v1

import (
	"testing"

	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/wellknown"
)

// TestR_UI_190_TheMainAreaNamesNoRegistryThatIsOff: a registry of the project upstream that is not switched on, switched off or retired
// is named by no list of the main area, to an administrator neither (Q-UI-2396); one that is on is named to whoever reads it, a system
// repository to a holder of repositories:read-config only (Q-AUTHZ-306), and a project's own repository its Owner disabled stays in
// its project's list. The package, file and finding views build their scope without the registries that are off.
func TestR_UI_190_TheMainAreaNamesNoRegistryThatIsOff(t *testing.T) {
	preset := func(key string, state wellknown.State) repository.Repository {
		return repository.Repository{
			Name: qname.Repo{Project: wellknown.ProjectKey, Key: key}, Class: repository.Remote,
			Disabled: state != wellknown.StateActive, Upstream: &repository.UpstreamFacts{Kind: wellknown.KindPreset, State: state},
		}
	}
	on := preset("npmjs", wellknown.StateActive)
	notOn := preset("docker-hub", wellknown.StateNotSwitchedOn)
	off := preset("quay", wellknown.StateSwitchedOff)
	retired := preset("old", wellknown.StateRetired)
	system := repository.Repository{
		Name: qname.Repo{Project: wellknown.ProjectKey, Key: wellknown.ScannerTrivyKey}, Class: repository.Remote,
		Upstream: &repository.UpstreamFacts{Kind: wellknown.KindSystem},
	}
	own := repository.Repository{Name: qname.Repo{Project: "web", Key: "npm-local"}, Class: repository.Local, Disabled: true}

	for _, c := range []struct {
		name         string
		r            repository.Repository
		admin, plain bool
	}{
		{"a registry that is on", on, true, true},
		{"a registry not switched on", notOn, false, false},
		{"a registry switched off", off, false, false},
		{"a retired registry", retired, false, false},
		{"a system repository", system, true, false},
		{"a project's own disabled repository", own, true, true},
	} {
		t.Run("R-UI-190 "+c.name, func(t *testing.T) {
			if got := listedInMainArea(c.r, true); got != c.admin {
				t.Errorf("listed to a holder of repositories:read-config = %v, want %v", got, c.admin)
			}
			if got := listedInMainArea(c.r, false); got != c.plain {
				t.Errorf("listed to a plain caller = %v, want %v", got, c.plain)
			}
		})
	}
	t.Run("R-UI-190 the views' repositories leave out the registries that are off and keep the snapshot's slice", func(t *testing.T) {
		all := []repository.Repository{on, notOn, off, retired, system, own}
		var keys []string
		for _, r := range mainAreaRepositories(all) {
			keys = append(keys, r.Name.String())
		}
		if got, want := len(keys), 3; got != want || keys[0] != "upstream/npmjs" || keys[1] != "upstream/scanner-trivy" || keys[2] != "web/npm-local" {
			t.Errorf("kept %v, want upstream/npmjs, upstream/scanner-trivy and web/npm-local", keys)
		}
		if all[1].Name.Key != "docker-hub" {
			t.Errorf("the snapshot's slice changed: %v", all[1].Name)
		}
	})
}
