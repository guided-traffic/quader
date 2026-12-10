package v1

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	httpcaller "github.com/guided-traffic/quader/internal/httpserver/caller"
)

// R-REPO-024 (H-971 narrowed): the upstream tests take a unit of the caller's budget before the probe; above it the answer is 429 with
// Retry-After and nothing is probed, and another principal keeps its own budget. A limiter of burst 2 on the replica's memory, both
// operations share it; milliseconds, no upstream.
func TestR_REPO_024_TheUpstreamTestsOfAPrincipalAreBounded(t *testing.T) {
	ls, err := kv.NewLimiterSet(kv.LimiterOptions{Now: func() time.Time { return time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	p := &recordingProber{}
	s := upstreamServer(t, p)
	s.o.UpstreamTests = ls.NewLimiter(LimiterUpstreamTests, kv.ScopeCluster, 1.0/3600, 2)
	test := func(principal string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/projects/it/upstream-tests",
			strings.NewReader(`{"format":"npmlike","remote":{"authMode":"bearer","password":{"value":"tok"}}}`))
		r.Header.Set("Content-Type", "application/json")
		r = r.WithContext(httpcaller.WithPrincipal(r.Context(), httpcaller.Principal{Kind: httpcaller.KindUser, ID: principal, Name: principal}))
		w := httptest.NewRecorder()
		s.TestUpstream(w, r, "it")
		return w
	}
	for i := range 2 {
		if w := test("u-alice"); w.Code != http.StatusOK {
			t.Fatalf("test %d: %d %s", i, w.Code, w.Body)
		}
	}
	p.got.Format = ""
	w := test("u-alice")
	if w.Code != http.StatusTooManyRequests || w.Header().Get("Retry-After") == "" || !strings.Contains(w.Body.String(), "rate_limited") {
		t.Fatalf("the third test: %d %q %s", w.Code, w.Header().Get("Retry-After"), w.Body)
	}
	if p.got.Format != "" {
		t.Fatal("the refused test was probed")
	}
	if w := test("u-bob"); w.Code != http.StatusOK {
		t.Fatalf("another principal: %d %s", w.Code, w.Body)
	}
}
