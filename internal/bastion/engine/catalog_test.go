package engine

import (
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
)

// fakeNames is a public catalogue of the names of each format, or the error every read answers.
type fakeNames struct {
	names map[string][]string
	err   error
}

func (f *fakeNames) RegistryNames(format string) ([]string, error) {
	if f.err != nil {
		return nil, f.err
	}
	return append([]string{}, f.names[format]...), nil
}

// TestR_BAS_099_TheAnonymousCatalogIsAnsweredFromThePublicCatalogue: the anonymous /v2/_catalog is the public catalogue's names of
// the registry root's format, in pages of R-OCI-017 with the Link of the next, without a request to the main installation; on a
// host bound to a repository of that format the repository's names without the prefix, bound to another format's none; an empty
// list while the web interface is off, 503 not_ready while the replica holds no state; a catalog with a credential is forwarded
// (R-BAS-099 row 14, Q-BAS-565). Over the double of the main installation; payloads are bytes.
func TestR_BAS_099_TheAnonymousCatalogIsAnsweredFromThePublicCatalogue(t *testing.T) {
	cat := &fakeNames{names: map[string][]string{
		"oci": {"team/docker-hub/library/alpine", "web/docker-local/app", "web/docker-local/tools/cli"},
		"npm": {"web/npm-local/left-pad"},
	}}
	h := newHarness(t, options{catalogue: cat})
	h.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
		return resp(http.StatusOK, marking(iface.ClassPass, "", "", tokenSubject("full", nil)), http.Header{"Content-Type": {"application/json"}},
			`{"repositories":["web/docker-local/app"]}`), nil
	}
	list := func(path string, want int, body, link string) {
		t.Helper()
		w := h.get(path)
		if w.Code != want || (body != "" && w.Body.String() != body) || w.Header().Get("Link") != link {
			t.Fatalf("%s: %d %s, Link %q", path, w.Code, w.Body, w.Header().Get("Link"))
		}
		if want == http.StatusOK && w.Header().Get("Docker-Distribution-Api-Version") != "registry/2.0" {
			t.Fatalf("%s: the distribution's version header: %v", path, w.Header())
		}
	}
	list("/v2/_catalog", http.StatusOK, `{"repositories":["team/docker-hub/library/alpine","web/docker-local/app","web/docker-local/tools/cli"]}`, "")
	list("/v2/_catalog?n=2", http.StatusOK, `{"repositories":["team/docker-hub/library/alpine","web/docker-local/app"]}`,
		`</v2/_catalog?last=web/docker-local/app&n=2>; rel="next"`)
	list("/v2/_catalog?last=web/docker-local/app&n=2", http.StatusOK, `{"repositories":["web/docker-local/tools/cli"]}`, "")
	list("/v2/_catalog?n=0", http.StatusOK, `{"repositories":[]}`, "")
	list("/v2/_catalog?n=-1", http.StatusBadRequest, "", "")
	if h.main.count() != 0 {
		t.Fatalf("the anonymous catalog cost the main installation %d requests", h.main.count())
	}

	h.bind("team/docker-hub", "oci")
	list("/v2/_catalog", http.StatusOK, `{"repositories":["library/alpine"]}`, "")
	h.bind("team/ollama-local", "ollama")
	list("/v2/_catalog", http.StatusOK, `{"repositories":[]}`, "")
	h.bind("", "")

	cat.err = catalogue.ErrOff
	list("/v2/_catalog", http.StatusOK, `{"repositories":[]}`, "")
	cat.err = catalogue.ErrNotReady
	if w := h.get("/v2/_catalog"); w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") == "" {
		t.Fatalf("not ready: %d %v", w.Code, w.Header())
	}
	if h.main.count() != 0 {
		t.Fatalf("the anonymous catalog cost the main installation %d requests", h.main.count())
	}

	if w := h.get("/v2/_catalog", "Authorization", bearer(newToken(t, "pat"))); w.Code != http.StatusOK || h.main.count() != 1 {
		t.Fatalf("a catalog with a credential: %d, %d requests", w.Code, h.main.count())
	}
}
