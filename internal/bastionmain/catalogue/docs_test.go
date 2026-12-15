package catalogue_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
)

// The documentation of the public catalogue (R-BAS-124): it travels only while docs is on and the repository's wiki is public, a
// version carries no wiki member without it, and an Ansible collection's tree carries the search words of the main installation's
// vector. A fake management API of one collection; milliseconds, bytes.

const collectionID = "pkg_acmetools"

// docsAPI answers the reads of one Ansible collection, acme.tools 1.0.0 in acme/galaxy, whose wiki is wiki.
type docsAPI struct{ wiki string }

func (f docsAPI) Get(_ context.Context, _, _, target string) (catalogue.Answer, error) {
	u, err := url.Parse(target)
	if err != nil {
		return catalogue.Answer{}, err
	}
	v := "/api/v1/packages/" + collectionID + "/versions/1.0.0"
	body := map[string]string{
		"/api/v1/formats":                                `{"formats":[{"name":"ansible","wiki":true,"clients":[{"id":"ansible-galaxy"}]}]}`,
		"/api/v1/projects":                               `{"items":[{"key":"acme"}]}`,
		"/api/v1/projects/acme/repositories":             `{"items":[{"key":"galaxy","format":"ansible","class":"local","visibility":{"artifacts":"public","wiki":"` + f.wiki + `"}}]}`,
		"/api/v1/packages":                               `{"items":[{"id":"` + collectionID + `","format":"ansible","name":"acme.tools","latestVersion":"1.0.0"}]}`,
		"/api/v1/packages/" + collectionID:               `{"id":"` + collectionID + `","name":"acme.tools"}`,
		"/api/v1/packages/" + collectionID + "/versions": `{"items":[{"version":"1.0.0"}]}`,
		v: `{"version":"1.0.0","hasReadme":true,"repositories":[{"key":"acme/galaxy","class":"local"}],
			"metadata":{"docs":{"state":"available","source":"generated","entries":2},"tags":["web"]}}`,
		v + "/readme": `{"html":"<p>acme.tools</p>"}`,
		v + "/docs": `{"state":"available","repository":"acme/galaxy","files":[{"name":"README.md","title":"acme.tools"}],
			"groups":[{"category":"module","label":"Modules","count":2,"types":[{"type":"module","count":2,"entries":[
			{"type":"module","name":"host_check","shortDescription":"Checks a host","hasDocs":true},
			{"type":"module","name":"mount","shortDescription":"Mounts","hasDocs":true}]}]}]}`,
		v + "/docs/entries/module/host_check": `{"type":"module","name":"host_check","hasDocs":true}`,
		v + "/docs/entries/module/mount":      `{"type":"module","name":"mount","hasDocs":true}`,
		v + "/docs/files/README.md":           `{"name":"README.md","html":"<p>acme.tools</p>"}`,
	}[u.Path]
	if body == "" {
		return catalogue.Answer{Status: http.StatusNotFound, ContentType: "application/problem+json", Body: []byte(`{"status":404}`)}, nil
	}
	return catalogue.Answer{Status: http.StatusOK, ContentType: "application/json", Body: []byte(body)}, nil
}

// TestR_BAS_124_TheDocumentationTravelsOnlyWithDocsOnAndAPublicWiki: with docs on and a public wiki the README, the tree, its
// entries and its files are built and the version announces them; with docs off, and with a wiki that is not public, none of them
// is, and the version carries no wiki member (hasReadme false, no metadata.docs), whatever the answers held.
func TestR_BAS_124_TheDocumentationTravelsOnlyWithDocsOnAndAPublicWiki(t *testing.T) {
	v := "packages/" + collectionID + "/versions/1.0.0"
	wikiPaths := []string{v + "/readme", v + "/docs", v + "/docs/entries/module/host_check", v + "/docs/files/README.md"}
	for _, c := range []struct {
		name string
		wiki string
		docs bool
		want bool
	}{
		{"docs on, a public wiki", "public", true, true},
		{"docs off", "public", false, false},
		{"an internal wiki", "internal", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := cataloguetest.New()
			run(t, builder(store, docsAPI{wiki: c.wiki}), reg(true, c.docs))
			docs := store.Raw(regID)
			for _, p := range wikiPaths {
				if _, ok := docs[p]; ok != c.want {
					t.Errorf("%s held: %v, want %v", p, ok, c.want)
				}
			}
			version := string(docs[v])
			if announced := strings.Contains(version, `"hasReadme":true`) && strings.Contains(version, `"docs":{`); announced != c.want {
				t.Errorf("the version announces the documentation: %v, want %v: %s", announced, c.want, version)
			}
			if !strings.Contains(version, `"tags":["web"]`) {
				t.Errorf("the version lost what is no wiki: %s", version)
			}
		})
	}
}

