package composer

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_COMPOSER_008_EachStatusAnswersInComposersShape: every error of a Composer route is application/json with the members error and
// code, the detail first (Composer prints the first 200 bytes); a 401 carries the Basic challenge Composer answers, a 405 its Allow, a
// 429 and a 503 their Retry-After in whole seconds.
func TestR_COMPOSER_008_EachStatusAnswersInComposersShape(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
		header string
		value  string
	}{
		{errs.E(errs.Invalid, errs.CodeValidation, "The request is malformed."), 400, errs.CodeValidation, "", ""},
		{errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "A credential is needed."), 401, errs.CodeUnauthenticated, "WWW-Authenticate", `Basic realm="quader"`},
		{errs.E(errs.Forbidden, errs.CodeForbidden, "deploy is not granted."), 403, errs.CodeForbidden, "", ""},
		{errs.NotFoundBecause("the repository holds no archive acme/hello 9.0.0"), 404, errs.CodeNotFound, "", ""},
		{errs.E(errs.MethodNotAllowed, errs.CodeMethodNotAllowed, "No upload here.", errs.WithAllow("GET", "HEAD")), 405, errs.CodeMethodNotAllowed, "Allow", "GET, HEAD"},
		{versionExists("acme/hello", "1.0.0"), 409, errs.CodeComposerVersionExists, "", ""},
		{errs.E(errs.TooLarge, errs.CodeTooLarge, "The archive is larger than the repository takes."), 413, errs.CodeTooLarge, "", ""},
		{errs.E(errs.Unprocessable, errs.CodeComposerArchiveMismatch, "The archive names another package."), 422, errs.CodeComposerArchiveMismatch, "", ""},
		{errs.E(errs.RateLimited, errs.CodeRateLimited, "Slow down.", errs.WithRetryAfter(1500*time.Millisecond)), 429, errs.CodeRateLimited, "Retry-After", "2"},
		{errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream failed."), 502, errs.CodeUpstreamFailed, "", ""},
		{retryLater("acme/hello"), 503, errs.CodeShadowCheckUnavailable, "Retry-After", "1"},
	}
	f := New()
	for _, c := range cases {
		w := httptest.NewRecorder()
		f.WriteError(w, httptest.NewRequest(http.MethodPut, "/api/composer/acme/php/acme/hello/1.0.0.zip", nil), c.err)
		var b errorBody
		if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
			t.Fatalf("%d: body %q: %v", c.status, w.Body.String(), err)
		}
		if w.Code != c.status || b.Code != c.code || b.Error == "" || w.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%d: got %d %q %+v", c.status, w.Code, w.Header().Get("Content-Type"), b)
		}
		if c.header != "" && w.Header().Get(c.header) != c.value {
			t.Errorf("%d: %s = %q, want %q", c.status, c.header, w.Header().Get(c.header), c.value)
		}
		if raw := w.Body.String(); len(raw) < 12 || raw[:10] != `{"error":"` {
			t.Errorf("%d: the detail does not lead the body: %s", c.status, raw)
		}
	}
}

// TestR_COMPOSER_005_AnAbsentPackageAnswers404WithoutABody: the document of a name the repository does not hold answers 404 and no body,
// as Packagist's, so that Composer reads the package as absent; an absent archive answers 404 with the body of R-COMPOSER-008.
func TestR_COMPOSER_005_AnAbsentPackageAnswers404WithoutABody(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	for _, p := range []string{"p2/acme/absent.json", "p2/acme/absent~dev.json"} {
		r, err := send(h, http.MethodGet, p, nil)
		if err != nil || r.Code != http.StatusNotFound || r.Body.Len() != 0 {
			t.Fatalf("%s: %v %d %q", p, err, r.Code, r.Body.String())
		}
	}
	r, err := send(h, http.MethodGet, "acme/absent/1.0.0.zip", nil)
	if err != nil || r.Code != http.StatusNotFound || r.Body.Len() == 0 {
		t.Fatalf("archive: %v %d %q", err, r.Code, r.Body.String())
	}
}
