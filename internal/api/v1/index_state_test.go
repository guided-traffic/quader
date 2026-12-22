package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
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

func (f *stalledIndex) State(context.Context, int64) ([]IndexUnitState, error) {
	return []IndexUnitState{{Unit: "stable", ChangeSeq: 7, PublishedSeq: 6, Generation: 3, State: "pending"}}, nil
}

func (f *stalledIndex) Wait(ctx context.Context, _ int64, unit string, _ int64, maxWait time.Duration) (IndexUnitState, bool, error) {
	f.mu.Lock()
	f.waited = append(f.waited, maxWait)
	f.mu.Unlock()
	cur := IndexUnitState{Unit: unit, ChangeSeq: 7, PublishedSeq: 6, State: "pending"}
	select {
	case <-ctx.Done():
		return cur, true, ctx.Err()
	case <-time.After(maxWait):
		return cur, true, nil
	}
}

func (f *stalledIndex) MaxWait() time.Duration { return f.maxWait }

// TestR_API_090_AWaitForAnswersTheStateBeforeTheHandlerBound: a waitFor on a change no build publishes in time ends before the
// request's handler bound (api.handler_timeout) and answers 200 with the state it reached, also when deb.index_wait_max is longer than
// the bound; the CI run 49375386632 got 503 handler_timeout for a wait whose maximum equalled the bound (Q-DEB-167). Unit, about 0.3 s
// (one bound of 300 ms), no data.
func TestR_API_090_AWaitForAnswersTheStateBeforeTheHandlerBound(t *testing.T) {
	const bound = 300 * time.Millisecond
	idx := &stalledIndex{maxWait: 10 * time.Second}
	local := repository.Repository{ID: "11", Name: qname.Repo{Project: "web", Key: "deb-local"}, Class: repository.Local, Format: "deb"}
	s := &Server{o: Options{
		IndexStates: map[string]IndexStateService{"deb": idx},
		Reindexers:  map[string]Reindexer{"deb": asPort(&debdata.Store{}, &fakeReindexer{kind: "deb-index"})},
		Packages:    PackageServices{Reader: packagesReader{repos: map[string]repository.Repository{"deb-local": local}}},
	}}
	waitFor := "stable:7,testing:2"
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.GetIndexState(w, r, "web", "deb-local", gen.GetIndexStateParams{WaitFor: &waitFor})
	})
	rec := httptest.NewRecorder()
	start := time.Now()
	httpserver.Bound(h, bound, nil).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/projects/web/repositories/deb-local/index", nil))
	took := time.Since(start)

	var body struct {
		Units []indexUnitJSON `json:"units"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("status %d after %s, want 200 with the state before the bound: %s", rec.Code, took, rec.Body.String())
	}
	if len(body.Units) != 1 || body.Units[0].State != "pending" || body.Units[0].PublishedSeq != 6 {
		t.Errorf("units = %+v, want stable pending at 6", body.Units)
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

// TestR_API_090_AWaitForWithoutABoundWaitsItsMaximum: outside a bounded handler (an exempt one, a test) the wait's budget is the
// format's index_wait_max alone. Unit, microseconds, no data.
func TestR_API_090_AWaitForWithoutABoundWaitsItsMaximum(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 34, 0, 0, time.UTC)
	if got := indexWaitEnd(context.Background(), now, 30*time.Second); !got.Equal(now.Add(30 * time.Second)) {
		t.Errorf("indexWaitEnd without a bound = %s, want now + 30s", got.Sub(now))
	}
}

// TestR_API_090_OnlyARepositoryWithAnIndexOfItsOwnHasAState: the read answers by the rule the reindex answers with (keepsIndex,
// Q-REPO-682), with the formats' real data ports: a local or virtual Debian or RPM repository and a local apk one answer their units; a
// virtual apk repository, which merges its members at each request (R-APK-018), a remote and a repository of a format that builds no
// index answer 422 not_applicable. Unit, microseconds, no data.
func TestR_API_090_OnlyARepositoryWithAnIndexOfItsOwnHasAState(t *testing.T) {
	repos := map[string]repository.Repository{}
	add := func(id, key string, class repository.Class, format string) {
		repos[key] = repository.Repository{ID: id, Name: qname.Repo{Project: "web", Key: key}, Class: class, Format: format}
	}
	add("11", "deb-local", repository.Local, "deb")
	add("12", "deb-remote", repository.Remote, "deb")
	add("13", "deb-virtual", repository.Virtual, "deb")
	add("14", "rpm-local", repository.Local, "rpm")
	add("15", "rpm-virtual", repository.Virtual, "rpm")
	add("16", "apk-local", repository.Local, "apk")
	add("17", "apk-virtual", repository.Virtual, "apk")
	add("18", "apk-remote", repository.Remote, "apk")
	add("19", "npm-local", repository.Local, "npm")
	idx := &stalledIndex{maxWait: time.Second}
	s := &Server{o: Options{
		IndexStates: map[string]IndexStateService{"deb": idx, "rpm": idx, "apk": idx},
		Reindexers: map[string]Reindexer{
			"deb": asPort(&debdata.Store{}, &fakeReindexer{kind: "deb-index"}), "rpm": asPort(&rpmdata.Store{}, &fakeReindexer{kind: "rpm-index"}),
			"apk": asPort(&apkdata.Store{}, &fakeReindexer{kind: "apk-index"}), "npm": &fakeReindexer{kind: "npm-reindex"},
		},
		Packages: PackageServices{Reader: packagesReader{repos: repos}},
	}}
	read := func(key string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.GetIndexState(rec, httptest.NewRequest(http.MethodGet, "/api/v1/projects/web/repositories/"+key+"/index", nil), "web", key, gen.GetIndexStateParams{})
		return rec
	}
	for _, key := range []string{"deb-remote", "apk-virtual", "apk-remote", "npm-local"} {
		if rec := read(key); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), `"not_applicable"`) {
			t.Errorf("%s: %d %s, want 422 not_applicable", key, rec.Code, rec.Body)
		}
	}
	for _, key := range []string{"deb-local", "deb-virtual", "rpm-local", "rpm-virtual", "apk-local"} {
		rec := read(key)
		var body struct {
			Units []map[string]any `json:"units"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK || len(body.Units) != 1 {
			t.Fatalf("%s: %d %s, want 200 with its unit", key, rec.Code, rec.Body)
		}
		if u := body.Units[0]; u["unit"] != "stable" || u["state"] != "pending" {
			t.Errorf("%s: unit = %v", key, u)
		}
	}
}
