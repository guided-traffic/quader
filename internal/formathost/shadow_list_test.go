package formathost

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/npm"
	"github.com/guided-traffic/quader/internal/formats/ollama"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_REPO_048_TheListPageIsReadOnlyAtThePresetsCatalogueHosts: the bridge hands the engine the page the format names for the shadowing
// probe (ADR-758) with the catalogue hosts of the preset whose URL the remote has, the only hosts besides the upstream's it may be read
// at, without the credential: ollama.com for a remote of the preset `ollama` (Q-OLL-69). A remote of another URL, and a format without
// the interface, name no page, and their probe stays the document's. Unit tier, microseconds, no data.
func TestR_REPO_048_TheListPageIsReadOnlyAtThePresetsCatalogueHosts(t *testing.T) {
	remote := func(f formats.Format, url string) *adapter {
		id := string(f.Descriptor().ID)
		repo, err := repository.Build(7, 1, qr(id+"-remote"), repository.Remote, id, []byte(`{"remote":{"url":"`+url+`"}}`), nil)
		if err != nil {
			t.Fatal(err)
		}
		a := newAdapter(f, &repo, repoRef(repo), Deps{})
		a.caps = formats.CapabilitiesOf(f).Remote // the test registers no format
		return a
	}
	page, ok := remote(ollama.New(), "https://registry.ollama.ai/").ShadowList(t.Context(), "library/glm-5.4/_tags")
	if !ok || page.URL.String() != "https://ollama.com/library/glm-5.4/tags" || !slices.Equal(page.Hosts, []string{"ollama.com"}) {
		t.Errorf("the preset's page: %+v, %v; want ollama.com's page, readable at ollama.com", page, ok)
	}
	for name, a := range map[string]*adapter{
		"an Ollama registry of no preset": remote(ollama.New(), "https://models.example.org/"),
		"npm, which names no page":        remote(npm.New(), "https://registry.npmjs.org/"),
	} {
		if p, ok := a.ShadowList(t.Context(), "acme/_tags"); ok || p.URL != nil {
			t.Errorf("%s names %+v", name, p)
		}
	}
}
