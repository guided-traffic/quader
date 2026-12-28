package engine

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/hex/etf"
)

// TestR_PUB_023_TheBastionAnswersInThePubShape: the shape pub carries the code and the detail in {"error": {"code", "message"}}
// of application/vnd.pub.v2+json, the challenge Bearer realm="pub" with the detail on a 401 and a 403 (in place of the challenge
// the error names), none on a 429 and a 503, which keep their Retry-After, and no body on a HEAD. The body reads as no other shape.
// Milliseconds, no request.
func TestR_PUB_023_TheBastionAnswersInThePubShape(t *testing.T) {
	answers := []struct {
		e         *errs.Error
		challenge string
	}{
		{
			e:         errs.E(errs.Unauthenticated, errs.CodeCredentialsRequired, "A credential that may read this repository is needed.", errs.WithChallenge(`Basic realm="quader"`)),
			challenge: `Bearer realm="pub", message="A credential that may read this repository is needed."`,
		},
		{errReadOnly(), `Bearer realm="pub", message="` + errs.ReadOnlyDetail + `"`},
		{errs.E(errs.RateLimited, iface.CodeRateLimited, "Too many requests from this address. Try again in 14 minutes.", errs.WithRetryAfter(30*time.Second)), ""},
		{errBusy(), ""},
	}
	others := []iface.ErrorShape{iface.ErrorShapeProblem, iface.ErrorShapeNPM, iface.ErrorShapeText, iface.ErrorShapeDistribution, iface.ErrorShapeGalaxy}
	for _, a := range answers {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			r := httptest.NewRequestWithContext(errs.WithBastionAnswer(context.Background()), method, "https://packages.example.com/api/x/web/r/api/packages/versions/new", nil)
			w := httptest.NewRecorder()
			writeShaped(w, r, iface.ErrorShapePub, a.e)
			what := a.e.Code + " " + method
			if w.Code != a.e.Status() {
				t.Fatalf("%s: status %d, want %d", what, w.Code, a.e.Status())
			}
			if got := w.Header().Get("WWW-Authenticate"); got != a.challenge {
				t.Errorf("%s: WWW-Authenticate %q, want %q", what, got, a.challenge)
			}
			if a.e.RetryAfter > 0 && w.Header().Get("Retry-After") != retrySeconds(a.e.RetryAfter) {
				t.Errorf("%s: Retry-After %q", what, w.Header().Get("Retry-After"))
			}
			if w.Header().Get("Content-Type") != errs.PubContentType || w.Header().Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s: %v", what, w.Header())
			}
			if method == http.MethodHead {
				if w.Body.Len() != 0 {
					t.Errorf("%s: a body of %d bytes", what, w.Body.Len())
				}
				continue
			}
			want := `{"error":{"code":"` + a.e.Code + `","message":"` + a.e.Detail + `"}}`
			if w.Body.String() != want {
				t.Errorf("%s: the body\n%s\nwant\n%s", what, w.Body, want)
			}
			got, err := errs.ReadShape(iface.ErrorShapePub, w.Header().Get("Content-Type"), w.Body.Bytes())
			if err != nil || got.Code != a.e.Code || got.Detail != a.e.Detail {
				t.Errorf("%s: %+v %v", what, got, err)
			}
			for _, other := range others {
				if _, err := errs.ReadShape(other, w.Header().Get("Content-Type"), w.Body.Bytes()); err == nil {
					t.Errorf("%s reads as %s as well: %s", what, other, w.Body)
				}
			}
		}
	}
	// The five shapes before it read as none of pub, and carry no challenge on a 403.
	for _, other := range others {
		w := httptest.NewRecorder()
		writeShaped(w, httptest.NewRequestWithContext(errs.WithBastionAnswer(context.Background()), http.MethodGet, "https://packages.example.com/api/x/web/r/p", nil), other, errReadOnly())
		if _, err := errs.ReadShape(iface.ErrorShapePub, w.Header().Get("Content-Type"), w.Body.Bytes()); err == nil || w.Header().Get("WWW-Authenticate") != "" {
			t.Errorf("%s reads as pub or carries a challenge: %v %s", other, w.Header(), w.Body)
		}
	}
}

