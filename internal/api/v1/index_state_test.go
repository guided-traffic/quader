package v1

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/errs"
	apkdata "github.com/guided-traffic/quader/internal/formatdata/apk"
	debdata "github.com/guided-traffic/quader/internal/formatdata/deb"
	rpmdata "github.com/guided-traffic/quader/internal/formatdata/rpm"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/vuln/runtimeeol"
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
// virtual apk repository, which merges its members at each request (R-APK-018), a remote of a format that does not say what it holds of
// its upstream's index and a repository of a format that builds no index answer 422 not_applicable. A Debian remote answers no unit and
// the suites it holds with their releases, and has no change number to wait for (Q-DEB-30090); an RPM remote the roots it holds, each with
// its revision and a refusal with the keys it names (Q-RPM-27610). Unit, microseconds, no data.
func TestR_API_090_OnlyARepositoryWithAnIndexOfItsOwnHasAState(t *testing.T) {
	repos := map[string]repository.Repository{}
	add := func(id, key string, class repository.Class, format string) {
		repos[key] = repository.Repository{ID: id, Name: qname.Repo{Project: "web", Key: key}, Class: class, Format: format}
	}
	add("11", "deb-local", repository.Local, "deb")
	add("12", "deb-remote", repository.Remote, "deb")
	add("13", "deb-virtual", repository.Virtual, "deb")
	add("14", "rpm-local", repository.Local, "rpm")
	add("20", "rpm-remote", repository.Remote, "rpm")
	add("15", "rpm-virtual", repository.Virtual, "rpm")
	add("16", "apk-local", repository.Local, "apk")
	add("17", "apk-virtual", repository.Virtual, "apk")
	add("18", "apk-remote", repository.Remote, "apk")
	add("19", "npm-local", repository.Local, "npm")
	idx := &stalledIndex{maxWait: time.Second}
	s := &Server{o: Options{
		IndexStates: map[string]IndexStateService{"deb": heldSuites{idx}, "rpm": heldRoots{idx}, "apk": idx},
		Reindexers: map[string]Reindexer{
			"deb": asPort(&debdata.Store{}, &fakeReindexer{kind: "deb-index"}), "rpm": asPort(&rpmdata.Store{}, &fakeReindexer{kind: "rpm-index"}),
			"apk": asPort(&apkdata.Store{}, &fakeReindexer{kind: "apk-index"}), "npm": &fakeReindexer{kind: "npm-reindex"},
		},
		Packages: PackageServices{Reader: packagesReader{repos: repos}},
	}}
	ask := func(key string, params gen.GetIndexStateParams) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		s.GetIndexState(rec, httptest.NewRequest(http.MethodGet, "/api/v1/projects/web/repositories/"+key+"/index", nil), "web", key, params)
		return rec
	}
	read := func(key string) *httptest.ResponseRecorder { return ask(key, gen.GetIndexStateParams{}) }
	const held = `{"units":[],"upstream":[` +
		`{"unit":"buster/updates","publishedAt":"2024-06-30T10:00:00Z","storedAt":"2026-12-14T20:34:00Z",` +
		`"release":{"declared":"buster/updates","name":"Debian 10","product":"debian","since":"2024-06-30","state":"end_of_life"}},` +
		`{"unit":"internal","storedAt":"2026-12-14T20:34:00Z"}]}`
	if rec := read("deb-remote"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != held {
		t.Errorf("deb-remote: %d %s, want 200 with %s", rec.Code, rec.Body, held)
	}
	waitFor := "buster/updates:1"
	if rec := ask("deb-remote", gen.GetIndexStateParams{WaitFor: &waitFor}); rec.Code != http.StatusUnprocessableEntity || !strings.Contains(rec.Body.String(), "not supported for a remote repository") {
		t.Errorf("deb-remote with waitFor: %d %s, want 422 at waitFor", rec.Code, rec.Body)
	}
	const roots = `{"units":[],"upstream":[` +
		`{"unit":"10/BaseOS/x86_64/os","publishedAt":"2024-06-30T10:00:00Z","storedAt":"2026-12-14T20:34:00Z","rpm":{"refusal":{` +
		`"code":"rpm_upstream_signature_invalid","detail":"No key verifies it.","keys":["0123456789ABCDEF"],"since":"2026-12-15T08:00:00Z"},` +
		`"revision":"1719741600"}},` +
		`{"unit":"10/CRB/x86_64/os","storedAt":"2026-12-14T20:34:00Z","rpm":{"revision":"10-stream",` +
		`"wentBack":{"newest":"2024-06-30T10:00:00Z","since":"2026-12-14T20:34:00Z"}}}]}`
	if rec := read("rpm-remote"); rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != roots {
		t.Errorf("rpm-remote: %d %s, want 200 with %s", rec.Code, rec.Body, roots)
	}
	for _, key := range []string{"apk-virtual", "apk-remote", "npm-local"} {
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

// failedIndex is an index state whose units failed for the given reasons.
type failedIndex struct {
	*stalledIndex
	reasons []string
}

func (f failedIndex) State(context.Context, int64) ([]IndexUnitState, error) {
	out := make([]IndexUnitState, len(f.reasons))
	for i, r := range f.reasons {
		out[i] = IndexUnitState{Unit: "stable", State: "failed", Reason: r}
	}
	return out, nil
}

// TestR_API_090_TheMemberOfAFailedBuildIsNamedToReadersOfTheConfiguration: the reason of a virtual repository's failed unit names the
// member behind its code to a caller who reads the configuration, as the member list does, and is the code alone to another; a local
// repository's reason is whole for every caller. Unit, microseconds, no data.
func TestR_API_090_TheMemberOfAFailedBuildIsNamedToReadersOfTheConfiguration(t *testing.T) {
	codes := []string{"member_unverified", "member_expired", "member_rollback", "member_unavailable", "member_withheld", "member_invalid", "members_too_large"}
	named := make([]string, len(codes))
	for i, c := range codes {
		named[i] = c + ": other/private"
	}
	repos := map[string]repository.Repository{
		"deb-virtual": {ID: "13", Name: qname.Repo{Project: "web", Key: "deb-virtual"}, Class: repository.Virtual, Format: "deb"},
		"deb-local":   {ID: "11", Name: qname.Repo{Project: "web", Key: "deb-local"}, Class: repository.Local, Format: "deb"},
	}
	for _, c := range []struct {
		label, key string
		access     projectCaller
		want       []string
	}{
		{"a reader of the virtual repository", "deb-virtual", projectCaller{}, codes},
		{"an owner of its project", "deb-virtual", projectCaller{owns: map[string]bool{"web": true}}, named},
		{"a reader of every configuration", "deb-virtual", projectCaller{caps: map[string]bool{capabilityReadConfig: true}}, named},
		{"a reader of a local repository", "deb-local", projectCaller{}, named},
	} {
		s := &Server{o: Options{
			Access:      c.access,
			IndexStates: map[string]IndexStateService{"deb": failedIndex{&stalledIndex{}, named}},
			Reindexers:  map[string]Reindexer{"deb": asPort(&debdata.Store{}, &fakeReindexer{kind: "deb-index"})},
			Packages:    PackageServices{Reader: packagesReader{repos: repos}},
		}}
		rec := httptest.NewRecorder()
		s.GetIndexState(rec, httptest.NewRequest(http.MethodGet, "/api/v1/projects/web/repositories/"+c.key+"/index", nil), "web", c.key, gen.GetIndexStateParams{})
		var body struct {
			Units []struct{ Reason string } `json:"units"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %s, want 200", c.label, rec.Code, rec.Body)
		}
		got := make([]string, len(body.Units))
		for i, u := range body.Units {
			got[i] = u.Reason
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s reads the reasons %q, want %q", c.label, got, c.want)
		}
	}
}

// heldSuites is an index state service whose remotes hold two suites of their upstream: one names a release that ended, one names none.
type heldSuites struct{ *stalledIndex }

func (heldSuites) Upstream(context.Context, int64) ([]UpstreamUnit, error) {
	stored, dated := time.Date(2026, 12, 14, 20, 34, 0, 0, time.UTC), time.Date(2024, 6, 30, 10, 0, 0, 0, time.UTC)
	return []UpstreamUnit{
		{Unit: "buster/updates", PublishedAt: &dated, StoredAt: stored, Release: &runtimeeol.Verdict{
			Product: "debian", Label: "Debian", Declared: "buster/updates", Release: "10",
			State: runtimeeol.StateEndOfLife, Since: time.Date(2024, 6, 30, 0, 0, 0, 0, time.UTC),
		}},
		{Unit: "internal", StoredAt: stored},
	}, nil
}

// heldRoots is an index state service whose remotes hold two roots of their upstream: one whose newer metadata were refused, one whose
// revision is a name and whose upstream went back to it.
type heldRoots struct{ *stalledIndex }

func (heldRoots) Upstream(context.Context, int64) ([]UpstreamUnit, error) {
	stored, dated := time.Date(2026, 12, 14, 20, 34, 0, 0, time.UTC), time.Date(2024, 6, 30, 10, 0, 0, 0, time.UTC)
	return []UpstreamUnit{
		{Unit: "10/BaseOS/x86_64/os", PublishedAt: &dated, StoredAt: stored, RPM: &RPMUpstreamFacts{Revision: "1719741600", Refusal: &RPMUpstreamRefusal{
			Since: time.Date(2026, 12, 15, 8, 0, 0, 0, time.UTC), Code: errs.CodeRPMUpstreamSignatureInvalid, Detail: "No key verifies it.",
			Keys: []string{"0123456789ABCDEF"},
		}}},
		{Unit: "10/CRB/x86_64/os", StoredAt: stored, RPM: &RPMUpstreamFacts{Revision: "10-stream", WentBack: &RPMUpstreamWentBack{Since: stored, Newest: dated}}},
	}, nil
}

// TestR_VULN_056_ADebianVersionNamesTheReleasesOfItsSuites: a version's answer asks for each suite of its coordinates once, a suite with a
// slash whole, and names the releases they name; a version without coordinates and a replica without the service ask nothing and name
// none. Unit, microseconds, no data.
func TestR_VULN_056_ADebianVersionNamesTheReleasesOfItsSuites(t *testing.T) {
	of := func(coords ...string) map[string]any { return map[string]any{"coordinates": coords} }
	svc := &suiteReleases{}
	s := &Server{o: Options{Deb: DebServices{Releases: svc}}}
	var out gen.PackageVersion
	if err := s.addSuiteReleases(t.Context(), of("bookworm/main", "bookworm/contrib", "buster/updates/main"), &out); err != nil {
		t.Fatal(err)
	}
	if want := []string{"bookworm", "buster/updates"}; !slices.Equal(svc.asked, want) {
		t.Errorf("asked for the suites %q, want %q", svc.asked, want)
	}
	if r := out.DistributionReleases; r == nil || len(*r) != 1 || (*r)[0].Name != "Debian 12" || (*r)[0].State != gen.VulnerabilityRuntimeStateSupported {
		t.Errorf("releases = %+v, want Debian 12, supported", r)
	}
	svc.asked = nil
	out = gen.PackageVersion{}
	if err := s.addSuiteReleases(t.Context(), of(), &out); err != nil || out.DistributionReleases != nil || svc.asked != nil {
		t.Errorf("without coordinates: %v %+v, asked %q", err, out.DistributionReleases, svc.asked)
	}
	if err := (&Server{}).addSuiteReleases(t.Context(), of("bookworm/main"), &out); err != nil || out.DistributionReleases != nil {
		t.Errorf("without the service: %v %+v", err, out.DistributionReleases)
	}
}

// suiteReleases answers Debian 12 and keeps what it was asked.
type suiteReleases struct{ asked []string }

func (s *suiteReleases) SuiteReleases(_ context.Context, suites []string) ([]runtimeeol.Verdict, error) {
	s.asked = suites
	return []runtimeeol.Verdict{{Product: "debian", Label: "Debian", Declared: "bookworm", Release: "12", State: runtimeeol.StateSupported}}, nil
}
