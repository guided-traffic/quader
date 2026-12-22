package vsx

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// factOf is the value of a verdict's fact, "" where it has none.
func factOf(v formats.ProbeVerdict, name string) string {
	for _, f := range v.Facts {
		if f.Name == name {
			return f.Value
		}
	}
	return ""
}

// TestR_VSX_017_TheHintsNameAMistypedAddress: a host of the Visual Studio Marketplace, an editor's gallery address, a 429 with the limit
// and when to try again, and a web page or a missing api/version each fail the stage Format with the format's hint, naming the address; the
// registry's version, a refusal and a server's failure give none (R-VSX-017). Microseconds; bodies of a few dozen bytes.
func TestR_VSX_017_TheHintsNameAMistypedAddress(t *testing.T) {
	page := []byte(`<!DOCTYPE html><html><head><title>Open VSX</title></head><body></body></html>`)
	limited := http.Header{"X-Ratelimit-Limit": {"10800"}, "Retry-After": {"42"}}
	for _, c := range []struct {
		name   string
		a      formats.ProbeAnswer
		code   string
		naming []string
	}{
		{
			"the Marketplace",
			formats.ProbeAnswer{Address: "https://marketplace.visualstudio.com/api/version", Status: http.StatusNotFound, Body: page},
			HintMarketplace,
			[]string{"marketplace.visualstudio.com"},
		},
		{
			"the Marketplace's asset host",
			formats.ProbeAnswer{Address: "https://ms-python.gallery.vsassets.io/api/version", Status: http.StatusOK},
			HintMarketplace,
			[]string{"ms-python.gallery.vsassets.io"},
		},
		{
			"an editor's gallery address",
			formats.ProbeAnswer{Address: "https://open-vsx.org/vscode/gallery/api/version", Status: http.StatusNotFound},
			HintGalleryAddress,
			[]string{"https://open-vsx.org/vscode/gallery/"},
		},
		{
			"429",
			formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusTooManyRequests, Header: limited},
			HintRateLimited,
			[]string{"10800", "42 seconds"},
		},
		{
			"a web page with 200",
			formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusOK, ContentType: "text/html", Body: page},
			HintNotRegistry,
			[]string{kitUpstream},
		},
		{
			"404",
			formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusNotFound, ContentType: "application/json", Body: []byte(`{"error":"Not Found"}`)},
			HintNotRegistry,
			[]string{kitUpstream},
		},
		{"the registry's version", formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"version":"v1.5.0"}`)}, "", nil},
		{"a refusal", formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusForbidden, ContentType: "text/html", Body: page}, "", nil},
		{"a failure", formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusBadGateway}, "", nil},
	} {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		if h.Code != c.code || ok != (c.code != "") {
			t.Errorf("%s: hint %q (%v), want %q", c.name, h.Code, ok, c.code)
			continue
		}
		for _, w := range c.naming {
			if !strings.Contains(h.Message, w) {
				t.Errorf("%s: %q does not name %s", c.name, h.Message, w)
			}
		}
	}
}

// TestR_VSX_017_TheRegistryStageAsksTheRegistryItself: the stage registry names the release api/version answers and fails an answer that
// names none with vsx_registry_unreadable; then it asks api/-/search?size=1 with the remote's credential (Q-VSX-113): Open VSX's page
// passes and names how many extensions the registry lists, a Quader repository that does not exist fails with vsx_registry_absent, a
// refused or missing credential with vsx_registry_refused, a 429 with the rate limit, a web page and an answer of another shape with
// vsx_registry_unreadable (R-VSX-017). Microseconds; answers of a few hundred bytes.
func TestR_VSX_017_TheRegistryStageAsksTheRegistryItself(t *testing.T) {
	ctx := context.Background()
	search := func(status int, ct, body string) func(context.Context, string, io.Writer) (formats.ProbeAnswer, error) {
		return func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
			if p != "api/-/search?size=1" {
				t.Errorf("the stage asked %s", p)
			}
			_, err := w.Write([]byte(body))
			return formats.ProbeAnswer{
				Address: "https://open-vsx.org/api/-/search", Status: status, ContentType: ct,
				Header: http.Header{"Content-Type": {ct}}, Body: []byte(body),
			}, err
		}
	}
	// open-vsx.org's page of its search, in the shape the catalogue's tests record [V-live].
	page := `{"offset":0,"totalSize":5123,"extensions":[{"namespace":"redhat","name":"vscode-yaml","version":"1.18.0"}]}`
	pass := search(http.StatusOK, "application/json", page)
	for body, want := range map[string]string{`{"version":"v1.5.0-ef.1"}`: "v1.5.0-ef.1", `{"version":""}`: "", `{}`: "", `[]`: "", `v1.5.0`: ""} {
		v := remoteAdapter{}.ProbeStage(ctx, StageRegistry, formats.ProbeRun{Answer: formats.ProbeAnswer{
			Address: kitUpstream + pathVersion,
			Status:  http.StatusOK, Body: []byte(body),
		}, Fetch: pass})
		switch {
		case want != "" && (v.Code != "" || factOf(v, factRegistryVersion) != want || factOf(v, factListed) != "5123"):
			t.Errorf("%s: %+v, want a pass naming %s and 5123 extensions", body, v, want)
		case want == "" && v.Code != ReasonRegistryUnreadable:
			t.Errorf("%s: %+v, want %s", body, v, ReasonRegistryUnreadable)
		}
	}
	version := formats.ProbeAnswer{Address: kitUpstream + pathVersion, Status: http.StatusOK, Body: []byte(versionAnswer)}
	for _, c := range []struct {
		name, code, listed string
		fetch              func(context.Context, string, io.Writer) (formats.ProbeAnswer, error)
	}{
		{"an empty registry", "", "0", search(http.StatusOK, "application/json", `{"offset":0,"totalSize":0,"extensions":[]}`)},
		{"a Quader repository that does not exist", ReasonRegistryAbsent, "", search(http.StatusNotFound, "application/json",
			`{"error":"it/vsx-none does not exist.","code":"repository_not_found"}`)},
		{"a refused credential", ReasonRegistryRefused, "", search(http.StatusUnauthorized, "application/json",
			`{"error":"The credential is not valid.","code":"credentials_invalid"}`)},
		{"a credential without read", ReasonRegistryRefused, "", search(http.StatusForbidden, "application/json", `{"error":"forbidden"}`)},
		{"429", HintRateLimited, "", search(http.StatusTooManyRequests, "application/json", "")},
		{"a web page", ReasonRegistryUnreadable, "", search(http.StatusOK, "text/html", "<html></html>")},
		{"another shape", ReasonRegistryUnreadable, "", search(http.StatusOK, "application/json", `{"extensions":null}`)},
		{"a server's error", ReasonRegistryUnreadable, "", search(http.StatusBadGateway, "application/json", `{}`)},
	} {
		v := remoteAdapter{}.ProbeStage(ctx, StageRegistry, formats.ProbeRun{Answer: version, Fetch: c.fetch})
		if v.Code != c.code || v.Err != nil || factOf(v, factRegistryVersion) != registryVersion || factOf(v, factListed) != c.listed ||
			(c.code != "" && !strings.Contains(v.Message, "https://open-vsx.org/api/-/search")) {
			t.Errorf("%s: %+v, want the code %q and %q listed", c.name, v, c.code, c.listed)
		}
	}
}

// TestR_VSX_017_TheExtensionStageReadsOneDocument: the stage extension asks api/redhat/vscode-yaml through the test's client: its document
// passes with the newest version and the rate limit's headers; Open VSX's 404 passes with the extension not held (Q-VSX-67); a 429, a web
// page and another extension's document fail; a document past the remote's bound ends with Quader's refusal, marked with the bound
// (R-CUR-034). Microseconds; documents of a few hundred bytes, the bound's case a stream of 1 MiB chunks.
func TestR_VSX_017_TheExtensionStageReadsOneDocument(t *testing.T) {
	ctx := context.Background()
	doc := func(ns, name string) []byte {
		return vsxtest.Document(vsxtest.Object("https://open-vsx.org/", vsxtest.Spec{Namespace: ns, Name: name, Version: "1.18.0"}, nil, kitPublished))
	}
	answer := func(status int, ct string, body []byte, h http.Header) func(context.Context, string, io.Writer) (formats.ProbeAnswer, error) {
		return func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
			if p != "api/redhat/vscode-yaml" {
				t.Errorf("the stage asked %s", p)
			}
			if h == nil {
				h = http.Header{}
			}
			h.Set("Content-Type", ct)
			_, err := w.Write(body)
			return formats.ProbeAnswer{Address: "https://open-vsx.org/" + p, Status: status, ContentType: ct, Header: h, Body: body}, err
		}
	}
	limits := http.Header{"X-Ratelimit-Limit": {"10800"}, "X-Ratelimit-Remaining": {"10799"}}
	for _, c := range []struct {
		name                     string
		fetch                    func(context.Context, string, io.Writer) (formats.ProbeAnswer, error)
		code, held, latest, left string
	}{
		{"its document", answer(http.StatusOK, "application/json", doc("redhat", "vscode-yaml"), limits), "", "yes", "1.18.0", "10799"},
		{"Open VSX's 404", answer(http.StatusNotFound, "application/json", vsxtest.NotFoundJSON("redhat.vscode-yaml"), nil), "", "no", "", ""},
		{"429", answer(http.StatusTooManyRequests, "application/json", nil, http.Header{"Retry-After": {"3"}}), HintRateLimited, "", "", ""},
		{"a web page", answer(http.StatusNotFound, "text/html", []byte("<html></html>"), nil), ReasonExtensionUnreadable, "", "", ""},
		{"another extension's document", answer(http.StatusOK, "application/json", doc("acme", "other"), nil), ReasonExtensionUnreadable, "", "", ""},
	} {
		v := remoteAdapter{}.ProbeStage(ctx, StageExtension, formats.ProbeRun{Fetch: c.fetch})
		if v.Code != c.code || v.Err != nil || factOf(v, factHeld) != c.held || factOf(v, factLatest) != c.latest ||
			factOf(v, factRateLimitRemaining) != c.left || factOf(v, factExtensionAsked) != "redhat.vscode-yaml" {
			t.Errorf("%s: %+v, want the code %q, held %q, latest %q, remaining %q", c.name, v, c.code, c.held, c.latest, c.left)
		}
	}
	var refused error
	large := func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
		chunk := make([]byte, 1<<20)
		for {
			if _, err := w.Write(chunk); err != nil {
				refused = err
				return formats.ProbeAnswer{Address: "https://open-vsx.org/" + p, Status: http.StatusOK}, err
			}
		}
	}
	if v := (remoteAdapter{}).ProbeStage(ctx, StageExtension, formats.ProbeRun{Fetch: large}); v.Code != ReasonExtensionUnreadable {
		t.Errorf("a document past the bound: %+v, want %s", v, ReasonExtensionUnreadable)
	}
	if b, ok := errs.BoundOf(refused); !ok || b.Limit != maxAnswerBytes || !errors.Is(refused, errProbeDocumentBound) {
		t.Errorf("the read past the bound ended with %v (bound %+v, %v), want the mark of %d bytes", refused, b, ok, maxAnswerBytes)
	}
}

// TestR_VSX_017_TheRegistrationCarriesTheTest: the catalog's entry of vsx has the probe path api/version, the hint and the stages
// registry and extension (R-VSX-017). Microseconds.
func TestR_VSX_017_TheRegistrationCarriesTheTest(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(New())) // panics on a stage the catalog refuses
	e, ok := reg.Lookup(string(ID))
	if !ok {
		t.Fatal("vsx is not registered")
	}
	if e.ProbePath != pathVersion || e.Hint == nil || e.Stage == nil || !slices.Equal(e.Stages, []string{StageRegistry, StageExtension}) ||
		e.StageBodyBytes != maxFileDocBytes {
		t.Errorf("probe %q, stages %v bounded at %d (hint %v, stage %v), want api/version, registry and extension", e.ProbePath, e.Stages,
			e.StageBodyBytes, e.Hint != nil, e.Stage != nil)
	}
}
