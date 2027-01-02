package hex

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
	"github.com/guided-traffic/quader/internal/formats/hex/hextest"
	"github.com/guided-traffic/quader/internal/formats/hex/registry"
	"github.com/guided-traffic/quader/internal/formats/hex/tarball"
	"github.com/guided-traffic/quader/internal/qname"
)

// newHost is a local repository of the format over the twin.
func newHost(t *testing.T) *formattest.Host {
	t.Helper()
	return formattest.NewHost(New(), hostOptions())
}

// asAPI gives a request the dispatcher's refusal, so that WriteError knows the repository and answers below api/ in terms.
func asAPI(h *formattest.Host) func(*http.Request) {
	return func(r *http.Request) {
		*r = *formats.WithRefusal(r, formats.Refusal{Format: ID, Name: h.Repo().Name, BaseURL: "https://quader.example"})
	}
}

// publishAs sends the publish of body under the path's name, as the dispatcher hands it.
func publishAs(t *testing.T, h *formattest.Host, name string, body []byte) *formattest.Response {
	t.Helper()
	r, err := h.Serve(context.Background(), http.MethodPost, "api/packages/"+name+"/releases?replace=true", bytes.NewReader(body), false,
		func(r *http.Request) { r.ContentLength = int64(len(body)) }, asAPI(h))
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// term decodes an answer below api/.
func term(t *testing.T, r *formattest.Response) etf.Map {
	t.Helper()
	if ct := r.Header().Get("Content-Type"); ct != etf.ContentType {
		t.Fatalf("Content-Type %q, body %q", ct, r.Body.String())
	}
	v, err := etf.Decode(r.Body.Bytes(), etf.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	m, ok := v.(etf.Map)
	if !ok {
		t.Fatalf("the answer is %T, not a map", v)
	}
	return m
}

// TestR_HEX_010_APublishIsStoredOnceAndRefusalsNameTheirField: a publish answers 201 with the version and its URLs, the same tarball
// again 201, other bytes of the version 422 with replace=true too (Q-HEX-12), a one-letter name and a tarball of another name 422, each
// refusal a term with its field (R-HEX-008). Under 0.1 s; tarballs of about 5 KB.
func TestR_HEX_010_APublishIsStoredOnceAndRefusalsNameTheirField(t *testing.T) {
	h := newHost(t)
	tb := hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.1.1"})
	for i := range 2 {
		r := publishAs(t, h, "acme_tiny", tb)
		if r.Code != http.StatusCreated {
			t.Fatalf("publish %d: %d %s", i, r.Code, r.Body.String())
		}
		m := term(t, r)
		if v, _ := m.Binary("version"); v != "0.1.1" {
			t.Fatalf("version %q", v)
		}
		if u, _ := m.Binary("url"); u == "" {
			t.Fatal("no url")
		}
	}
	cases := []struct {
		name, path string
		body       []byte
		code       string
		field      string
	}{
		{
			"other bytes", "acme_tiny", hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.1.1", Note: "changed"}),
			errs.CodeHexVersionExists, fieldVersion,
		},
		{"a one-letter name", "a", hextest.Build(hextest.Spec{Name: "a", Version: "0.1.0"}), errs.CodeHexInvalidPackage, fieldName},
		{
			"another package's tarball", "acme_other", hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.2.0"}),
			errs.CodeHexWrongPath, fieldName,
		},
		{"a reserved name", "elixir", hextest.Build(hextest.Spec{Name: "elixir", Version: "0.1.0"}), errs.CodeHexInvalidPackage, fieldName},
		{
			"an app that is no application's name", "acme_tiny", hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.3.0", App: "acme tiny"}),
			errs.CodeHexInvalidPackage, fieldMetadata,
		},
		{"no tarball", "acme_tiny", []byte("not a tarball"), errs.CodeHexInvalidPackage, fieldTarball},
	}
	for _, c := range cases {
		r := publishAs(t, h, c.path, c.body)
		if r.Code != http.StatusUnprocessableEntity {
			t.Fatalf("%s: %d %s", c.name, r.Code, r.Body.String())
		}
		m := term(t, r)
		if st, _ := m.Get("status"); st != int64(http.StatusUnprocessableEntity) {
			t.Fatalf("%s: status %v", c.name, st)
		}
		fields, _ := m.Get("errors")
		fm, ok := fields.(etf.Map)
		if !ok {
			t.Fatalf("%s: no errors map in %v", c.name, m)
		}
		if s, _ := fm.Binary(c.field); s == "" {
			t.Fatalf("%s: errors %v name no %s", c.name, fm, c.field)
		}
		if msg, _ := m.Binary("message"); msg == "" {
			t.Fatalf("%s: no message", c.name)
		}
	}
	if got := len(h.FormatData(ID).(*twin).published); got != 1 {
		t.Fatalf("%d package.published events, want 1", got)
	}
}

// TestR_HEX_005_ATarballPastItsBoundIsRefusedBeforeItIsSpooled: a publish that declares more than 16 MiB is 413 marked with the bound,
// and nothing is spooled. Under 0.1 s; no body.
func TestR_HEX_005_ATarballPastItsBoundIsRefusedBeforeItIsSpooled(t *testing.T) {
	h := newHost(t)
	r, err := h.Serve(context.Background(), http.MethodPost, "api/packages/acme_tiny/releases", bytes.NewReader(nil), false,
		func(r *http.Request) { r.ContentLength = tarball.DefaultLimits().Bytes + 1 }, asAPI(h))
	if err != nil {
		t.Fatal(err)
	}
	if r.Code != http.StatusRequestEntityTooLarge || h.SpooledBytes() != 0 {
		t.Fatalf("%d, %d bytes spooled", r.Code, h.SpooledBytes())
	}
}

// TestR_HEX_012_TheRegistryIsSignedWithTheRepositorysKeyAndKeepsItsBytes: packages/<name> verifies with public_key, lists both
// checksums and the dependency without a repository (Q-HEX-7); the same rows give the same bytes and ETag, and a matching If-None-Match
// is 304; names and versions name the release. Under 0.2 s; tarballs of about 5 KB.
func TestR_HEX_012_TheRegistryIsSignedWithTheRepositorysKeyAndKeepsItsBytes(t *testing.T) {
	h := newHost(t)
	tb := hextest.Build(hextest.Spec{Name: "acme_tiny", Version: "0.1.1", Requirements: []string{"acme_base ~> 1.0 optional"}})
	if r := publishAs(t, h, "acme_tiny", tb); r.Code != http.StatusCreated {
		t.Fatalf("publish: %d %s", r.Code, r.Body.String())
	}
	key, err := get(h, pathPublicKey)
	if err != nil || key.Code != http.StatusOK {
		t.Fatalf("public_key: %v %v", err, key)
	}
	pub, err := registry.ParseRSAPublicKey(key.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	first, err := get(h, PackagePath("acme_tiny"))
	if err != nil || first.Code != http.StatusOK {
		t.Fatalf("package: %v %v", err, first)
	}
	if first.Header().Get("Cache-Control") != docCacheControl || first.Header().Get("Content-Type") != MediaTarball {
		t.Fatalf("headers %v", first.Header())
	}
	payload, err := registry.OpenRSA(first.Body.Bytes(), pub, registry.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := registry.DecodePackage(payload, registry.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	read, err := tarball.Read(context.Background(), bytes.NewReader(tb), tarball.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	switch rel := pkg.Releases; {
	case pkg.Name != "acme_tiny" || pkg.Repository != repoName || len(rel) != 1:
		t.Fatalf("package %+v", pkg)
	case !bytes.Equal(rel[0].OuterChecksum, read.OuterChecksum[:]) || !bytes.Equal(rel[0].InnerChecksum, read.InnerChecksum[:]):
		t.Fatal("the checksums are not the tarball's")
	case len(rel[0].Dependencies) != 1 || rel[0].Dependencies[0].Repository != "" || !rel[0].Dependencies[0].Optional ||
		rel[0].Dependencies[0].Requirement != "~> 1.0":
		t.Fatalf("dependencies %+v", rel[0].Dependencies)
	}
	again, _ := get(h, PackagePath("acme_tiny"))
	if !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != first.Header().Get("ETag") {
		t.Fatal("the same rows render other bytes")
	}
	cond, err := h.Serve(context.Background(), http.MethodGet, PackagePath("acme_tiny"), nil, false,
		func(r *http.Request) { r.Header.Set("If-None-Match", first.Header().Get("ETag")) })
	if err != nil || cond.Code != http.StatusNotModified {
		t.Fatalf("conditional: %v %v", err, cond.Code)
	}
	for _, p := range []string{pathNames, pathVersions} {
		r, _ := get(h, p)
		payload, err := registry.OpenRSA(r.Body.Bytes(), pub, registry.DefaultLimits())
		if err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		if !bytes.Contains(payload, []byte("acme_tiny")) || !bytes.Contains(payload, []byte(repoName)) {
			t.Fatalf("%s names no acme_tiny of %s", p, repoName)
		}
	}
}

// TestR_HEX_008_TheRefusalOfAWriteThroughABastionIsATermBelowAPI: the main installation's own refusal of a write that reaches it through
// a Bastion is an Erlang term below api/, as the Bastion's is (Q-HEX-8120), and a line of text elsewhere. Microseconds.
func TestR_HEX_008_TheRefusalOfAWriteThroughABastionIsATermBelowAPI(t *testing.T) {
	h := newHost(t)
	for path, api := range map[string]bool{"api/packages/acme/releases": true, "tarballs/acme-1.0.0.tar": false} {
		r := httptest.NewRequest(http.MethodPost, "https://quader.example"+qname.ProtocolBase("/api/hex/{project}/{key}/", h.Repo().Name)+path, nil)
		asAPI(h)(r)
		w := httptest.NewRecorder()
		New().WriteError(w, r, errs.E(errs.Forbidden, errs.CodeReadOnly, errs.ReadOnlyDetail))
		want, media := []byte(errs.CodeReadOnly+": "+errs.ReadOnlyDetail), mediaText
		if api {
			want, media = errs.ErlangTerm(http.StatusForbidden, errs.ReadOnlyDetail), errs.ErlangContentType
		}
		if w.Code != http.StatusForbidden || w.Header().Get("Content-Type") != media || !bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s: %d %s %q", path, w.Code, w.Header().Get("Content-Type"), w.Body)
		}
	}
}