// TestR_PUB_023_ThePubChallengeKeepsADetailToOneQuotedString: a quote and a backslash in the detail are escaped, a control
// character becomes a space and a character outside ASCII a question mark, so the header stays one line that dart pub's parser
// reads (a quoted-string of http_parser: no control character, a backslash only before the character it escapes). The JSON body
// keeps the detail as it is. Microseconds.
func TestR_PUB_023_ThePubChallengeKeepsADetailToOneQuotedString(t *testing.T) {
	cases := map[string]string{
		`The repository "web/pub" is read-only.`: `Bearer realm="pub", message="The repository \"web/pub\" is read-only."`,
		`a\b`:                                    `Bearer realm="pub", message="a\\b"`,
		"two\r\nlines\tand\x00\x7f":              `Bearer realm="pub", message="two  lines and  "`,
		"Müller ✓":                               `Bearer realm="pub", message="M?ller ?"`,
		"bad \xff byte":                          `Bearer realm="pub", message="bad ? byte"`,
		"":                                       `Bearer realm="pub", message=""`,
	}
	for detail, want := range cases {
		if got := errs.PubChallenge(detail); got != want {
			t.Errorf("%q: %s, want %s", detail, got, want)
		}
	}
	detail := `Publishing "acme_core" needs the permission deploy.`
	w := httptest.NewRecorder()
	r := httptest.NewRequestWithContext(errs.WithBastionAnswer(context.Background()), http.MethodGet, "https://packages.example.com/api/x/web/r/p", nil)
	writeShaped(w, r, iface.ErrorShapePub, errs.E(errs.Forbidden, errs.CodeForbidden, detail))
	if got := w.Header().Get("WWW-Authenticate"); got != `Bearer realm="pub", message="Publishing \"acme_core\" needs the permission deploy."` {
		t.Errorf("the 403's challenge %s", got)
	}
	if got, err := errs.ReadShape(iface.ErrorShapePub, w.Header().Get("Content-Type"), w.Body.Bytes()); err != nil || got.Detail != detail {
		t.Errorf("the body: %+v %v %s", got, err, w.Body)
	}
	if !strings.Contains(w.Body.String(), `\"acme_core\"`) {
		t.Errorf("the body is no JSON string of the detail: %s", w.Body)
	}
}

// TestR_PUB_023_EveryShapeOfTheCatalogIsOneOfTheInterface: a format may declare only a shape a Bastion knows; the catalog's
// list and the interface's agree, pub and erlang-term included. Microseconds.
func TestR_PUB_023_EveryShapeOfTheCatalogIsOneOfTheInterface(t *testing.T) {
	shapes := catalog.ErrorShapes()
	if len(shapes) != 7 || !slices.Contains(shapes, catalog.ShapePub) || !slices.Contains(shapes, catalog.ShapeErlangTerm) {
		t.Fatalf("the catalog's shapes %q", shapes)
	}
	for _, s := range shapes {
		if !iface.ErrorShape(s).Valid() {
			t.Errorf("the catalog's shape %q is none of the interface's", s)
		}
	}
}

// TestR_HEX_026_TheBastionAnswersBelowAPIInErlangTerms: the shape erlang-term is, below <repository>/api/, the term with "message" and
// "status" that the format hex writes, byte for byte, and the line of the shape text on every other path, with the answer's status, its
// Retry-After and its challenge, and no body on a HEAD (formats/hex.md Q-HEX-8120). Microseconds, no request.
func TestR_HEX_026_TheBastionAnswersBelowAPIInErlangTerms(t *testing.T) {
	answers := []*errs.Error{
		errReadOnly(),
		errs.E(errs.Unauthenticated, errs.CodeInvalidToken, "The token is not valid.", errs.WithChallenge(`Basic realm="quader"`)),
		errs.E(errs.RateLimited, iface.CodeRateLimited, "Too many requests from this address. Try again in 14 minutes.", errs.WithRetryAfter(14*time.Minute)),
		errBusy(),
		errs.E(errs.NotFound, errs.CodeNotFound, "Größe ✓ \"x\"\n"),
	}
	for path, term := range map[string]bool{
		"api/packages/acme_core/releases": true, "api/": true,
		"packages/acme_core": false, "tarballs/acme_core-1.0.0.tar": false, "api": false, "apix/y": false, "x/api/y": false,
	} {
		for _, e := range answers {
			for _, method := range []string{http.MethodPost, http.MethodHead} {
				r := httptest.NewRequestWithContext(errs.WithBastionAnswer(context.Background()), method, "https://packages.example.com/api/hex/web/hex-local/"+path, nil)
				w := httptest.NewRecorder()
				writeShaped(w, r, iface.ErrorShapeErlangTerm, e)
				what := method + " " + path + " " + e.Code
				if w.Code != e.Status() || w.Header().Get("WWW-Authenticate") != e.Challenge ||
					(e.RetryAfter > 0 && w.Header().Get("Retry-After") != retrySeconds(e.RetryAfter)) {
					t.Errorf("%s: %d %v", what, w.Code, w.Header())
				}
				want, media := []byte(oneLine(e.Code+": "+e.Detail)), "text/plain; charset=utf-8"
				if term {
					var err error
					if want, err = etf.Encode(etf.Map{{Key: "status", Value: int64(e.Status())}, {Key: "message", Value: e.Detail}}); err != nil {
						t.Fatal(err)
					}
					media = etf.ContentType
				}
				if got := w.Header().Get("Content-Type"); got != media {
					t.Errorf("%s: Content-Type %q, want %q", what, got, media)
				}
				if method == http.MethodHead {
					want = nil
				}
				if !bytes.Equal(w.Body.Bytes(), want) {
					t.Errorf("%s: the body\n%q\nwant\n%q", what, w.Body, want)
				}
			}
		}
	}
}
