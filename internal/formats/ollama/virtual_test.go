package ollama

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// TestR_REPO_048_TheShadowingProbeOfAnOllamaRemoteAsksForTheReferenceThePushNames: the package document of a name, which only the
// shadowing check's probe asks a remote for, is the upstream's manifest of the tag or the digest the push's check names, and of `latest`
// for a check that names none (a configuration change's); a path outside the layout still names no upstream address. Microseconds.
func TestR_REPO_048_TheShadowingProbeOfAnOllamaRemoteAsksForTheReferenceThePushNames(t *testing.T) {
	up, _ := url.Parse("https://registry.ollama.ai/")
	rc := formats.RemoteContext{Upstream: up}
	f := New()
	doc, ok := f.PackageDocumentPath("Library/Llama3.2")
	if !ok {
		t.Fatal("no package document")
	}
	d := digest([]byte("a manifest"))
	for _, c := range []struct {
		ctx  context.Context
		want string
	}{
		{withShadowRef(t.Context(), "8B-Instruct"), "https://registry.ollama.ai/v2/library/llama3.2/manifests/8b-instruct"},
		{withShadowRef(t.Context(), d), "https://registry.ollama.ai/v2/library/llama3.2/manifests/" + d},
		{t.Context(), "https://registry.ollama.ai/v2/library/llama3.2/manifests/latest"},
	} {
		req, err := remoteAdapter{f: f}.UpstreamRequest(c.ctx, rc, doc, "")
		if err != nil {
			t.Fatal(err)
		}
		if got := req.URL.String(); got != c.want || req.Method != http.MethodGet {
			t.Errorf("probe %s %s, want GET %s", req.Method, got, c.want)
		}
		if req.Header.Get("Accept") != acceptManifests {
			t.Errorf("Accept %q", req.Header.Get("Accept"))
		}
	}
	for _, p := range []string{"library/llama3.2", "library/llama3.2/_blobs", "Library/llama3.2/_tags"} {
		if _, err := (remoteAdapter{f: f}).UpstreamRequest(t.Context(), rc, formats.Path{Path: p}, ""); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s: %v, want not found", p, err)
		}
	}
}

// probingResolver answers the shadowing check as the virtual engine does for one remote member of the preset `ollama` that holds
// nothing: it builds the probe of the name's package document through the format's remote adapter and calls the name served when the
// upstream serves that URL; where it does not, it reads the list page the adapter names (proxy's probeList), answered from pages by URL
// and 404 for any other, and takes the adapter's verdict. An undetermined verdict refuses as the engine does for a writer without manage.
type probingResolver struct {
	proceedResolver
	served map[string]bool
	pages  map[string]*discover.Response

	mu    sync.Mutex
	asked []string
}

func (r *probingResolver) ShadowCheck(ctx context.Context, _ *formats.Request, name string) (formats.ShadowOutcome, error) {
	f := New()
	ra := remoteAdapter{f: f}
	doc, _ := f.PackageDocumentPath(name)
	up, _ := url.Parse(ollamaBase)
	rc := formats.RemoteContext{Upstream: up}
	req, err := ra.UpstreamRequest(ctx, rc, doc, "")
	if err != nil {
		return formats.ShadowOutcome{}, err
	}
	u := strings.TrimPrefix(req.URL.String(), "https://registry.ollama.ai/v2/")
	r.ask(u)
	verdict := formats.ShadowNotServed
	if r.served[u] {
		verdict = formats.ShadowServed
	} else if page, ok := ra.ShadowList(ctx, rc, doc); ok {
		r.ask(page.URL.String())
		res := r.pages[page.URL.String()]
		if res == nil {
			res = &discover.Response{Status: http.StatusNotFound}
		}
		verdict = ra.ReadShadowList(rc, doc, res.Status, res.Body)
	}
	switch verdict {
	case formats.ShadowServed:
		refusal := errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "The name is served by a remote member.")
		return formats.ShadowOutcome{Code: errs.CodeShadowsRemotePackage, Refusal: refusal}, nil
	case formats.ShadowUndetermined:
		refusal := errs.E(errs.Unavailable, errs.CodeShadowCheckUnavailable, "Whether a remote serves the name could not be determined.")
		return formats.ShadowOutcome{Code: errs.CodeShadowCheckUnavailable, Undetermined: true, Refusal: refusal}, nil
	}
	return formats.ShadowOutcome{Proceed: true}, nil
}

func (r *probingResolver) ask(u string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, u)
}

