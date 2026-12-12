package upstream

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/repository"
)

// hinted records the answers the test format's hook read.
var hinted struct {
	sync.Mutex
	answers []catalog.ProbeAnswer
}

// hintOfPages is the hook of the test format hintfmt: a web page is no API of it.
func hintOfPages(a catalog.ProbeAnswer) (catalog.ProbeHint, bool) {
	hinted.Lock()
	hinted.answers = append(hinted.answers, a)
	hinted.Unlock()
	if !a.WebPage() {
		return catalog.ProbeHint{}, false
	}
	return catalog.ProbeHint{Code: "hintfmt_api_expected", Message: a.Address + " answered a page."}, true
}

func lastHinted(t *testing.T) catalog.ProbeAnswer {
	t.Helper()
	hinted.Lock()
	defer hinted.Unlock()
	if len(hinted.answers) == 0 {
		t.Fatal("the format's hook read no answer")
	}
	return hinted.answers[len(hinted.answers)-1]
}

// TestR_REPO_024_TheFormatReadsTheProbesAnswerForAHint: the upstream test hands the answer to the format's hook (ADR-329), with the
// address asked, the status, the media type and the body bounded at 64 KiB, and carries the hint the format gives, while the verdict
// stays the status's: a page that answers 200 is still answered. An API answer gives no hint, and so does a format without a hook.
func TestR_REPO_024_TheFormatReadsTheProbesAnswerForAHint(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.HasPrefix(r.URL.Path, "/site/"):
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte("<!doctype html><title>Welcome</title>"))
		case strings.HasPrefix(r.URL.Path, "/long/"):
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(strings.Repeat("x", maxProbeBody+10)))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"api":true}`))
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(id int64, format, path string) repository.UpstreamTestResult {
		r := repo(id, "r"+strconv.FormatInt(id, 10), 1)
		r.Format = format
		return f.clients.TestSaved(t.Context(), r, settings(srv.URL+path+"?sig=abc", repository.AuthNone), "")
	}

	res := test(301, "hintfmt", "/site/")
	if res.Verdict != VerdictAnswered || res.Hint == nil || res.Hint.Code != "hintfmt_api_expected" ||
		res.Hint.Message != srv.URL+"/site/ answered a page." {
		t.Fatalf("a page: verdict %q, hint %+v", res.Verdict, res.Hint)
	}
	if a := lastHinted(t); a.Status != http.StatusOK || a.ContentType != "text/html; charset=utf-8" || a.Cut ||
		string(a.Body) != "<!doctype html><title>Welcome</title>" || a.Address != srv.URL+"/site/" {
		t.Fatalf("the hook read %+v", a)
	}

	if res = test(302, "hintfmt", "/long/"); res.Hint == nil {
		t.Fatal("a long page: no hint")
	}
	if a := lastHinted(t); !a.Cut || len(a.Body) != maxProbeBody {
		t.Fatalf("a long answer: cut %v, %d bytes", a.Cut, len(a.Body))
	}

	if res = test(303, "hintfmt", "/api/"); res.Verdict != VerdictAnswered || res.Hint != nil {
		t.Fatalf("an API answer: verdict %q, hint %+v", res.Verdict, res.Hint)
	}
	if res = test(304, "indexfmt", "/site/"); res.Verdict != VerdictAnswered || res.Hint != nil {
		t.Fatalf("a format without a hook: verdict %q, hint %+v", res.Verdict, res.Hint)
	}
}
