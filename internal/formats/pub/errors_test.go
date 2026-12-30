package pub

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/qname"
)

// refusal is what the dispatcher hands a request of the repository it/main.
func refusal() formats.Refusal {
	return formats.Refusal{Format: ID, Name: qname.Repo{Project: "it", Key: "main"}, BaseURL: "https://quader.example.com"}
}

// withRefusal makes a request carry the dispatcher's refusal, as the dispatcher does once it knows the repository.
func withRefusal(r *http.Request) { *r = *formats.WithRefusal(r, refusal()) }

// TestR_PUB_005_ErrorsAreThePubJSONWithTheChallenge holds the body, the media type and the challenge of the format's refusals (kit check 19
// reads the body alone): {"error": {"code", "message"}} as application/vnd.pub.v2+json; a 401 and a 403 carry WWW-Authenticate: Bearer
// realm="pub", message="…" with the body's sentence, quotes escaped, which is all dart pub prints of either. Milliseconds, no data.
func TestR_PUB_005_ErrorsAreThePubJSONWithTheChallenge(t *testing.T) {
	f := New()
	t.Run("a 400 is the JSON error", func(t *testing.T) {
		w := httptest.NewRecorder()
		f.WriteError(w, httptest.NewRequest(http.MethodGet, "/api/packages/Bad-Name", nil),
			errs.E(errs.Invalid, errs.CodePubInvalidName, `"Bad-Name" is no package name.`))
		const want = `{"error":{"code":"pub_invalid_name","message":"\"Bad-Name\" is no package name."}}`
		if w.Code != http.StatusBadRequest || w.Body.String() != want || w.Header().Get("Content-Type") != "application/vnd.pub.v2+json" {
			t.Fatalf("%d %q %s", w.Code, w.Header().Get("Content-Type"), w.Body)
		}
		if c := w.Header().Get("WWW-Authenticate"); c != "" {
			t.Errorf("a 400 carries the challenge %q", c)
		}
	})
	t.Run("a 401 names the token page and the command, in the challenge and the body", func(t *testing.T) {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/api/packages/http", nil)
		withRefusal(r)
		f.WriteError(w, r, errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "", errs.WithChallenge(`Bearer realm="quader"`)))
		const sentence = `Authentication required. Create a token at https://quader.example.com/ui/user-settings/tokens and ` +
			`store it with: dart pub token add https://quader.example.com/api/pub/it/main/`
		if got := w.Header().Get("WWW-Authenticate"); w.Code != http.StatusUnauthorized || got != `Bearer realm="pub", message="`+sentence+`"` {
			t.Fatalf("%d %q", w.Code, got)
		}
		if want := `{"error":{"code":"unauthenticated","message":"` + sentence + `"}}`; w.Body.String() != want {
			t.Errorf("body %s", w.Body)
		}
	})
	t.Run("a 403 escapes a quote of its sentence in the challenge", func(t *testing.T) {
		w := httptest.NewRecorder()
		f.WriteError(w, httptest.NewRequest(http.MethodGet, "/api/packages/http", nil),
			errs.E(errs.Forbidden, errs.CodeNameReserved, `The name "http" is reserved.`))
		if got := w.Header().Get("WWW-Authenticate"); w.Code != http.StatusForbidden || got != `Bearer realm="pub", message="The name \"http\" is reserved."` {
			t.Fatalf("%d %q", w.Code, got)
		}
	})
	t.Run("a 403 of the permission check names the permission the route needs", func(t *testing.T) {
		o := hostOptions()
		o.Allow = func(formats.Target) error { return errs.E(errs.Forbidden, errs.CodeForbidden, "") }
		h := formattest.NewHost(f, o)
		for path, want := range map[string]string{
			finalizePath("http", "1.0.0"): "This token may not publish to it/main: it lacks the permission deploy. Ask a manager of the repository for the role Developer.",
			"api/packages/http":           "This token may not read it/main: it lacks the permission read. Ask a manager of the repository for it.",
		} {
			r, err := send(h, http.MethodGet, path, nil, withRefusal)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Header().Get("WWW-Authenticate"); r.Code != http.StatusForbidden || got != `Bearer realm="pub", message="`+want+`"` {
				t.Errorf("%s: %d %q", path, r.Code, got)
			}
		}
	})
	t.Run("a 403 of the dispatcher's check names deploy at the three requests of a publish", func(t *testing.T) {
		for _, c := range []struct{ method, path, want string }{
			{http.MethodGet, pathNew, "publish"},
			{http.MethodPost, pathUpload, "publish"},
			{http.MethodGet, finalizePath("http", "1.0.0"), "publish"},
			{http.MethodGet, "api/packages/versions/versions/1.0.0", "read"},
			{http.MethodGet, "api/packages/http", "read"},
		} {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(c.method, "/api/pub/it/main/"+c.path, nil)
			withRefusal(r)
			f.WriteError(w, r, errs.E(errs.Forbidden, errs.CodeForbidden, ""))
			if got := w.Header().Get("WWW-Authenticate"); !strings.Contains(got, "This token may not "+c.want+" to it/main") &&
				!strings.Contains(got, "This token may not "+c.want+" it/main") {
				t.Errorf("%s %s: %q", c.method, c.path, got)
			}
		}
	})
	t.Run("a refusal of the upload is the XML the client prints there", func(t *testing.T) {
		w := httptest.NewRecorder()
		f.WriteError(w, httptest.NewRequest(http.MethodPost, "/api/pub/it/main/"+pathUpload, nil),
			errs.E(errs.Invalid, errs.CodePubInvalidUpload, "The part <file> of \"a's\"\x01 is missing & needed."))
		const want = `<?xml version="1.0" encoding="UTF-8"?><Error><Code>pub_invalid_upload</Code>` +
			`<Message>The part &lt;file&gt; of "a's"` + "\uFFFD" + ` is missing &amp; needed.</Message></Error>`
		if w.Code != http.StatusBadRequest || w.Body.String() != want || w.Header().Get("Content-Type") != "application/xml" {
			t.Fatalf("%d %q %s", w.Code, w.Header().Get("Content-Type"), w.Body)
		}
		if got, err := errs.ReadShape("pub", "application/xml", w.Body.Bytes()); err != nil || got.Code != "pub_invalid_upload" {
			t.Errorf("the shape's reader reads the upload's form as %+v, %v", got, err)
		}
	})
	t.Run("a 405 names the methods", func(t *testing.T) {
		w := httptest.NewRecorder()
		f.WriteError(w, httptest.NewRequest(http.MethodPut, "/api/packages/http", nil),
			errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "", errs.WithAllow(http.MethodGet, http.MethodHead)))
		if w.Code != http.StatusMethodNotAllowed || w.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("%d %q", w.Code, w.Header().Get("Allow"))
		}
	})
}

