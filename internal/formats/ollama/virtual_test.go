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
// nothing: it builds the probe of the name's package document through the format's remote adapter, records its URL, and calls the name
// served when the upstream serves that URL. The check reads nothing else (Q-OLL-75).
type probingResolver struct {
	proceedResolver
	served map[string]bool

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
	r.ask(req.URL.String())
	if r.served[strings.TrimPrefix(req.URL.String(), "https://registry.ollama.ai/v2/")] {
		refusal := errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "The name is served by a remote member.")
		return formats.ShadowOutcome{Code: errs.CodeShadowsRemotePackage, Refusal: refusal}, nil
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
		{"team/qwen", "8b", http.StatusCreated, []string{"team/qwen/manifests/8b", "team/qwen/manifests/latest"}},
		{"team/qwen", "1b", http.StatusCreated, nil},
	} {
		rs.asked = nil
		if got := pushOf(t, h, c.name, c.tag); got != c.code {
			t.Errorf("push %s:%s: %d, want %d", c.name, c.tag, got, c.code)
		}
		var want []string
		for _, p := range c.asked {
			want = append(want, "https://registry.ollama.ai/v2/"+p)
		}
		if !slices.Equal(rs.asked, want) {
			t.Errorf("push %s:%s asked %v, want %v", c.name, c.tag, rs.asked, c.asked)
		}
	}
}

// switchedResolver refuses every shadowing check once refuse is set.
type switchedResolver struct {
	proceedResolver
	refuse bool
}

func (r *switchedResolver) ShadowCheck(context.Context, *formats.Request, string) (formats.ShadowOutcome, error) {
	if !r.refuse {
		return formats.ShadowOutcome{Proceed: true}, nil
	}
	return formats.ShadowOutcome{Refusal: errs.E(errs.Forbidden, errs.CodeShadowsRemotePackage, "The name is served by a remote member.")}, nil
}

// TestR_REPO_048_AModelBesideACopiedOne: a name held only as a copy of an upstream's tag (R-REPO-048): the same model pushed again asks no
// shadowing check; a new tag and another model under the copied tag are its first own version and are refused where the check refuses;
// the moved tag that passes ends the copy's mark, and the next push asks nothing. Milliseconds; models of a few bytes.
func TestR_REPO_048_AModelBesideACopiedOne(t *testing.T) {
	res := &switchedResolver{}
	o := hostOptions()
	o.Resolver = res
	h := formattest.NewHost(New(), o)
	const name = "team/llama"
	if err := pushModel(name, "latest", "copied")(h); err != nil {
		t.Fatal(err)
	}
	h.MarkUpstream()
	push := func(refuse bool, tag, seed string, passes bool) {
		t.Helper()
		res.refuse = refuse
		if err := pushModel(name, tag, seed)(h); (err == nil) != passes || err != nil && !strings.Contains(err.Error(), ": 403 ") {
			t.Fatalf("the push of %s as %s: %v, passes: %t", seed, tag, err, passes)
		}
	}
	push(true, "latest", "copied", true)
	push(true, "3b", "own", false)
	push(true, "latest", "own", false)
	push(false, "latest", "own", true)
	push(true, "3b", "own", true)
}
