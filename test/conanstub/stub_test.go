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
