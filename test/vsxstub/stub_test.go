package vsxstub

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
	"github.com/guided-traffic/quader/test/stubkit"
)

// TestTheStubAnswersAsOpenVSX: the version, the document, a page, the files of a signed and an unsigned version, the key, the redirect
// to the content host, a misstated .sha256, a dropped version with 404, a forgotten key, a throttled and a failing registry. In process,
// files of a few hundred bytes, milliseconds.
func TestTheStubAnswersAsOpenVSX(t *testing.T) {
	const at = "2026-12-01T10:00:00.250Z"
	key := vsxtest.NewKey(3)
	one := vsxtest.Spec{Namespace: "acme", Name: "Core", Version: "1.0.0"}
	two := vsxtest.Spec{Namespace: "acme", Name: "Core", Version: "1.1.0", Platform: "linux-x64"}
	s := New()
	s.port = "443"
	s.Add("hub", Version{Spec: one, Published: at}, Version{Spec: two, Key: &key, Published: at})
	get := func(host, p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+host+"/hub/"+p, nil))
		return w
	}
	if w := get(Host, "api/version"); w.Code != http.StatusOK || w.Body.String() != `{"version":"0.29.0"}` {
		t.Errorf("api/version: %d %s", w.Code, w.Body)
	}
	var doc struct {
		Version, TargetPlatform string
		Files                   map[string]string
	}
	if w := get(Host, "api/ACME/core"); w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &doc) != nil || doc.Version != "1.1.0" ||
		doc.Files["signature"] != "https://"+Host+":443/hub/"+two.Dir()+two.FileName(".sigzip") {
		t.Errorf("the document: %d %s", w.Code, w.Body)
	}
	var page struct {
		TotalSize  int
		Extensions []map[string]any
	}
	if w := get(Host, "api/v2/-/query?"+vsxtest.PageQuery("acme", "core", 1)); json.Unmarshal(w.Body.Bytes(), &page) != nil ||
		page.TotalSize != 2 || len(page.Extensions) != 1 || page.Extensions[0]["version"] != "1.0.0" {
		t.Errorf("the page at offset 1: %s", w.Body)
	}
	vsix := vsxtest.VSIX(two)
	for p, want := range map[string][]byte{
		one.VSIXPath():                      vsxtest.VSIX(one),
		two.VSIXPath():                      vsix,
		two.Dir() + two.FileName(".sha256"): vsxtest.SHA256(vsix),
		two.Dir() + two.FileName(".sigzip"): key.Sigzip(vsix),
		key.Path():                          key.PEM(),
	} {
		if w := get(Host, p); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), want) {
			t.Errorf("%s: %d %.80q", p, w.Code, w.Body)
		}
	}
	if w := get(Host, one.Dir()+one.FileName(".sigzip")); w.Code != http.StatusNotFound {
		t.Errorf("the .sigzip of an unsigned version: %d", w.Code)
	}
	s.Redirect("hub", true)
	if w := get(Host, two.VSIXPath()); w.Code != http.StatusFound || w.Header().Get("Location") != "https://"+ContentHost+":443/hub/"+two.VSIXPath() {
		t.Errorf("a redirected file: %d %s", w.Code, w.Header().Get("Location"))
	}
	if w := get(ContentHost, two.VSIXPath()); w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), vsix) {
		t.Errorf("the content host's file: %d", w.Code)
	}
	if w := get(ContentHost, "api/acme/core"); w.Code != http.StatusNotFound {
		t.Errorf("the content host serves a document: %d", w.Code)
	}
	s.Redirect("hub", false)
	s.Add("hub", Version{Spec: one, Published: at, WrongSHA256: true})
	if w := get(Host, one.Dir()+one.FileName(".sha256")); bytes.Equal(w.Body.Bytes(), vsxtest.SHA256(vsxtest.VSIX(one))) {
		t.Error("a misstated .sha256 states the file's digest")
	}
	s.Drop("hub", one)
	s.ForgetKey("hub", key.ID)
	for _, p := range []string{one.VSIXPath(), key.Path(), "api/acme/other"} {
		if w := get(Host, p); w.Code != http.StatusNotFound {
			t.Errorf("%s: %d, want 404", p, w.Code)
		}
	}
	if w := get(Host, "api/acme/other"); w.Body.String() != string(vsxtest.NotFoundJSON("acme.other")) {
		t.Errorf("Open VSX's 404 of an extension: %s", w.Body)
	}
	s.Throttle("hub", 1)
	if w := get(Host, "api/version"); w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") != "1" {
		t.Errorf("a throttled request: %d", w.Code)
	}
	s.Fail("hub", http.StatusUnauthorized)
	if w := get(Host, "api/version"); w.Code != http.StatusUnauthorized {
		t.Errorf("a failing registry: %d", w.Code)
	}
	if c := s.Counts(); c.OfKind(KindFile, "") != 9 || c.OfKind(KindKey, "") != 2 || c.OfKind(KindPage, "") != 1 {
		t.Errorf("the counts %+v", c.Entries)
	}
}

