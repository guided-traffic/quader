package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// stalledIndex is an index state whose build never publishes: each wait lasts its whole maximum.
type stalledIndex struct {
	maxWait time.Duration
	mu      sync.Mutex
	waited  []time.Duration // the maximum of each wait
}

func (f *stalledIndex) State(context.Context, int64) ([]DebSuiteState, error) {
	return []DebSuiteState{{Suite: "stable", ChangeSeq: 7, PublishedSeq: 6, Generation: 3, State: "pending"}}, nil
}

func (f *stalledIndex) Wait(ctx context.Context, _ int64, suite string, _ int64, maxWait time.Duration) (DebSuiteState, bool, error) {
	f.mu.Lock()
	f.waited = append(f.waited, maxWait)
	f.mu.Unlock()
	cur := DebSuiteState{Suite: suite, ChangeSeq: 7, PublishedSeq: 6, State: "pending"}
	select {
	case <-ctx.Done():
		return cur, true, ctx.Err()
	case <-time.After(maxWait):
		return cur, true, nil
	}
}

func (f *stalledIndex) MaxWait() time.Duration { return f.maxWait }

// TestR_DEB_014_AWaitForAnswersTheStateBeforeTheHandlerBound: a waitFor on a change no build publishes in time ends before the
// request's handler bound (api.handler_timeout) and answers 200 with the state it reached, also when deb.index_wait_max is longer than
// the bound; the CI run 49375386632 got 503 handler_timeout for a wait whose maximum equalled the bound (Q-DEB-167). Unit, about 0.3 s
// (one bound of 300 ms), no data.
func TestR_DEB_014_AWaitForAnswersTheStateBeforeTheHandlerBound(t *testing.T) {
	const bound = 300 * time.Millisecond
	idx := &stalledIndex{maxWait: 10 * time.Second}
	local := repository.Repository{ID: "11", Name: qname.Repo{Project: "web", Key: "deb-local"}, Class: repository.Local, Format: "deb"}
	s := &Server{o: Options{
		Deb:      DebServices{Index: idx},
		Packages: PackageServices{Reader: packagesReader{repos: map[string]repository.Repository{"deb-local": local}}},
	}}
	waitFor := "stable:7,testing:2"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.GetDebIndexState(w, r, "web", "deb-local", gen.GetDebIndexStateParams{WaitFor: &waitFor})
	})
	rec := httptest.NewRecorder()
	start := time.Now()
	httpserver.Bound(h, bound, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/projects/web/repositories/deb-local/deb/index", nil))
	took := time.Since(start)

	var body struct {
		Suites []suiteJSON `json:"suites"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d after %s, want 200 with the state before the bound: %s", rec.Code, took, rec.Body.String())
	}
	if len(body.Suites) != 1 || body.Suites[0].State != "pending" || body.Suites[0].PublishedSeq != 6 {
		t.Errorf("suites = %+v, want stable pending at 6", body.Suites)
	}
	if took >= bound {
		t.Errorf("answered after %s, want before the bound of %s", took, bound)
	}
	idx.mu.Lock()
	defer idx.mu.Unlock()
	var sum time.Duration
	for _, d := range idx.waited {
		sum += d
	}
	if len(idx.waited) == 0 || sum >= bound {
		t.Errorf("the waits had the maxima %v, want one budget below the bound of %s", idx.waited, bound)
	}
}

// TestR_DEB_014_AWaitForWithoutABoundWaitsItsMaximum: outside a bounded handler (an exempt one, a test) the wait's budget is
// deb.index_wait_max alone. Unit, microseconds, no data.
func TestR_DEB_014_AWaitForWithoutABoundWaitsItsMaximum(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 34, 0, 0, time.UTC)
	if got := indexWaitEnd(context.Background(), now, 30*time.Second); !got.Equal(now.Add(30 * time.Second)) {
		t.Errorf("indexWaitEnd without a bound = %s, want now + 30s", got.Sub(now))
	}
}
