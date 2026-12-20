package ollama

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/ollama/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// The answers recorded on 2026-12-18 (testdata): ollama.com's tags pages of glm-5.4 and llama3.2, trimmed to the table of tags; the
// manifest of glm-5.4:cloud as registry.ollama.ai answers it, 264 bytes, and its config, 302 bytes, which names the host it runs at.
func readTestdata(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// siteUpstream answers the requests of a lookup from maps and records them: Get by URL, Document by path. A URL it does not know answers
// 404, as ollama.com answers the page of an unknown model and the registry an unknown blob.
type siteUpstream struct {
	base   string
	pages  map[string]*discover.Response
	docs   map[string][]byte
	getErr error
	asked  *[]string
}

func (u siteUpstream) Base() *url.URL          { b, _ := url.Parse(u.base); return b }
func (siteUpstream) Settings() json.RawMessage { return nil }
func (siteUpstream) RepositoryID() int64       { return 1 }
func (siteUpstream) Artifact(context.Context, string, int64) ([]byte, bool, error) {
	return nil, false, nil
}

func (u siteUpstream) Get(_ context.Context, target *url.URL, _ string, _ int64) (*discover.Response, error) {
	*u.asked = append(*u.asked, "GET "+target.String())
	if u.getErr != nil {
		return nil, u.getErr
	}
	if r, ok := u.pages[target.String()]; ok {
		return r, nil
	}
	return &discover.Response{Status: http.StatusNotFound}, nil
}

func (u siteUpstream) Document(_ context.Context, path, _ string) ([]byte, bool, error) {
	*u.asked = append(*u.asked, "DOC "+path)
	b, ok := u.docs[path]
	return b, ok, nil
}

const (
	glmPage    = "https://ollama.com/library/glm-5.4/tags"
	llamaPage  = "https://ollama.com/library/llama3.2/tags"
	glmConfig  = "https://registry.ollama.ai/v2/library/glm-5.4/blobs/sha256:c928addf866ee7382e1031de6347496c25b849b86defbd91218b75ea98954916"
	ollamaBase = "https://registry.ollama.ai/"
)

// TestR_OLL_016_ATagsPageListsTheModelsOwnTags: of ollama.com's tags page only the links to a tag of the model itself are read, each tag
// folded and once, in the page's order; the link to the model's own page, a link to another model and a text that is no tag are not.
// Microseconds; the two pages of 2 and 6 KB.
func TestR_OLL_016_ATagsPageListsTheModelsOwnTags(t *testing.T) {
	tagsOfPage := func(page []byte, name string) (tags []string) {
		for _, r := range tagsOfPage(page, name) {
			tags = append(tags, r.Tag)
		}
		return tags
	}
	if got := tagsOfPage(readTestdata(t, "ollama-com-glm-5.4-tags.html"), "library/glm-5.4"); !slices.Equal(got, []string{"cloud"}) {
		t.Errorf("glm-5.4's tags = %v, want [cloud]", got)
	}
	llama := readTestdata(t, "ollama-com-llama3.2-tags.html")
	if got, want := tagsOfPage(llama, "library/llama3.2"), []string{"latest", "1b", "3b", "1b-instruct-q2_k"}; !slices.Equal(got, want) {
		t.Errorf("llama3.2's tags = %v, want %v", got, want)
	}
	if got := tagsOfPage(llama, "library/llama3"); len(got) != 0 {
		t.Errorf("another model's tags on llama3.2's page = %v, want none", got)
	}
	page := []byte(`<a href="/jmorgan/Llama3.2:Q4_K_M">` + `<a href="/jmorgan/llama3.2:bad tag">` + `<a href="/jmorgan/llama3.2:q4_k_m">` + `<a href="/jmorgan/llama3.2">`)
	if got := tagsOfPage(page, "jmorgan/llama3.2"); !slices.Equal(got, []string{"q4_k_m"}) {
		t.Errorf("a namespace's model = %v, want [q4_k_m]", got)
	}
	if u := tagsPageURL("jmorgan/llama3.2"); u.String() != "https://ollama.com/jmorgan/llama3.2/tags" {
		t.Errorf("the page of a namespace's model is %s", u)
	}
}

// TestR_OLL_016_ALookupByNameReadsTheTagsOllamaComLists: at the preset `ollama`, a name without a tag lists the tags of its page on
// ollama.com; latest is read for its size where the page lists it, a tag the page names as a cloud model is read with its config and
// flagged without a size, every other listed tag is read within the budget or has the page's rounded size. A page that cannot be read, or
// lists nothing, leaves the tags the lookup before kept (Q-OLL-76), and without them the lookup of latest; a typed tag reads its manifest
// alone; Hugging Face's preset reads no page. Microseconds; the recorded answers above, no network.
func TestR_OLL_016_ALookupByNameReadsTheTagsOllamaComLists(t *testing.T) {
	cloudManifest, cloudConfig := readTestdata(t, "registry-ollama-glm-5.4-cloud.json"), readTestdata(t, "registry-ollama-glm-5.4-cloud-config.json")
	cfg, layers := model("1b")
	latest := manifestOf(cfg, layers)
	latestSize := int64(len(cfg.data) + len(layers[0].data) + len(layers[1].data))
	html := func(b []byte) *discover.Response { return &discover.Response{Status: http.StatusOK, Body: b} }
	pages := map[string]*discover.Response{
		glmPage:   html(readTestdata(t, "ollama-com-glm-5.4-tags.html")),
		llamaPage: html(readTestdata(t, "ollama-com-llama3.2-tags.html")),
		glmConfig: html(cloudConfig),
	}
	docs := map[string][]byte{
		TagPath("library/glm-5.4", "cloud"):   cloudManifest,
		TagPath("library/llama3.2", "latest"): latest,
		TagPath("library/llama3.2", "1b"):     latest,
	}
	f := New()
	tw := newTwin()
	f.Bind(formattest.NewHost(f, formattest.HostOptions{Class: formats.Remote, Data: tw}), nil, nil)
	cat := f.Remote().(formats.Catalogue)
	lookup := func(t *testing.T, u siteUpstream, name, filter string) (discover.PackageInfo, []string) {
		t.Helper()
		var asked []string
		u.asked = &asked
		if u.base == "" {
			u.base = ollamaBase
		}
		if u.pages == nil {
			u.pages, u.docs = pages, docs
		}
		p, err := cat.Package(context.Background(), u, name, discover.VersionsRequest{Limit: 100, Filter: filter, Lookup: true})
		if err != nil {
			t.Fatal(err)
		}
		return p, asked
	}
	byTag := func(p discover.PackageInfo) map[string]discover.VersionFacts {
		out := map[string]discover.VersionFacts{}
		for _, v := range p.Versions {
			out[v.Version] = v
		}
		return out
	}

	t.Run("a cloud model, the one tag of its page", func(t *testing.T) {
		p, asked := lookup(t, siteUpstream{}, "glm-5.4", "")
		v := byTag(p)["cloud"]
		if !p.Found || len(p.Versions) != 1 || v.Size != 0 || !slices.Equal(v.Flags, []string{flagCloud}) || v.Digest == "" {
			t.Fatalf("versions = %+v, want cloud flagged, without a size", p.Versions)
		}
		if want := []string{"GET " + glmPage, "DOC " + TagPath("library/glm-5.4", "cloud"), "GET " + glmConfig}; !slices.Equal(asked, want) {
			t.Errorf("asked %v, want %v: no latest, which the page does not list", asked, want)
		}
	})
	t.Run("a model of many tags", func(t *testing.T) {
		p, asked := lookup(t, siteUpstream{}, "ollama.com/library/llama3.2", "")
		got := byTag(p)
		if len(got) != 4 || got["latest"].Size != latestSize || got["3b"].Size != 0 || got["3b"].SizeApprox != 2e9 || got["3b"].Digest != "" ||
			len(got["3b"].Flags) != 0 {
			t.Fatalf("versions = %+v, want the four tags, latest with its size, 3b, which the registry lacks, with the page's", p.Versions)
		}
		tag := func(t string) string { return "DOC " + TagPath("library/llama3.2", t) }
		if want := []string{"GET " + llamaPage, tag("latest"), tag("1b"), tag("3b"), tag("1b-instruct-q2_k")}; !slices.Equal(asked, want) {
			t.Errorf("asked %v, want %v", asked, want)
		}
	})
	t.Run("a filter that is a listed tag reads that tag", func(t *testing.T) {
		p, asked := lookup(t, siteUpstream{}, "llama3.2", "1b")
		got := byTag(p)
		if got["1b"].Size != latestSize || len(got) != 2 {
			t.Fatalf("versions = %+v, want 1b with its size and 1b-instruct-q2_k", p.Versions)
		}
		if slices.Contains(asked, "DOC "+TagPath("library/llama3.2", "latest")) {
			t.Errorf("asked %v: latest is not read for a filter", asked)
		}
	})
	unreadable := []siteUpstream{
		{pages: map[string]*discover.Response{llamaPage: {Status: http.StatusServiceUnavailable}}, docs: docs},
		{pages: map[string]*discover.Response{llamaPage: html([]byte("<html>no tags</html>"))}, docs: docs},
		{getErr: errors.New("connection refused"), pages: pages, docs: docs},
	}
	t.Run("a page that cannot be read leaves what the last lookup kept", func(t *testing.T) {
		for _, u := range unreadable {
			if p, _ := lookup(t, u, "llama3.2", ""); len(p.Versions) != 4 || p.Unlisted {
				t.Errorf("versions = %+v, unlisted %v; want the four tags the lookup before kept", p.Versions, p.Unlisted)
			}
		}
	})
	t.Run("a page that cannot be read leaves the lookup of latest", func(t *testing.T) {
		for _, u := range unreadable {
			_ = tw.ForgetListedTags(t.Context(), 1, "library/llama3.2")
			p, asked := lookup(t, u, "llama3.2", "")
			if len(p.Versions) != 1 || p.Versions[0].Version != "latest" || p.Versions[0].Size != latestSize {
				t.Errorf("versions = %+v, want latest", p.Versions)
			}
			if asked[len(asked)-1] != "DOC "+TagPath("library/llama3.2", "latest") {
				t.Errorf("asked %v, want latest last", asked)
			}
		}
		if p, _ := lookup(t, siteUpstream{}, "no-such-model", ""); p.Found {
			t.Errorf("an unknown model, whose page answers 404 and the registry has no latest: %+v", p)
		}
	})
	t.Run("a typed tag reads its manifest alone", func(t *testing.T) {
		p, asked := lookup(t, siteUpstream{}, "glm-5.4:cloud", "")
		if len(p.Versions) != 1 || !slices.Equal(p.Versions[0].Flags, []string{flagCloud}) || p.Versions[0].Size != 0 {
			t.Fatalf("versions = %+v, want cloud flagged", p.Versions)
		}
		if want := []string{"DOC " + TagPath("library/glm-5.4", "cloud"), "GET " + glmConfig}; !slices.Equal(asked, want) {
			t.Errorf("asked %v, want %v: no page", asked, want)
		}
	})
	t.Run("Hugging Face's preset reads no page", func(t *testing.T) {
		_, asked := lookup(t, siteUpstream{base: "https://huggingface.co/"}, "hf.co/bartowski/Llama-3.2-1B-Instruct-GGUF", "")
		if want := []string{"DOC " + TagPath("bartowski/llama-3.2-1b-instruct-gguf", "latest")}; !slices.Equal(asked, want) {
			t.Errorf("asked %v, want %v", asked, want)
		}
	})
	t.Run("a held cloud model has no size", func(t *testing.T) {
		sum, _ := ParseDigest(digest(cloudManifest))
		tw.holdTag("library/glm-5.4", rows.HeldTag{Tag: "cloud", Digest: sum, ContentSize: int64(len(cloudConfig))})
		p, _ := lookup(t, siteUpstream{pages: map[string]*discover.Response{glmConfig: html(cloudConfig)}, docs: docs}, "glm-5.4", "")
		if len(p.Versions) != 1 || p.Versions[0].Size != 0 || !slices.Equal(p.Versions[0].Flags, []string{flagCloud}) {
			t.Errorf("versions = %+v, want the held cloud tag flagged, without its 302 bytes", p.Versions)
		}
	})
}

// TestR_OLL_016_ACloudModelIsReadFromItsConfig: a config that names remote_host is a cloud model's, its host as a person reads it; a
// config without one, or no JSON object, is none. Microseconds.
func TestR_OLL_016_ACloudModelIsReadFromItsConfig(t *testing.T) {
	c, ok := cloudOf(readTestdata(t, "registry-ollama-glm-5.4-cloud-config.json"))
	if !ok || c.Host != "ollama.com" || c.Model != "glm-5.4" {
		t.Errorf("glm-5.4:cloud's config = %+v %v, want ollama.com glm-5.4", c, ok)
	}
	for _, cfg := range []string{`{"model_format":"gguf"}`, `{"remote_host":"  "}`, `[]`, ``} {
		if c, ok := cloudOf([]byte(cfg)); ok {
			t.Errorf("cloudOf(%s) = %+v, want none", cfg, c)
		}
	}
}