// TestR_BAS_124_TheTreeCarriesTheSearchWordsOfTheMainInstallation: every entry of the tree carries searchWords, the words of its
// search vector at the main installation, lower case, sorted, each once and without a word that begins another; an entry without
// words carries an empty text.
func TestR_BAS_124_TheTreeCarriesTheSearchWordsOfTheMainInstallation(t *testing.T) {
	store := cataloguetest.New()
	store.SearchWords["acme/galaxy\x00acme.tools\x001.0.0"] = map[string][]string{
		"module/host_check": {"host", "check", "checks", "a", "hostname", "host"},
	}
	run(t, builder(store, docsAPI{wiki: "public"}), reg(true, true))
	var tree struct {
		Groups []struct {
			Types []struct {
				Entries []map[string]any `json:"entries"`
			} `json:"types"`
		} `json:"groups"`
	}
	if err := json.Unmarshal(store.Raw(regID)["packages/"+collectionID+"/versions/1.0.0/docs"], &tree); err != nil {
		t.Fatal(err)
	}
	entries := tree.Groups[0].Types[0].Entries
	if entries[0]["searchWords"] != "a checks hostname" || entries[1]["searchWords"] != "" {
		t.Fatalf("the entries: %v", entries)
	}
}

// TestR_BAS_124_SearchWordsKeepTheWordsThatNoOtherBegins: the reduction keeps exactly what a prefix match can tell apart.
func TestR_BAS_124_SearchWordsKeepTheWordsThatNoOtherBegins(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"Host host hostname":     "hostname",
		"b a ab abc bc":          "abc bc",
		"mount mounts mo src s1": "mounts s1 src",
	} {
		if got := catalogue.SearchWords(strings.Fields(in)); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// formatsAPI answers the reads of five public versions whose wiki is public, of four formats with wiki content: an npm, a NuGet and a Hugging Face version, an Ansible
// collection that announces its documentation in metadata.docs and an Ansible role, which announces none. It records every path read.
type formatsAPI struct {
	mu    *sync.Mutex
	paths *[]string
}

func (f formatsAPI) Get(_ context.Context, _, _, target string) (catalogue.Answer, error) {
	u, err := url.Parse(target)
	if err != nil {
		return catalogue.Answer{}, err
	}
	f.mu.Lock()
	*f.paths = append(*f.paths, u.Path)
	f.mu.Unlock()
	body := map[string]string{
		"/api/v1/formats": `{"formats":[{"name":"npm","wiki":true,"clients":[{"id":"npm"}]},{"name":"nuget","wiki":true,"clients":[{"id":"dotnet"}]},
			{"name":"huggingface","wiki":true,"protocolBasePath":"/huggingface","clients":[{"id":"huggingface-hub"}]},
			{"name":"ansible","wiki":true,"clients":[{"id":"ansible-galaxy"}]}]}`,
		"/api/v1/projects": `{"items":[{"key":"acme"}]}`,
		"/api/v1/projects/acme/repositories": `{"items":[` + publicRepo("npm") + `,` + publicRepo("nuget") + `,` + publicRepo("huggingface") +
			`,` + publicRepo("ansible") + `]}`,
		"/api/v1/packages": `{"items":[` + listed("pkg_npm", "npm", "left-pad") + `,` + listed("pkg_nuget", "nuget", "Acme.Core") + `,` +
			listed("pkg_hf", "huggingface", "acme/bert") + `,` + listed("pkg_collection", "ansible", "acme.tools") + `,` +
			listed("pkg_role", "ansible", "role/acme.web") + `]}`,
	}[u.Path]
	for id, repo := range map[string]string{
		"pkg_npm": "npm", "pkg_nuget": "nuget", "pkg_hf": "huggingface", "pkg_collection": "ansible", "pkg_role": "ansible",
	} {
		p := "/api/v1/packages/" + id
		v := p + "/versions/1.0.0"
		docs := ""
		if id == "pkg_collection" {
			docs = `"docs":{"state":"available","source":"generated","entries":0,"changelog":false}`
		}
		body += map[string]string{
			p:               `{"id":"` + id + `"}`,
			p + "/versions": `{"items":[{"version":"1.0.0"}]}`,
			v: `{"version":"1.0.0","hasReadme":true,"repositories":[{"key":"acme/` + repo + `","class":"local"}],"metadata":{` +
				docs + `}}`,
			v + "/readme": `{"html":"<p>readme</p>"}`,
			v + "/docs":   `{"state":"available","repository":"acme/` + repo + `"}`,
		}[u.Path]
	}
	if body == "" {
		return catalogue.Answer{Status: http.StatusNotFound, ContentType: "application/problem+json", Body: []byte(`{"status":404}`)}, nil
	}
	return catalogue.Answer{Status: http.StatusOK, ContentType: "application/json", Body: []byte(body)}, nil
}

func publicRepo(format string) string {
	return `{"key":"` + format + `","format":"` + format + `","class":"local","visibility":{"artifacts":"public","wiki":"public"}}`
}

func listed(id, format, name string) string {
	return `{"id":"` + id + `","format":"` + format + `","name":"` + name + `","latestVersion":"1.0.0"}`
}

// TestR_BAS_124_OnlyAVersionThatAnnouncesItsDocumentationIsAskedForItsTree: with docs on and every wiki public, every version's README
// is asked for, and the documentation tree only of the version that announces it in metadata.docs, the Ansible collection: the npm,
// NuGet and Hugging Face versions and the Ansible role, for which the main installation answers 404, are not asked (Q-BAS-574).
func TestR_BAS_124_OnlyAVersionThatAnnouncesItsDocumentationIsAskedForItsTree(t *testing.T) {
	var paths []string
	run(t, builder(cataloguetest.New(), formatsAPI{mu: &sync.Mutex{}, paths: &paths}), reg(true, true))
	readmes, trees := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		id, rest, _ := strings.Cut(strings.TrimPrefix(p, "/api/v1/packages/"), "/versions/1.0.0")
		switch {
		case !strings.HasPrefix(p, "/api/v1/packages/"):
		case rest == "/readme":
			readmes[id] = true
		case strings.HasPrefix(rest, "/docs"):
			trees[id] = true
		}
	}
	if len(readmes) != 5 {
		t.Fatalf("the READMEs asked for: %v, want every version's (the wiki is public and docs on)", readmes)
	}
	if len(trees) != 1 || !trees["pkg_collection"] {
		t.Fatalf("the documentation asked for: %v, want the Ansible collection's alone", trees)
	}
}