// TestR_PUB_005_AnotherVersionOfTheAPIIs406: an Accept that names only another version of the API answers 406 with the version Quader
// speaks; no Accept, a wildcard, JSON and version 2 are served. Milliseconds, no data.
func TestR_PUB_005_AnotherVersionOfTheAPIIs406(t *testing.T) {
	for accept, want := range map[string]bool{
		"":                                     true,
		"application/vnd.pub.v2+json":          true,
		"application/vnd.pub.v3+json, */*;q=0": false,
		"application/vnd.pub.v3+json":          false,
		"application/vnd.pub.v1+json, application/json": true,
		"*/*":       true,
		"text/html": true,
		"application/vnd.pub.v2+json;q=0, application/vnd.pub.v3+json": false,
	} {
		if ok, _ := acceptsVersion2(accept); ok != want {
			t.Errorf("Accept %q: served %v, want %v", accept, ok, want)
		}
	}
	h := formattest.NewHost(New(), hostOptions())
	if err := published(pubtest.Spec{Name: "http", Version: "1.0.0"})(h); err != nil {
		t.Fatal(err)
	}
	r, err := send(h, http.MethodGet, "api/packages/http", nil, func(r *http.Request) { r.Header.Set("Accept", "application/vnd.pub.v3+json") })
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"error":{"code":"not_acceptable","message":"This repository speaks version 2 of pub's repository API ` +
		`(application/vnd.pub.v2+json); the request asked for application/vnd.pub.v3+json. Use a Dart SDK of 2.15 or later."}}`
	if r.Code != http.StatusNotAcceptable || r.Body.String() != want || r.Header().Get("Vary") != "Accept" {
		t.Fatalf("%d %q %s", r.Code, r.Header().Get("Vary"), r.Body)
	}
}
