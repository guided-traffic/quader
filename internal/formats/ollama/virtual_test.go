package ollama

import (
	"net/url"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_REPO_048_TheShadowingProbeOfAnOllamaRemoteAsksForLatest: the package document of a name, which only the shadowing check's probe
// asks a remote for, is the upstream's manifest of `latest`, so that a push through a virtual repository of a name a remote member's
// upstream serves is seen; a path outside the layout still names no upstream address. Microseconds.
func TestR_REPO_048_TheShadowingProbeOfAnOllamaRemoteAsksForLatest(t *testing.T) {
	up, _ := url.Parse("https://registry.ollama.ai/")
	rc := formats.RemoteContext{Upstream: up}
	f := New()
	doc, ok := f.PackageDocumentPath("Library/Llama3.2")
	if !ok {
		t.Fatal("no package document")
	}
	req, err := remoteAdapter{f: f}.UpstreamRequest(t.Context(), rc, doc, "")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := req.URL.String(), "https://registry.ollama.ai/v2/library/llama3.2/manifests/latest"; got != want || req.Method != "GET" {
		t.Errorf("probe %s %s, want GET %s", req.Method, got, want)
	}
	if req.Header.Get("Accept") != acceptManifests {
		t.Errorf("Accept %q", req.Header.Get("Accept"))
	}
	for _, p := range []string{"library/llama3.2", "library/llama3.2/_blobs", "Library/llama3.2/_tags"} {
		if _, err := (remoteAdapter{f: f}).UpstreamRequest(t.Context(), rc, formats.Path{Path: p}, ""); errs.KindOf(err) != errs.NotFound {
			t.Errorf("%s: %v, want not found", p, err)
		}
	}
}
