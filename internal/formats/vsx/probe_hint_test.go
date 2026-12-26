package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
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
// and when to try again, a JSON 404 of the search (a Quader repository that is not there), and a web page or another missing search each
// fail the stage Format with the format's hint, naming the address; the search's page, a refusal and a server's failure give none
// (R-VSX-017, Q-VSX-109). Microseconds; bodies of a few dozen bytes.
func TestR_VSX_017_TheHintsNameAMistypedAddress(t *testing.T) {
	page := []byte(`<!DOCTYPE html><html><head><title>Open VSX</title></head><body></body></html>`)
	limited := http.Header{"X-Ratelimit-Limit": {"10800"}, "Retry-After": {"42"}}
	at := kitUpstream + pathSearch
	for _, c := range []struct {
		name   string
		a      formats.ProbeAnswer
		code   string
		naming []string
	}{
		{
			"the Marketplace",
			formats.ProbeAnswer{Address: "https://marketplace.visualstudio.com/" + pathSearch, Status: http.StatusNotFound, Body: page},
			HintMarketplace,
			[]string{"marketplace.visualstudio.com"},
		},
		{
			"the Marketplace's asset host",
			formats.ProbeAnswer{Address: "https://ms-python.gallery.vsassets.io/" + pathSearch, Status: http.StatusOK},
			HintMarketplace,
			[]string{"ms-python.gallery.vsassets.io"},
		},
		{
			"an editor's gallery address",
			formats.ProbeAnswer{Address: "https://open-vsx.org/vscode/gallery/" + pathSearch, Status: http.StatusNotFound},
			HintGalleryAddress,
			[]string{"https://open-vsx.org/vscode/gallery/"},
		},
		{"429", formats.ProbeAnswer{Address: at, Status: http.StatusTooManyRequests, Header: limited}, HintRateLimited, []string{"10800", "42 seconds"}},
		{"a web page with 200", formats.ProbeAnswer{Address: at, Status: http.StatusOK, ContentType: "text/html", Body: page}, HintNotRegistry, []string{kitUpstream}},
		{"a web page with 404", formats.ProbeAnswer{Address: at, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintNotRegistry, []string{kitUpstream}},
		{"a 410 without a body", formats.ProbeAnswer{Address: at, Status: http.StatusGone}, HintNotRegistry, []string{kitUpstream}},
		{
			"a Quader repository that is not there",
			formats.ProbeAnswer{
				Address: at, Status: http.StatusNotFound, ContentType: "application/json",
				Body: []byte(`{"error":"it/vsx-none does not exist.","code":"repository_not_found"}`),
			},
			HintRegistryAbsent,
			[]string{at, "does not exist"},
		},
		{"the search's page", formats.ProbeAnswer{Address: at, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"offset":0,"totalSize":0,"extensions":[]}`)}, "", nil},
		{"a refusal", formats.ProbeAnswer{Address: at, Status: http.StatusForbidden, ContentType: "text/html", Body: page}, "", nil},
		{"a failure", formats.ProbeAnswer{Address: at, Status: http.StatusBadGateway}, "", nil},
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

// TestR_VSX_017_TheRegistryStageReadsTheSearchAndAsksTheVersion: the stage registry reads the probe's answer, the search's page, for the
// extensions the registry lists, and fails another answer with vsx_registry_unreadable without asking more; then it asks api/version once
// and names the release, a 429 failing with the rate limit, an answer that names none with vsx_registry_unreadable (R-VSX-017,
// Q-VSX-109). The credential is the stage Credential's, judged on the same answer. Microseconds; answers of a few hundred bytes.
func TestR_VSX_017_TheRegistryStageReadsTheSearchAndAsksTheVersion(t *testing.T) {
	ctx := context.Background()
	asked := 0
	version := func(status int, body string) func(context.Context, string, io.Writer) (formats.ProbeAnswer, error) {
		return func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
			asked++
			if p != pathVersion {
				t.Errorf("the stage asked %s", p)
			}
			_, err := w.Write([]byte(body))
			return formats.ProbeAnswer{Address: kitUpstream + p, Status: status, ContentType: "application/json", Body: []byte(body)}, err
		}
	}
	searched := func(ct, body string) formats.ProbeAnswer {
		return formats.ProbeAnswer{Address: kitUpstream + pathSearch, Status: http.StatusOK, ContentType: ct, Body: []byte(body)}
	}
	// open-vsx.org's page of its search, in the shape the catalogue's tests record [V-live].
	page := searched("application/json", `{"offset":0,"totalSize":5123,"extensions":[{"namespace":"redhat","name":"vscode-yaml","version":"1.18.0"}]}`)
	for _, c := range []struct {
		name            string
		answer          formats.ProbeAnswer
		fetch           func(context.Context, string, io.Writer) (formats.ProbeAnswer, error)
		code, listed, v string
		asks            int
	}{
		{"open-vsx.org", page, version(http.StatusOK, `{"version":"v0.29.0"}`), "", "5123", "v0.29.0", 1},
		{"an empty registry", searched("application/json", `{"offset":0,"totalSize":0,"extensions":[]}`), version(http.StatusOK, versionAnswer), "", "0", registryVersion, 1},
		{"a web page", searched("text/html", "<html></html>"), version(http.StatusOK, versionAnswer), ReasonRegistryUnreadable, "", "", 0},
		{"another shape", searched("application/json", `{"extensions":null}`), version(http.StatusOK, versionAnswer), ReasonRegistryUnreadable, "", "", 0},
		{"no version", page, version(http.StatusOK, `{"version":""}`), ReasonRegistryUnreadable, "5123", "", 1},
		{"a version of another shape", page, version(http.StatusOK, `[]`), ReasonRegistryUnreadable, "5123", "", 1},
		{"api/version absent", page, version(http.StatusNotFound, `{"error":"Not Found"}`), ReasonRegistryUnreadable, "5123", "", 1},
		{"429", page, version(http.StatusTooManyRequests, ""), HintRateLimited, "5123", "", 1},
	} {
		asked = 0
		v := remoteAdapter{}.ProbeStage(ctx, StageRegistry, formats.ProbeRun{Answer: c.answer, Fetch: c.fetch})
		if v.Code != c.code || v.Err != nil || factOf(v, factListed) != c.listed || factOf(v, factRegistryVersion) != c.v || asked != c.asks ||
			(c.code != "" && !strings.Contains(v.Message, kitUpstream)) {
			t.Errorf("%s: %+v after %d requests, want the code %q, %q listed, the version %q after %d", c.name, v, asked, c.code, c.listed, c.v, c.asks)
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

// TestR_VSX_017_TheSigningKeyStageHoldsTheRegistrysKeyToTheUpstreamKeys: the stage reads the key of the extension the stage before it
// read, or of the search's hit where the registry holds no redhat.vscode-yaml, and names its ID: a listed key passes, one outside the
// list fails with the fill's code and is offered beside the listed ones with its fingerprint, which no fact of the stage shows (R-UI-283),
// a remote without keys passes, and so do an extension without a signature, a key that is not served and a registry without an extension.
// Milliseconds; documents of a few hundred bytes.
func TestR_VSX_017_TheSigningKeyStageHoldsTheRegistrysKeyToTheUpstreamKeys(t *testing.T) {
	const base = "https://vsx.example/"
	other := vsxtest.NewKey(8)
	yaml := vsxtest.Spec{Namespace: "redhat", Name: "vscode-yaml", Version: "1.18.0"}
	own := vsxtest.Spec{Namespace: "Acme", Name: "One", Version: "1.0.0"}
	signed := map[string][]byte{
		"api/redhat/vscode-yaml": vsxtest.Document(vsxtest.Object(base, yaml, &kitKey, kitPublished)),
		"api/acme/one":           vsxtest.Document(vsxtest.Object(base, own, &kitKey, kitPublished)),
		kitKey.Path():            kitKey.PEM(),
	}
	without := func(paths ...string) map[string][]byte {
		m := maps.Clone(signed)
		for _, p := range paths {
			delete(m, p)
		}
		return m
	}
	unsigned := without()
	unsigned["api/redhat/vscode-yaml"] = vsxtest.Document(vsxtest.Object(base, yaml, nil, kitPublished))
	hit := []byte(`{"offset":0,"totalSize":1,"extensions":[{"namespace":"Acme","name":"One"}]}`)
	for _, c := range []struct {
		name, keys string
		docs       map[string][]byte
		code       string
		facts      map[string]string
	}{
		{"a listed key", string(kitKey.PEM()), signed, "", map[string]string{factExtensionAsked: "redhat.vscode-yaml", factKeyID: kitKey.ID, factUpstreamKeys: "1", factKeyTrusted: factYes}},
		{"a key outside the list", string(other.PEM()), signed, ReasonKeyUntrusted, map[string]string{factKeyTrusted: factNo}},
		{"no keys", "", signed, "", map[string]string{factUpstreamKeys: factNone, factKeyTrusted: ""}},
		{"the search's hit", string(other.PEM()), without("api/redhat/vscode-yaml"), ReasonKeyUntrusted, map[string]string{factExtensionAsked: "acme.one"}},
		{"no signature", string(other.PEM()), unsigned, "", map[string]string{factSignatureListed: factNo, factKeyID: ""}},
		{"a key that is not served", string(other.PEM()), without(kitKey.Path()), "", map[string]string{factKeyServed: factNo}},
		{"no extension", string(other.PEM()), nil, "", map[string]string{factExtensionAsked: factNone}},
	} {
		fetch := func(_ context.Context, p string, w io.Writer) (formats.ProbeAnswer, error) {
			a := formats.ProbeAnswer{Address: base + p, Status: http.StatusOK, ContentType: mediaJSON, Header: http.Header{}, Body: c.docs[p]}
			if a.Body == nil {
				a.Status, a.Body = http.StatusNotFound, vsxtest.NotFoundJSON(p)
			}
			_, err := w.Write(a.Body)
			return a, err
		}
		member, err := json.Marshal(map[string]string{"upstreamKeys": c.keys})
		if err != nil {
			t.Fatal(err)
		}
		r := formats.ProbeRun{Answer: formats.ProbeAnswer{Address: base + probeSearch, Status: http.StatusOK, Body: hit}, Settings: member, Fetch: fetch}
		r.Carry = remoteAdapter{}.ProbeStage(t.Context(), StageExtension, r).Carry
		v := remoteAdapter{}.ProbeStage(t.Context(), StageSigningKey, r)
		if v.Code != c.code || v.Err != nil || (v.Offer != nil) != (c.code != "") {
			t.Errorf("%s: %+v, want the code %q", c.name, v, c.code)
		}
		for name, want := range c.facts {
			if got := factOf(v, name); got != want {
				t.Errorf("%s: %s %q, want %q", c.name, name, got, want)
			}
		}
		if got := factOf(v, factFingerprint); got != "" {
			t.Errorf("%s: the stage shows the fingerprint %s as a fact, want it in the offer alone", c.name, got)
		}
		if v.Offer != nil {
			keys, err := settings{UpstreamKeys: v.Offer.Value}.trustedKeys()
			if err != nil || len(keys) != 2 || v.Offer.Setting != "/vsx/upstreamKeys" {
				t.Errorf("%s: offered %+v (%d keys, %v), want the listed key and the registry's", c.name, v.Offer, len(keys), err)
			}
		}
	}
}

// TestR_VSX_017_TheRegistrationCarriesTheTest: the catalog's entry of vsx has the probe path api/-/search?size=1, the hint and the stages
// registry, extension and signingKey (R-VSX-017, Q-VSX-109). Microseconds.
func TestR_VSX_017_TheRegistrationCarriesTheTest(t *testing.T) {
	reg := catalog.NewRegistry()
	reg.Register(formats.CatalogEntry(New())) // panics on a stage the catalog refuses
	e, ok := reg.Lookup(string(ID))
	if !ok {
		t.Fatal("vsx is not registered")
	}
	if e.ProbePath != "api/-/search?size=1" || e.Hint == nil || e.Stage == nil || !slices.Equal(e.Stages, []string{StageRegistry, StageExtension, StageSigningKey}) ||
		e.StageBodyBytes != maxFileDocBytes {
		t.Errorf("probe %q, stages %v bounded at %d (hint %v, stage %v), want the search, registry, extension and signingKey", e.ProbePath, e.Stages,
			e.StageBodyBytes, e.Hint != nil, e.Stage != nil)
	}
}