// terraformAPI answers the reads of a Terraform module and a Terraform provider, each 1.0.0 in acme/tf, whose wiki is wiki: the module
// with its README and an example (metadata.moduleDocs), the provider with its index of two pages (metadata.providerDocs).
type terraformAPI struct{ wiki string }

func (f terraformAPI) Get(_ context.Context, _, _, target string) (catalogue.Answer, error) {
	u, err := url.Parse(target)
	if err != nil {
		return catalogue.Answer{}, err
	}
	mod, prov := "/api/v1/packages/pkg_mod", "/api/v1/packages/pkg_prov"
	mv, pv := mod+"/versions/1.0.0", prov+"/versions/1.0.0"
	held := `"repositories":[{"key":"acme/tf","class":"local"}]`
	body := map[string]string{
		"/api/v1/formats":                    `{"formats":[{"name":"terraform","wiki":true,"clients":[{"id":"terraform"}]}]}`,
		"/api/v1/projects":                   `{"items":[{"key":"acme"}]}`,
		"/api/v1/projects/acme/repositories": `{"items":[{"key":"tf","format":"terraform","class":"local","visibility":{"artifacts":"public","wiki":"` + f.wiki + `"}}]}`,
		"/api/v1/packages": `{"items":[` + listed("pkg_mod", "terraform", "acme/network/aws") + `,` +
			listed("pkg_prov", "terraform", "acme/inventory") + `]}`,
		mod:               `{"id":"pkg_mod"}`,
		mod + "/versions": `{"items":[{"version":"1.0.0"}]}`,
		mv: `{"version":"1.0.0","hasReadme":true,` + held + `,"metadata":{"kind":"module","moduleDocs":{"views":[
			{"path":"examples/basic","kind":"example","name":"basic","readme":true}]}}}`,
		mv + "/readme":                      `{"html":"<p>network</p>"}`,
		mv + "/module-views/examples/basic": `{"path":"examples/basic","kind":"examples","name":"basic","html":"<p>basic</p>"}`,
		prov:                                `{"id":"pkg_prov"}`,
		prov + "/versions":                  `{"items":[{"version":"1.0.0"}]}`,
		pv: `{"version":"1.0.0","hasReadme":false,` + held + `,"metadata":{"kind":"provider",
			"providerDocs":{"source":"publish","pages":2,"listed":2}}}`,
		pv + "/provider-docs": `{"repository":"acme/tf","source":"publish","pages":2,"groups":[
			{"kind":"overview","count":1,"subcategories":[{"name":"","entries":[{"slug":"index","title":"Inventory","name":""}]}]},
			{"kind":"resources","count":1,"subcategories":[{"name":"Items","entries":[{"slug":"item","title":"inventory_item","name":"inventory_item"}]}]}]}`,
		pv + "/provider-docs/overview/index": `{"kind":"overview","slug":"index","html":"<p>Inventory</p>"}`,
		pv + "/provider-docs/resources/item": `{"kind":"resources","slug":"item","name":"inventory_item","html":"<p>Manages one item.</p>"}`,
	}[u.Path]
	if body == "" {
		return catalogue.Answer{Status: http.StatusNotFound, ContentType: "application/problem+json", Body: []byte(`{"status":404}`)}, nil
	}
	return catalogue.Answer{Status: http.StatusOK, ContentType: "application/json", Body: []byte(body)}, nil
}

