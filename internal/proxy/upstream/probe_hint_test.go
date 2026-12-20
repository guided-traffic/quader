package upstream

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/outbound"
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

// factsOfAPI names what an API answer of hintfmt says: the body it read.
func factsOfAPI(a catalog.ProbeAnswer) []catalog.ProbeFact {
	return []catalog.ProbeFact{{Name: "api", Value: string(a.Body)}}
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
// address asked, the status, the media type, the header (Q-ARCH-1406) and the body bounded at 64 KiB, and a hint the format gives fails the stage Format with
// its code and the format's sentence (api-and-ui.md R-UI-288), the answer folded beside it. An API answer gives no hint, and so does a
// format without a hook. An answer the hint passes carries the facts the format names of it on the stage Format (R-UI-288).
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
			w.Header().Set("X-Api-Capabilities", "revisions")
			_, _ = w.Write([]byte(`{"api":true}`))
		}
	}))
	t.Cleanup(srv.Close)
	f := newFixture(t, fixtureOpts{servers: []*httptest.Server{srv}})
	test := func(id int64, format, path string) outbound.TestResult {
		r := repo(id, "r"+strconv.FormatInt(id, 10), 1)
		r.Format = format
		return f.clients.TestSaved(t.Context(), r, settings(srv.URL+path+"?sig=abc", repository.AuthNone), "", nil)
	}

	res := test(301, "hintfmt", "/site/")
	if fm := wantFailure(t, res, "format", "hintfmt_api_expected"); fm.Detail != srv.URL+"/site/ answered a page." ||
		fm.Exchange == nil || fm.Exchange.Status != http.StatusOK || factOf(fm, "contentType") != "text/html; charset=utf-8" {
		t.Fatalf("a page: %+v", fm)
	}
	if a := lastHinted(t); a.Status != http.StatusOK || a.ContentType != "text/html; charset=utf-8" || a.Cut ||
		string(a.Body) != "<!doctype html><title>Welcome</title>" || a.Address != srv.URL+"/site/" {
		t.Fatalf("the hook read %+v", a)
	}

	wantFailure(t, test(302, "hintfmt", "/long/"), "format", "hintfmt_api_expected")
	if a := lastHinted(t); !a.Cut || len(a.Body) != maxProbeBody {
		t.Fatalf("a long answer: cut %v, %d bytes", a.Cut, len(a.Body))
	}

	api := test(303, "hintfmt", "/api/")
	wantPassed(t, api)
	if a := lastHinted(t); a.Header.Get("X-Api-Capabilities") != "revisions" {
		t.Errorf("the hook read the header %v, want the answer's", a.Header)
	}
	if i := slices.IndexFunc(api.Stages, func(s outbound.Stage) bool { return s.Name == StageFormat }); i < 0 ||
		factOf(api.Stages[i], "api") != `{"api":true}` {
		t.Errorf("the stage Format of an API answer: stages %+v, want the format's facts", api.Stages)
	}
	wantPassed(t, test(304, "indexfmt", "/site/"))
}
