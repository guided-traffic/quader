package engine

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/mainclient"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
)

// TestR_BAS_003_TheEngineForwardsWhatTheSharedCasesSay: the recorded cases of what a forward is refused for (R-BAS-009,
// internal/bastion/forwardable) through the request flow. A refused path answers 404 and a refused method 403 read_only without a request
// to the main installation; every other case is forwarded with the path as received, and a credential no Bastion forwards is left out.
func TestR_BAS_003_TheEngineForwardsWhatTheSharedCasesSay(t *testing.T) {
	s := newSiteHarness(t, options{})
	s.main.doFn = func(mainclient.Forward) (*mainclient.Response, error) {
		return resp(http.StatusNotFound, marking(iface.ClassPass, "", "", tokenSubject("full", nil)), nil, ""), nil
	}
	s.main.checkFn = func(req iface.CheckRequest) (iface.CheckAnswer, error) {
		return iface.CheckAnswer{Subject: tokenSubject("full", nil), Repositories: map[string]iface.RepositoryRead{req.Repositories[0]: {Read: iface.ReadFull}}}, nil
	}
	_, cases := maintest.ForwardCases(t, "../forwardable/testdata/refused.txt")
	bound := "-"
	for _, c := range cases {
		if c.Bound != bound {
			if bound = c.Bound; bound == "-" {
				s.bind("", "")
			} else {
				s.bind(maintest.BoundRepository, bound)
			}
		}
		hdr := []string{"Authorization", bearer(s.full)}
		for name, vs := range c.Header() {
			if name != "Authorization" {
				hdr = append(hdr, name, strings.Join(vs, "; "))
			}
		}
		var body io.Reader
		if c.Method == http.MethodPost {
			body = strings.NewReader("{}")
		}
		before := len(s.main.requests())
		w := s.do(c.Method, c.Path, body, hdr...)
		s.e.wg.Wait()
		sent := s.main.requests()[before:]
		switch want := forwardable.Reason(c.Verdict); {
		case strings.HasPrefix(c.Path, iface.LinkPrefix):
			// The link of the case is none: the flow answers it by its form (link_test.go).
			if len(sent) != 0 {
				t.Errorf("%s: %d requests", c.Name(), len(sent))
			}
		case strings.Contains(c.Path, ";build.number"):
			// The Bastion cuts matrix parameters from the address before it classifies it (Q-MVN-51).
			if len(sent) == 0 || strings.Contains(sent[0].Target, ";") {
				t.Errorf("%s: %d, forwarded %+v", c.Name(), w.Code, sent)
			}
		case want == forwardable.ReasonPath, want == forwardable.ReasonMethod:
			status := map[forwardable.Reason]int{forwardable.ReasonPath: http.StatusNotFound, forwardable.ReasonMethod: http.StatusForbidden}[want]
			if w.Code != status || len(sent) != 0 {
				t.Errorf("%s: %d and %d requests, want %d and none", c.Name(), w.Code, len(sent), status)
			}
		default:
			if len(sent) == 0 || sent[0].Target != c.Path {
				t.Errorf("%s: %d, forwarded %+v", c.Name(), w.Code, sent)
				continue
			}
			if h := sent[0].Header; forwardable.HoldsCredential(h) {
				t.Errorf("%s: the forward carries %v", c.Name(), h)
			}
		}
	}
}

// TestR_BAS_003_AnEncodedSpellingOfTheManagementAPIIsNeverForwarded: the request flow answers 404
// not_found and sends nothing to the main installation, for the spellings of the proof of concept.
func TestR_BAS_003_AnEncodedSpellingOfTheManagementAPIIsNeverForwarded(t *testing.T) {
	s := newSiteHarness(t, options{})
	for _, p := range []string{"/api/%761/users", "/api/%76%31/users", "/api/%761/bastion/handshake", "/api/%761/bastion/feed"} {
		w := s.get(p, "Authorization", bearer(s.full))
		if w.Code != http.StatusNotFound || problemCode(w) != "not_found" {
			t.Fatalf("%s: %d %s", p, w.Code, w.Body)
		}
	}
	if n := s.main.count(); n != 0 {
		t.Fatalf("the main installation saw %d requests", n)
	}
}

// TestR_BAS_003_TheDirectoryOfAFlatRepositoryAtItsRootIsServed: an APT source of a flat repository at the repository's root names the
// directory "./", which stands in the path of every request; the main installation serves it (formats/debian.md R-DEB-003), and so does
// the Bastion: the forward carries the path as received, and the second request is answered from the cache. The real client against
// the in-process main installation, a few bytes.
func TestR_BAS_003_TheDirectoryOfAFlatRepositoryAtItsRootIsServed(t *testing.T) {
	const path, doc = "/api/deb/web/apt/./InRelease", "Suite: stable\n"
	m := maintest.New(t)
	m.SetAnonymous(true)
	m.SetForward(func(w http.ResponseWriter, _ *http.Request) {
		m.Mark(w, marking(iface.ClassShared, iface.ReadFull, "web/apt", iface.Subject{Kind: iface.SubjectAnonymous}))
		w.Header().Set("Etag", `"r1"`)
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(doc))
	})
	cfg := testConfig(t, func(c *configT) { c.Bastion.Replicas = 1 })
	e, _, _ := newWireEngine(t, m, cfg, &testClock{t: time.Now().UTC().Truncate(time.Second)})
	for i := range 2 {
		r := httptest.NewRequest(http.MethodGet, "https://packages.example.com/", nil)
		r.URL.Path, r.URL.RawPath, r.RequestURI = path, path, path
		r.RemoteAddr = "203.0.113.7:4711"
		w := httptest.NewRecorder()
		e.ServeHTTP(w, r)
		e.wg.Wait()
		if w.Code != http.StatusOK || w.Body.String() != doc {
			t.Fatalf("request %d: %d %s, %d forwards", i+1, w.Code, w.Body, len(m.Forwards()))
		}
	}
	if fw := m.Forwards(); len(fw) != 1 || fw[0].Path != path {
		t.Fatalf("the main installation received %+v, want one forward of %s", fw, path)
	}
}