// TestR_BAS_124_ATerraformVersionsDocumentationTravelsAsAnAnsibleCollections: with docs on and a public wiki a module's README and its
// example, and a provider's index with every page it lists, are in the catalogue, and the versions announce them; with docs off and with
// a wiki that is not public none of them is, and the versions carry neither metadata.moduleDocs nor metadata.providerDocs (Q-BAS-584).
func TestR_BAS_124_ATerraformVersionsDocumentationTravelsAsAnAnsibleCollections(t *testing.T) {
	mv, pv := "packages/pkg_mod/versions/1.0.0", "packages/pkg_prov/versions/1.0.0"
	wikiPaths := []string{
		mv + "/readme", mv + "/module-views/examples/basic",
		pv + "/provider-docs", pv + "/provider-docs/overview/index", pv + "/provider-docs/resources/item",
	}
	for _, c := range []struct {
		name string
		wiki string
		docs bool
		want bool
	}{
		{"docs on, a public wiki", "public", true, true},
		{"docs off", "public", false, false},
		{"an internal wiki", "internal", true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := terraformStore()
			run(t, builder(store, terraformAPI{wiki: c.wiki}), reg(true, c.docs))
			docs := store.Raw(regID)
			for _, p := range wikiPaths {
				if _, ok := docs[p]; ok != c.want {
					t.Errorf("%s held: %v, want %v", p, ok, c.want)
				}
			}
			module, provider := string(docs[mv]), string(docs[pv])
			if got := strings.Contains(module, `"moduleDocs":{`); got != c.want {
				t.Errorf("the module announces its views: %v, want %v: %s", got, c.want, module)
			}
			if got := strings.Contains(provider, `"providerDocs":{`); got != c.want {
				t.Errorf("the provider announces its documentation: %v, want %v: %s", got, c.want, provider)
			}
			if !strings.Contains(module, `"kind":"module"`) || !strings.Contains(provider, `"kind":"provider"`) {
				t.Errorf("the versions lost what is no wiki: %s %s", module, provider)
			}
		})
	}
}

