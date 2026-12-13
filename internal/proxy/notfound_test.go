package proxy

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
)

// TestR_AUTHZ_016_AFileMissingUpstreamAnswersAsAHiddenOne: a remote's file the upstream answers 404 for, and the same file again from
// the negative entry that answer left, answer the problem of a hidden file byte for byte (code and detail), so a caller cannot tell a
// file an endpoint's exposure rules or the repository's patterns hide from one the upstream lacks; the cause stays for the log. Unit,
// one engine in front of a test upstream, two requests without a body; milliseconds.
func TestR_AUTHZ_016_AFileMissingUpstreamAnswersAsAHiddenOne(t *testing.T) {
	w := newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) { rw.WriteHeader(http.StatusNotFound) })
	problem := func(err error) string {
		t.Helper()
		p, _ := errs.ProblemOf(err, "", "")
		b, jerr := json.Marshal(p)
		if jerr != nil {
			t.Fatal(jerr)
		}
		return string(b)
	}
	hidden := problem(authz.NotFound())
	for _, from := range []string{"the upstream's 404", "the negative entry"} {
		rq := w.artifact("org/acme/lib/1.0/lib-1.0.jar")
		rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
		r := httptest.NewRequest(http.MethodGet, "/org/acme/lib/1.0/lib-1.0.jar", nil)
		err := w.e.Artifact(context.Background(), rq, httptest.NewRecorder(), r)
		if got := problem(err); got != hidden {
			t.Errorf("from %s the answer is %s, a hidden file's %s", from, got, hidden)
		}
		if !errs.IsAbsent(err) || !errors.Is(err, errs.ErrUpstreamMissing) {
			t.Errorf("from %s the 404 is not marked absent or lost its cause: %v", from, err)
		}
		if ee, _ := errs.As(err); from == "the negative entry" && !strings.Contains(ee.Headers["Cache-Status"], "detail=negative") {
			t.Errorf("the second request was not answered from the negative entry: Cache-Status %q", ee.Headers["Cache-Status"])
		}
	}
}