// TestR_VSX_026_TheE2EStubServesItsExtensionsOnAnyHost: NewE2E answers on the Service's name, names its files below that name, lists the
// extension's two versions newest first, and serves each .vsix with its .sigzip. Milliseconds; three .vsix files of about 1.2 KB.
func TestR_VSX_026_TheE2EStubServesItsExtensionsOnAnyHost(t *testing.T) {
	const public = "vsxstub.ns.svc"
	ss, err := stubkit.NewSelfSigned("vsxstub", public)
	if err != nil {
		t.Fatal(err)
	}
	run, err := NewE2E(public).Start("127.0.0.1:0", ss.ServerConfig())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = run.Close() })
	tr := &http.Transport{TLSClientConfig: ss.ClientConfig(), DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, run.Addr)
	}}
	t.Cleanup(tr.CloseIdleConnections)
	c := &http.Client{Transport: tr}
	base := "https://" + public + "/" + E2ERegistry + "/"
	get := func(u string) []byte {
		t.Helper()
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
		resp, err := c.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s: %d, want 200", u, resp.StatusCode)
		}
		return b
	}
	var doc struct {
		Version string
		Files   map[string]string
	}
	if err := json.Unmarshal(get(base+"api/"+E2ENamespace+"/"+E2EName), &doc); err != nil || doc.Version != E2ENew {
		t.Fatalf("the document: %v %+v", err, doc)
	}
	newest := vsxtest.Spec{Namespace: E2ENamespace, Name: E2EName, Version: E2ENew}
	if doc.Files["download"] != base+newest.VSIXPath() || doc.Files["signature"] == "" {
		t.Errorf("the document's files name %v, want the .vsix and its signature below %s", doc.Files, base)
	}
	var page struct {
		TotalSize  int
		Extensions []struct{ Version string }
	}
	if err := json.Unmarshal(get(base+"api/v2/-/query?"+vsxtest.PageQuery(E2ENamespace, E2EName, 0)), &page); err != nil ||
		page.TotalSize != 2 || len(page.Extensions) != 2 || page.Extensions[0].Version != E2ENew || page.Extensions[1].Version != E2EOld {
		t.Errorf("the page of %s.%s: %v %+v", E2ENamespace, E2EName, err, page)
	}
	key := vsxtest.NewKey(e2eKeySeed)
	for _, spec := range E2ESpecs() {
		vsix := get(base + spec.VSIXPath())
		if !bytes.Equal(vsix, vsxtest.VSIX(spec)) {
			t.Errorf("the .vsix of %s %s: %d bytes, not its spec's", spec.ID(), spec.Version, len(vsix))
		}
		if sig := get(base + spec.Dir() + spec.FileName(".sigzip")); !bytes.Equal(sig, key.Sigzip(vsix)) {
			t.Errorf("the .sigzip of %s %s does not sign its .vsix", spec.ID(), spec.Version)
		}
	}
}
