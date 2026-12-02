package httpserver

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/hopmark"
)

// R-REPO-025: the chain refuses a request that names more installations than hopmark.MaxHops, before stage 4 admits it, and
// passes the marks of every other request on in its context, the installation's own mark included: a local repository serves
// such a request, and only the remote engine refuses it. Unit tier, milliseconds, no data.
func TestR_REPO_025_TheChainPassesTheLoopMarksOn(t *testing.T) {
	own, other := hopmark.Of("this"), hopmark.Of("another")
	var seen []hopmark.Mark
	reached := 0
	chain := func(marks bool) http.Handler {
		return Chain{
			Router: newTestRouter("GET /x", func(_ http.ResponseWriter, r *http.Request) {
				reached++
				seen = hopmark.Received(r.Context())
			}),
			HopMarks: marks, MaxInFlight: 1,
		}.Handler()
	}
	h := chain(true)
	do := func(h http.Handler, via ...string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		for _, v := range via {
			r.Header.Add("Via", v)
		}
		h.ServeHTTP(rec, r)
		return rec
	}

	t.Run("R-REPO-025 more than MaxHops installations are answered 502 upstream_loop and reach no handler", func(t *testing.T) {
		reached = 0
		rec := do(h, strings.Repeat("1.1 "+string(other)+", ", hopmark.MaxHops+1))
		if rec.Code != http.StatusBadGateway || problemOf(t, rec).Code != errs.CodeUpstreamLoop || reached != 0 {
			t.Fatalf("%d %s, handler reached %d times", rec.Code, rec.Body, reached)
		}
	})
	t.Run("R-REPO-025 the own mark and another installation's are passed on to the handler", func(t *testing.T) {
		reached = 0
		rec := do(h, "1.1 ingress", "1.1 "+string(other)+", 1.1 "+string(own))
		if rec.Code != http.StatusOK || reached != 1 || !slices.Equal(seen, []hopmark.Mark{other, own}) {
			t.Fatalf("%d, seen %v", rec.Code, seen)
		}
		if rec := do(h); rec.Code != http.StatusOK || reached != 2 || seen != nil {
			t.Fatalf("%d, seen %v", rec.Code, seen)
		}
	})
	t.Run("R-REPO-025 a chain without HopMarks reads no mark", func(t *testing.T) {
		reached = 0
		rec := do(chain(false), strings.Repeat("1.1 "+string(other)+", ", hopmark.MaxHops+1))
		if rec.Code != http.StatusOK || reached != 1 || seen != nil {
			t.Fatalf("%d, seen %v", rec.Code, seen)
		}
	})
}
