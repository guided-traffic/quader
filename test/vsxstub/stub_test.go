package vsxstub

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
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
