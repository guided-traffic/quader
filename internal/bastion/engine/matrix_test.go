package engine

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_BAS_018_AnAddressWithMatrixParametersIsReadAsTheAddressWithoutThem: Maven reads its documents from a deploy URL that carries
// properties after the repository key (formats/maven.md Q-MVN-51). A GET and a HEAD of such an address of a format whose entry of the
// format table says matrixParameters are served as the address without them: the main installation is asked for that path, and the
// answer is the one of the plain address. A write of it is refused 403 read_only in the format's shape, as every write; npm's key
// with ";" stays no key and is not served. Unit, a site double, documents of a few bytes.
func TestR_BAS_018_AnAddressWithMatrixParametersIsReadAsTheAddressWithoutThem(t *testing.T) {
	main := &fakeMain{}
	s := newSite("web/maven-local")
	s.addReader("", &reader{id: "anon", read: iface.ReadFull})
	const doc = "/api/maven/web/maven-local/org/acme/lib/maven-metadata.xml"
	s.docs[doc] = "<metadata/>"
	s.install(main)
	var mu sync.Mutex
	var asked []string
	do := main.doFn
	main.doFn = func(f mainclient.Forward) (*mainclient.Response, error) {
		mu.Lock()
		asked = append(asked, f.Request.URL.EscapedPath())
		mu.Unlock()
		return do(f)
	}
	h := newHarness(t, options{main: main})

	withMatrix := "/api/maven/web/maven-local;build.number=17;targets=linux,darwin/org/acme/lib/maven-metadata.xml"
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		w := h.do(method, withMatrix, nil)
		if w.Code != http.StatusOK || (method == http.MethodGet && w.Body.String() != "<metadata/>") {
			t.Fatalf("%s with matrix parameters: %d %q", method, w.Code, w.Body)
		}
	}
	if w := h.get(doc); w.Code != http.StatusOK || w.Body.String() != "<metadata/>" {
		t.Fatalf("the plain address: %d %q", w.Code, w.Body)
	}
	mu.Lock()
	for _, p := range asked {
		if strings.Contains(p, ";") || p != doc {
			t.Errorf("the main installation was asked for %q, want %q", p, doc)
		}
	}
	if len(asked) == 0 {
		t.Error("the main installation was never asked")
	}
	mu.Unlock()

	w := h.do(http.MethodPut, "/api/maven/web/maven-local;build.number=17/org/acme/lib/1.0/lib-1.0.jar", strings.NewReader("PK"))
	got, err := errs.ReadShape(iface.ErrorShapeText, w.Header().Get("Content-Type"), w.Body.Bytes())
	if w.Code != http.StatusForbidden || err != nil || got.Code != iface.CodeReadOnly {
		t.Errorf("a write with matrix parameters: %d %v %q", w.Code, err, w.Body)
	}
	if w := h.get("/api/npm/web/npm-all;a=b/left-pad"); w.Code != http.StatusNotFound {
		t.Errorf("npm's key with ;: %d %q", w.Code, w.Body)
	}
}