// pushOf pushes a model of a few bytes as name:tag into the host and returns the status.
func pushOf(t *testing.T, h *formattest.Host, name, tag string) int {
	t.Helper()
	cfg, layers := model(name + tag)
	putBlobs(h, name, append([]blob{cfg}, layers...)...)
	r, err := pushManifest(h, name, tag, TypeModel, manifestOf(cfg, layers))
	if err != nil {
		t.Fatal(err)
	}
	return r.Code
}

// TestR_REPO_048_AModelWithoutLatestIsSeenByThePushedTag: the first push of a name asks the remote member for the tag it names and then
// for `latest`, so a push of a tag the upstream serves of a model without `latest` is refused, as is a new tag of a model with `latest`,
// and a name the upstream serves under neither is taken. A later tag of a held name asks nothing. Bytes of data, milliseconds.
func TestR_REPO_048_AModelWithoutLatestIsSeenByThePushedTag(t *testing.T) {
	rs := &probingResolver{served: map[string]bool{
		"library/qwen/manifests/8b":         true, // a model without `latest`
		"library/llama3.2/manifests/latest": true,
	}}
	o := hostOptions()
	o.Resolver = rs
	h := formattest.NewHost(New(), o)
	bind(h)
	for _, c := range []struct {
		name, tag string
		code      int
		asked     []string
	}{
		{"library/qwen", "8B", http.StatusForbidden, []string{"library/qwen/manifests/8b"}},
		{"library/llama3.2", "mine", http.StatusForbidden, []string{"library/llama3.2/manifests/mine", "library/llama3.2/manifests/latest"}},
		{"library/llama3.2", "latest", http.StatusForbidden, []string{"library/llama3.2/manifests/latest"}},
		{"team/qwen", "8b", http.StatusCreated, []string{"team/qwen/manifests/8b", "team/qwen/manifests/latest", "https://ollama.com/team/qwen/tags"}},
		{"team/qwen", "1b", http.StatusCreated, nil},
	} {
		rs.asked = nil
		if got := pushOf(t, h, c.name, c.tag); got != c.code {
			t.Errorf("push %s:%s: %d, want %d", c.name, c.tag, got, c.code)
		}
		if !slices.Equal(rs.asked, c.asked) {
			t.Errorf("push %s:%s asked %v, want %v", c.name, c.tag, rs.asked, c.asked)
		}
	}
}

// TestR_REPO_048_AModelOllamaComListsIsSeenByItsTagsPage: at the preset `ollama`, a first push of a name whose pushed tag and `latest`
// the registry does not serve reads the model's tags page on ollama.com, once, after both manifests (Q-OLL-69): glm-5.4, whose one tag is
// `cloud`, is refused under any other tag; a 404 and a page that lists no tag of the name take the name (Q-OLL-70); a page that answers
// 500 refuses with 503 shadow_check_unavailable; a name whose manifest is served reads no page. The recorded page of 2 KB, models of a
// few bytes; milliseconds.
func TestR_REPO_048_AModelOllamaComListsIsSeenByItsTagsPage(t *testing.T) {
	glm := readTestdata(t, "ollama-com-glm-5.4-tags.html")
	rs := &probingResolver{
		served: map[string]bool{"library/qwen/manifests/8b": true},
		pages: map[string]*discover.Response{
			glmPage:                               {Status: http.StatusOK, Body: glm},
			"https://ollama.com/team/other/tags":  {Status: http.StatusOK, Body: glm}, // a page that links glm-5.4's tags, none of its own
			"https://ollama.com/team/broken/tags": {Status: http.StatusInternalServerError},
		},
	}
	o := hostOptions()
	o.Resolver = rs
	h := formattest.NewHost(New(), o)
	bind(h)
	for _, c := range []struct {
		name, tag string
		code      int
		asked     []string
	}{
		{"library/glm-5.4", "mytag", http.StatusForbidden, []string{"library/glm-5.4/manifests/mytag", "library/glm-5.4/manifests/latest", glmPage}},
		{"library/glm-5.4", "latest", http.StatusForbidden, []string{"library/glm-5.4/manifests/latest", glmPage}},
		{"library/qwen", "8b", http.StatusForbidden, []string{"library/qwen/manifests/8b"}},
		{"team/fresh", "v1", http.StatusCreated, []string{"team/fresh/manifests/v1", "team/fresh/manifests/latest", "https://ollama.com/team/fresh/tags"}},
		{"team/other", "v1", http.StatusCreated, []string{"team/other/manifests/v1", "team/other/manifests/latest", "https://ollama.com/team/other/tags"}},
		{"team/broken", "v1", http.StatusServiceUnavailable, []string{"team/broken/manifests/v1", "team/broken/manifests/latest", "https://ollama.com/team/broken/tags"}},
	} {
		rs.asked = nil
		if got := pushOf(t, h, c.name, c.tag); got != c.code {
			t.Errorf("push %s:%s: %d, want %d", c.name, c.tag, got, c.code)
		}
		if !slices.Equal(rs.asked, c.asked) {
			t.Errorf("push %s:%s asked %v, want %v", c.name, c.tag, rs.asked, c.asked)
		}
	}
}