// terraformStore is a store whose facts hold terraformAPI's two packages and the documentation of each one's 1.0.0.
func terraformStore() *cataloguetest.Memory {
	store := cataloguetest.New()
	for _, name := range []string{"acme/network/aws", "acme/inventory"} {
		store.Packages[catalogue.PackageKey{Format: "terraform", Name: name}] = catalogue.Facts{Content: "p1"}
		store.TerraformDocs[name] = map[string]string{"1.0.0": "d1"}
	}
	return store
}

// askedAPI records the paths a Renderer was asked for.
type askedAPI struct {
	catalogue.Renderer
	mu    sync.Mutex
	paths []string
}

func (a *askedAPI) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	if u, err := url.Parse(target); err == nil {
		a.mu.Lock()
		a.paths = append(a.paths, u.Path)
		a.mu.Unlock()
	}
	return a.Renderer.Get(ctx, bastion, base, target)
}

// take answers the paths asked for since the last take.
func (a *askedAPI) take() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := a.paths
	a.paths = nil
	return out
}

// TestR_BAS_105_ATerraformVersionsDocumentationIsAUnitOfItsOwn: a Terraform version's documentation is rendered by its own fingerprint
// (Q-BAS-586): a package that renders again reads no page of it and keeps it, a set that changes renders the set and not the package,
// and a set that is gone takes its pages (R-BAS-105). Unit tier, milliseconds; two packages with three pages of a few bytes.
func TestR_BAS_105_ATerraformVersionsDocumentationIsAUnitOfItsOwn(t *testing.T) {
	store, api := terraformStore(), &askedAPI{Renderer: terraformAPI{wiki: "public"}}
	b := builder(store, api)
	pv := "packages/pkg_prov/versions/1.0.0"
	pages := []string{pv + "/provider-docs", pv + "/provider-docs/overview/index", pv + "/provider-docs/resources/item"}
	docsAsked := func(paths []string) (n int) {
		for _, p := range paths {
			if strings.Contains(p, "/provider-docs") || strings.Contains(p, "/module-views/") {
				n++
			}
		}
		return n
	}
	run(t, b, reg(true, true))
	if n := docsAsked(api.take()); n != 4 {
		t.Fatalf("the first run read %d documents of the documentation, want 4 (an index, two pages, a view)", n)
	}

	// The package renders again (a new finding, a new version): its render reads nothing of the documentation, which stays.
	store.Packages[catalogue.PackageKey{Format: "terraform", Name: "acme/inventory"}] = catalogue.Facts{Content: "p2"}
	run(t, b, reg(true, true))
	asked := api.take()
	if !slices.Contains(asked, "/api/v1/packages/pkg_prov") || docsAsked(asked) != 0 {
		t.Fatalf("the package's render asked %v", asked)
	}
	docs := store.Raw(regID)
	for _, p := range pages {
		if _, ok := docs[p]; !ok {
			t.Errorf("%s was lost by the package's render", p)
		}
	}

	// The set changes (a remote fetched more pages): the set renders, the package does not.
	store.TerraformDocs["acme/inventory"] = map[string]string{"1.0.0": "d2"}
	run(t, b, reg(true, true))
	asked = api.take()
	if slices.Contains(asked, "/api/v1/packages/pkg_prov") || slices.Contains(asked, "/api/v1/packages/pkg_mod/versions/1.0.0/module-views/examples/basic") ||
		docsAsked(asked) != 3 {
		t.Fatalf("the set's render asked %v, want the provider's index and its two pages without the package", asked)
	}

	// The set is gone (its version deleted): its pages go with it, the module's view stays.
	delete(store.TerraformDocs, "acme/inventory")
	run(t, b, reg(true, true))
	docs = store.Raw(regID)
	for _, p := range pages {
		if _, ok := docs[p]; ok {
			t.Errorf("%s is held after its set is gone", p)
		}
	}
	if _, ok := docs["packages/pkg_mod/versions/1.0.0/module-views/examples/basic"]; !ok {
		t.Error("the module's view went with the provider's set")
	}
}
