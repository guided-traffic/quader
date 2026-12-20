package conanstub

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
)

// TestTheStubAnswersAsConanCenter: the documents, the search and a file of a recipe revision and its binary, what is dropped and what
// never was with 404, a stated SHA-256 and a failing registry. In process, files below a kilobyte, milliseconds.
func TestTheStubAnswersAsConanCenter(t *testing.T) {
	const at = "2026-12-01T10:00:00.250+0000"
	one, two := conantest.Recipe("acme/1.0.0", "one"), conantest.Recipe("acme/1.0.0", "two")
	binary := conantest.Binary(one, "Linux", "one")
	s := New()
	s.Add("hub", Revision{one, at}, Revision{binary, at}, Revision{two, at})
	get := func(p string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://"+Host+"/hub/"+p, nil))
		return w
	}
	dated := func(r string) string { return `{"revision":"` + r + `","time":"` + at + `"}` }
	for p, want := range map[string]string{
		"v2/conans/acme/1.0.0/_/_/latest":                   dated(two.RRev),
		"v2/conans/acme/1.0.0/_/_/revisions":                `{"revisions":[` + dated(two.RRev) + "," + dated(one.RRev) + `]}`,
		one.Dir() + "/files":                                `{"files":{"conan_sources.tgz":{},"conanfile.py":{},"conanmanifest.txt":{}}}`,
		one.Dir() + "/search":                               string(conantest.BinariesJSON(binary)),
		two.Dir() + "/search":                               `{}`,
		one.Dir() + "/packages/" + binary.PkgID + "/latest": dated(binary.PRev),
		"v2/conans/search?q=acme/*":                         `{"results":["acme/1.0.0@_/_"]}`,
		"v2/conans/search?q=other/*":                        `{"results":[]}`,
		one.Path("conanfile.py"):                            string(one.File("conanfile.py").Data),
	} {
		if w := get(p); w.Code != http.StatusOK || w.Body.String() != want {
			t.Errorf("%s: %d %s, want %s", p, w.Code, w.Body, want)
		}
	}
	s.State("hub", one.Path("conanfile.py"), "00")
	if got := get(one.Path("conanfile.py")).Header().Get("X-Checksum-Sha256"); got != "00" {
		t.Errorf("the stated SHA-256 %q", got)
	}
	s.Drop("hub", one)
	for _, p := range []string{one.Dir() + "/files", binary.Dir() + "/files", one.Path("conanfile.py"), "v2/conans/acme/2.0.0/_/_/latest"} {
		if w := get(p); w.Code != http.StatusNotFound || w.Body.String() != conantest.NotFoundJSON {
			t.Errorf("%s: %d %s, want 404", p, w.Code, w.Body)
		}
	}
	s.Fail("hub", http.StatusUnauthorized)
	if w := get("v2/conans/acme/1.0.0/_/_/latest"); w.Code != http.StatusUnauthorized {
		t.Errorf("a failing registry: %d", w.Code)
	}
	if c := s.Counts(); c.OfKind(KindSearch, "") != 2 || c.OfKind(KindFile, "") != 3 {
		t.Errorf("the counts %+v", c.Entries)
	}
}

// TestTheE2EStubServesTheRevisionsConanWrites: the recipe of the e2e set and its binary have the revisions and the package ID Conan 2.35.0
// gave the same recipe and header in `conan create` on 2026-12-20 (a header-only library, the empty conaninfo.txt), and the stub serves
// them as the newest of their lists. In process, files below a kilobyte, milliseconds.
func TestTheE2EStubServesTheRevisionsConanWrites(t *testing.T) {
	recipe, binary := E2ERevisions()
	const rrev, pkgID, prev = "ef43bf9a76d7c1301a9bf33ae56618ef", "da39a3ee5e6b4b0d3255bfef95601890afd80709", "0aec9b9cd2b9218bdb6caad655bcca6d"
	if recipe.RRev != rrev || binary.RRev != rrev || binary.PkgID != pkgID || binary.PRev != prev {
		t.Fatalf("the e2e revisions are %s:%s#%s, want Conan's %s:%s#%s", recipe.RRev, binary.PkgID, binary.PRev, rrev, pkgID, prev)
	}
	s := NewE2E()
	get := func(p string) string {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "https://conanstub.ns.svc/"+E2ERegistry+"/"+p, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d %s", p, w.Code, w.Body)
		}
		return w.Body.String()
	}
	dated := func(r string) string { return `{"revision":"` + r + `","time":"` + E2ETime + `"}` }
	if got := get("v2/conans/tiny/1.0.0/_/_/latest"); got != dated(rrev) {
		t.Errorf("latest of %s: %s", E2ERecipe, got)
	}
	if got := get(recipe.Dir() + "/packages/" + pkgID + "/latest"); got != dated(prev) {
		t.Errorf("latest of the binary: %s", got)
	}
	if got := get("v2/conans/search?q=tiny/*"); got != `{"results":["tiny/1.0.0@_/_"]}` {
		t.Errorf("the search: %s", got)
	}
	if got := get(binary.Path("conaninfo.txt")); got != "" {
		t.Errorf("the binary's conaninfo.txt reads %q, want the empty file", got)
	}
}
