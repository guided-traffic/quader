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

// R-REPO-025: the chain refuses a request that carries the installation's own loop mark, before stage 4 admits it, and passes
// the marks of every other request on in its context. Unit tier, milliseconds, no data.
func TestR_REPO_025_TheChainRefusesARequestThatCameBack(t *testing.T) {
	own, other := hopmark.Of("this"), hopmark.Of("another")
	var self hopmark.Self
	self.Set(own)
	var seen []hopmark.Mark
	reached := 0
	h := Chain{
		Router: newTestRouter("GET /x", func(_ http.ResponseWriter, r *http.Request) {
			reached++
			seen = hopmark.Received(r.Context())
		}),
		HopMark: &self, MaxInFlight: 1,
	}.Handler()
	do := func(via ...string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/x", nil)
		for _, v := range via {
			r.Header.Add("Via", v)
		}
		h.ServeHTTP(rec, r)
		return rec
	}

	t.Run("R-REPO-025 a request with the own mark is answered 502 upstream_loop and reaches no handler", func(t *testing.T) {
		reached = 0
		rec := do("1.1 ingress", "1.1 "+string(other)+", 1.1 "+string(own))
		if rec.Code != http.StatusBadGateway || problemOf(t, rec).Code != errs.CodeUpstreamLoop || reached != 0 {
			t.Fatalf("%d %s, handler reached %d times", rec.Code, rec.Body, reached)
		}
	})
	t.Run("R-REPO-025 more than MaxHops installations are a loop as well", func(t *testing.T) {
		reached = 0
		if rec := do(strings.Repeat("1.1 "+string(other)+", ", hopmark.MaxHops+1)); rec.Code != http.StatusBadGateway || reached != 0 {
			t.Fatalf("%d", rec.Code)
		}
	})
	t.Run("R-REPO-025 another installation's mark is passed on to the upstream requests the request causes", func(t *testing.T) {
		reached = 0
		if rec := do("1.1 ingress, 1.1 " + string(other)); rec.Code != http.StatusOK || reached != 1 || !slices.Equal(seen, []hopmark.Mark{other}) {
			t.Fatalf("%d, seen %v", rec.Code, seen)
		}
		if rec := do(); rec.Code != http.StatusOK || reached != 2 || seen != nil {
			t.Fatalf("%d, seen %v", rec.Code, seen)
		}
	})
	t.Run("R-REPO-025 a replica that has not read its incarnation refuses nothing", func(t *testing.T) {
		var none hopmark.Self
		rec := httptest.NewRecorder()
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		r.Header.Set("Via", "1.1 "+string(own))
		passed := false
		RefuseLoops(&none)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { passed = true })).ServeHTTP(rec, r)
		if !passed {
			t.Fatal("refused without a mark of its own")
		}
	})
}