// TestR_OLL_016_TheShadowingCheckReadsTheTagsPageOnlyAtThePresetAndInTheRoundOfLatest: the page the shadowing check reads is the lookup's
// (Q-OLL-69): ollama.com's tags page of the name, as HTML, within the lookup's bound, named only at the preset `ollama`, only for the
// package document and only in the round of `latest`, which ends a push's check and is a configuration change's only one. Of the answer,
// a page linking a tag of the name serves it; a 404 and a page linking none do not (Q-OLL-70); any other status is undetermined.
// Microseconds; the two recorded pages of 2 and 6 KB.
func TestR_OLL_016_TheShadowingCheckReadsTheTagsPageOnlyAtThePresetAndInTheRoundOfLatest(t *testing.T) {
	ra := remoteAdapter{f: New()}
	at := func(u string) formats.RemoteContext {
		up, _ := url.Parse(u)
		return formats.RemoteContext{Upstream: up}
	}
	doc := formats.Path{Path: "library/glm-5.4/_tags"}
	page, ok := ra.ShadowList(t.Context(), at(ollamaBase), doc)
	if !ok || page.URL.String() != glmPage || page.Accept != "text/html" || page.MaxBody != maxTagsPageBytes {
		t.Errorf("the page at the preset: %+v, %v; want %s as HTML within %d bytes", page, ok, glmPage, maxTagsPageBytes)
	}
	if _, ok := ra.ShadowList(withShadowRef(t.Context(), "latest"), at(ollamaBase), doc); !ok {
		t.Error("a push of latest reads no page")
	}
	for _, c := range []struct {
		name string
		ctx  context.Context
		rc   formats.RemoteContext
		doc  formats.Path
	}{
		{"the round of the pushed tag", withShadowRef(t.Context(), "mytag"), at(ollamaBase), doc},
		{"the round of the pushed digest", withShadowRef(t.Context(), digest([]byte("m"))), at(ollamaBase), doc},
		{"Hugging Face's preset", t.Context(), at("https://hf.co/"), formats.Path{Path: "bartowski/smollm2/_tags"}},
		{"a registry of no preset", t.Context(), at("https://models.example.org/"), doc},
		{"a tag, which is no package document", t.Context(), at(ollamaBase), formats.Path{Path: "library/glm-5.4/_tags/cloud"}},
	} {
		if p, ok := ra.ShadowList(c.ctx, c.rc, c.doc); ok {
			t.Errorf("%s names the page %v", c.name, p.URL)
		}
	}
	glm, llama := readTestdata(t, "ollama-com-glm-5.4-tags.html"), readTestdata(t, "ollama-com-llama3.2-tags.html")
	rc := at(ollamaBase)
	for _, c := range []struct {
		name   string
		doc    string
		status int
		body   []byte
		want   formats.ShadowVerdict
	}{
		{"glm-5.4's page", "library/glm-5.4/_tags", http.StatusOK, glm, formats.ShadowServed},
		{"llama3.2's page", "library/llama3.2/_tags", http.StatusOK, llama, formats.ShadowServed},
		{"a page that links another model's tags", "library/qwen/_tags", http.StatusOK, glm, formats.ShadowNotServed},
		{"a page without a link", "library/glm-5.4/_tags", http.StatusOK, []byte("<html></html>"), formats.ShadowNotServed},
		{"404", "library/glm-5.4/_tags", http.StatusNotFound, nil, formats.ShadowNotServed},
		{"500", "library/glm-5.4/_tags", http.StatusInternalServerError, nil, formats.ShadowUndetermined},
		{"a redirect", "library/glm-5.4/_tags", http.StatusMovedPermanently, nil, formats.ShadowUndetermined},
		{"410", "library/glm-5.4/_tags", http.StatusGone, nil, formats.ShadowUndetermined},
	} {
		if got := ra.ReadShadowList(rc, formats.Path{Path: c.doc}, c.status, c.body); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}
