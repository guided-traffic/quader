package catalogue_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue/cataloguetest"
)

// What the catalogue shows of a unit whose render fails, and when it is tried again (R-BAS-105, Q-BAS-182335). No database, no time
// passes: the clock is the test's.

// brokenAPI answers the reads whose path ends in a key of broken, or whose query holds one that begins with "?", with its answer, and notes
// every read's path.
type brokenAPI struct {
	*versionsAPI
	mu     sync.Mutex
	broken map[string]catalogue.Answer
	paths  []string
}

func (a *brokenAPI) Get(ctx context.Context, bastion, base, target string) (catalogue.Answer, error) {
	path, query, _ := strings.Cut(target, "?")
	a.mu.Lock()
	defer a.mu.Unlock()
	a.paths = append(a.paths, path)
	for suffix, ans := range a.broken {
		if strings.HasSuffix(path, suffix) || suffix[0] == '?' && strings.Contains(query, suffix[1:]) {
			return ans, nil
		}
	}
	return a.versionsAPI.Get(ctx, bastion, base, target)
}

// reads are the reads of the package since the last call, without the index's.
func (a *brokenAPI) reads() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := slices.DeleteFunc(a.paths, func(p string) bool { return !strings.HasPrefix(p, "/api/v1/packages/"+pkgID) })
	a.paths = nil
	return out
}

func problem(status int, code string) catalogue.Answer {
	return catalogue.Answer{Status: status, ContentType: "application/problem+json", Body: []byte(`{"status":` + strconv.Itoa(status) + `,"code":"` + code + `"}`)}
}

const (
	pkgDoc   = "packages/" + pkgID
	stateDoc = pkgDoc + "/state"
	grades   = "/packages/" + pkgID + "/vulnerabilities"
)

// refusing is a store whose writes fail while refuse is set.
type refusing struct {
	*cataloguetest.Memory
	refuse bool
}

func (s *refusing) Write(ctx context.Context, id, unit string, put []catalogue.Doc, del []string, last int64, u *catalogue.Unit) (bool, error) {
	if s.refuse {
		return false, errors.New("the write failed")
	}
	return s.Memory.Write(ctx, id, unit, put, del, last, u)
}

// failing is a registration's catalogue with the package left-pad built whole from the facts f1, and a clock.
type failing struct {
	api   *brokenAPI
	store *refusing
	b     *catalogue.Builder
	now   time.Time
	lost  map[string]int
}

var leftPad = catalogue.PackageKey{Format: "npm", Name: "left-pad"} //nolint:gochecknoglobals // a constant of the tests

func newFailing(t *testing.T, versions int) *failing {
	t.Helper()
	f := &failing{
		api: &brokenAPI{versionsAPI: &versionsAPI{fakeAPI: newFake(), n: versions}}, store: &refusing{Memory: cataloguetest.New()},
		now: time.Date(2026, 12, 1, 14, 5, 0, 0, time.UTC), lost: map[string]int{},
	}
	f.b = catalogue.New(catalogue.Options{
		Store: f.store, Renderer: f.api, Main: []string{mainOrigin}, Workers: 1, Now: func() time.Time { return f.now },
		Ecosystems: map[string][]string{"npm": {"npm"}},
		Losses: func(_ string, failed map[string]int, _ int) {
			for reason, n := range failed {
				f.lost[reason] += n
			}
		},
	})
	f.facts("f1")
	if rep := f.run(t, 0); rep.Failed+rep.Reduced != 0 || !rep.Next.IsZero() || f.doc(stateDoc) != "" {
		t.Fatalf("the first run: %+v", rep)
	}
	f.api.reads()
	return f
}

func (f *failing) facts(content string) {
	f.store.Packages[leftPad] = catalogue.Facts{Content: content}
}

// run runs the builder after a time has passed.
func (f *failing) run(t *testing.T, after time.Duration) catalogue.Report {
	t.Helper()
	f.now = f.now.Add(after)
	return run(t, f.b, reg(true, true))
}

func (f *failing) doc(path string) string { return string(f.store.Raw(regID)[path]) }

func (f *failing) failure(t *testing.T) *catalogue.Failure {
	t.Helper()
	units, err := f.store.Units(t.Context(), regID)
	if err != nil {
		t.Fatal(err)
	}
	return units[pkgID].Failure
}

// TestR_BAS_105_WhatCannotBeReadOfAPackageLeavesTheRestOfIt: where the open findings of a package or of a version cannot be read, the rest
// of the package is written: a version deleted meanwhile is gone, no document of the findings stays, and the package's or the version's
// state names them; a run after the answer is back completes the package. In a render of the checks' times alone too. Unit, milliseconds.
func TestR_BAS_105_WhatCannotBeReadOfAPackageLeavesTheRestOfIt(t *testing.T) {
	const version = pkgDoc + "/versions/1.0.0"
	for _, c := range []struct {
		name, refused, gone, state string
		unread                     string
		times                      bool
	}{
		{"a package's grades", grades, pkgDoc + "/vulnerabilities", stateDoc, "packageVulnerabilities", false},
		{"a version's findings", "/versions/1.0.0/vulnerabilities", version + "/vulnerabilities", version + "/state", "vulnerabilities", false},
		{"a version's findings, the times alone", "/versions/1.0.0/vulnerabilities", version + "/vulnerabilities", version + "/state", "vulnerabilities", true},
	} {
		f := newFailing(t, 2)
		f.api.broken = map[string]catalogue.Answer{c.refused: problem(http.StatusServiceUnavailable, "database_timeout")}
		if c.times {
			f.store.Syncs["npm"] = f.now
		} else {
			f.api.n = 1
			f.facts("f2")
		}
		rep := f.run(t, 0)
		if rep.Failed != 0 || rep.Reduced != 1 || !rep.Next.Equal(f.now.Add(time.Minute)) || f.lost["database_timeout"] != 1 {
			t.Errorf("%s: %+v, lost %v", c.name, rep, f.lost)
		}
		if got := f.doc(pkgDoc + "/versions/1.0.1"); (got != "") != c.times {
			t.Errorf("%s: the version deleted meanwhile: %q", c.name, got)
		}
		var st struct{ Unread []string }
		if err := json.Unmarshal([]byte(f.doc(c.state)), &st); err != nil || !slices.Equal(st.Unread, []string{c.unread}) {
			t.Errorf("%s: the state says %q: %v", c.name, f.doc(c.state), err)
		}
		if f.doc(c.gone) != "" || f.doc(version) == "" {
			t.Errorf("%s: the findings are held: %q; the version: %q", c.name, f.doc(c.gone), f.doc(version))
		}
		if x := f.failure(t); x == nil || x.State != catalogue.StandsReduced || x.Reason != "database_timeout" || x.Status != 503 ||
			!strings.HasSuffix(x.Target, c.refused) ||
			x.Subject != (catalogue.Subject{Kind: catalogue.SubjectPackage, Format: "npm", Name: "left-pad", Key: "left-pad", Repository: "acme/npm-local"}) {
			t.Errorf("%s: the failure kept: %+v", c.name, x)
		}

		f.api.broken = nil
		if rep := f.run(t, 30*time.Second); rep.Waiting != 1 || rep.Rendered != 0 {
			t.Errorf("%s: before its next attempt: %+v", c.name, rep)
		}
		if rep := f.run(t, 30*time.Second); rep.Rendered != 1 || rep.Reduced != 0 || !rep.Next.IsZero() {
			t.Errorf("%s: after the answer is back: %+v", c.name, rep)
		}
		if f.doc(c.gone) == "" || strings.Contains(f.doc(c.state), "unread") || f.failure(t) != nil {
			t.Errorf("%s: the package is not whole: %q, %+v", c.name, f.doc(c.state), f.failure(t))
		}
	}
}

// TestR_BAS_105_AChangeOfAReducedPackageIsRenderedAtOnce: a package without its grades is rendered when it changes, though the grades fail
// still; a newer check of its files is written too and keeps what is known of the failure. Unit, milliseconds.
func TestR_BAS_105_AChangeOfAReducedPackageIsRenderedAtOnce(t *testing.T) {
	f := newFailing(t, 2)
	f.api.broken = map[string]catalogue.Answer{grades: problem(http.StatusServiceUnavailable, "database_timeout")}
	f.facts("f2")
	f.run(t, 0)
	since := f.now
	f.store.Packages[leftPad] = catalogue.Facts{Content: "f2", Checks: "newer"}
	if rep := f.run(t, time.Second); rep.Listed != 1 || rep.Reduced != 1 || f.failure(t).Attempts != 1 {
		t.Errorf("a newer check: %+v, %+v", rep, f.failure(t))
	}
	f.api.n = 1
	f.facts("f3")
	if rep := f.run(t, time.Second); rep.Rendered != 1 || rep.Reduced != 1 || f.doc(pkgDoc+"/versions/1.0.1") != "" {
		t.Errorf("a change: %+v", rep)
	}
	if x := f.failure(t); !x.Since.Equal(since) || !x.StateAt.Equal(since) || x.Attempts != 2 {
		t.Errorf("the failure kept: %+v, want it since %s", x, since)
	}
	f.api.reads()
	if rep := f.run(t, 5*time.Minute); rep.Reduced != 1 || rep.Rendered != 0 || !slices.Equal(f.api.reads(), []string{"/api/v1" + grades}) {
		t.Errorf("an attempt: %+v, want the one read that failed", rep)
	}
}

// TestR_BAS_105_TheFindingsOfManyVersionsAreNotAskedOneAfterTheOther: after the findings of three versions in a row could not be read, the
// render asks for no further one; each version is written and names them. Unit, milliseconds.
func TestR_BAS_105_TheFindingsOfManyVersionsAreNotAskedOneAfterTheOther(t *testing.T) {
	f := newFailing(t, 8)
	f.api.broken = map[string]catalogue.Answer{}
	for v := range 8 {
		f.api.broken["/versions/1.0."+strconv.Itoa(v)+"/vulnerabilities"] = problem(http.StatusServiceUnavailable, "database_timeout")
	}
	f.facts("f2")
	f.run(t, 0)
	asked := slices.DeleteFunc(f.api.reads(), func(p string) bool {
		return !strings.Contains(p, "/versions/") || !strings.HasSuffix(p, "/vulnerabilities")
	})
	if len(asked) != 3 {
		t.Errorf("asked %q", asked)
	}
	for v := range 8 {
		at := pkgDoc + "/versions/1.0." + strconv.Itoa(v)
		if f.doc(at) == "" || f.doc(at+"/vulnerabilities") != "" || !strings.Contains(f.doc(at+"/state"), `"unread":["vulnerabilities"]`) {
			t.Errorf("version %d: state %q, findings %q", v, f.doc(at+"/state"), f.doc(at+"/vulnerabilities"))
		}
	}
}

// TestR_BAS_105_APackageThatCannotBeRenderedStaysForAnHour: a package one of whose other reads fails keeps its documents, is tried after 1,
// 5 and 15 minutes and then every hour, with the one read that failed, and at once when it changes; an hour after the first failure that
// left its content behind the catalogue holds its state alone. The first success writes it whole. Unit, milliseconds.
func TestR_BAS_105_APackageThatCannotBeRenderedStaysForAnHour(t *testing.T) {
	const signatures = "/versions/1.0.0/signatures"
	f := newFailing(t, 2)
	f.api.broken = map[string]catalogue.Answer{signatures: problem(http.StatusInternalServerError, "internal_error")}
	f.api.n = 1
	f.facts("f2")
	first := f.now
	if rep := f.run(t, 0); rep.Failed != 1 || rep.Withheld != 0 || !rep.Next.Equal(f.now.Add(time.Minute)) || f.lost["answer_failed"] != 1 {
		t.Fatalf("the first failure: %+v, lost %v", rep, f.lost)
	}
	if x := f.failure(t); x.State != catalogue.StandsKept || !x.Until.Equal(first.Add(time.Hour)) || x.Code != "internal_error" || x.Status != 500 {
		t.Errorf("the failure kept: %+v", x)
	}
	held := f.doc(pkgDoc + "/versions/1.0.1")
	f.api.reads()
	one := []string{"/api/v1/packages/" + pkgID + signatures}
	for _, step := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute} {
		if rep := f.run(t, step-time.Second); rep.Waiting != 1 || rep.Failed != 0 || len(f.api.reads()) != 0 {
			t.Errorf("before the step of %s: %+v", step, rep)
		}
		if rep := f.run(t, time.Second); rep.Failed != 1 || !slices.Equal(f.api.reads(), one) {
			t.Errorf("at the step of %s: %+v, want the one read that failed", step, rep)
		}
	}
	// 21 minutes after the first failure: the next attempt is the end of the hour, and a change does not wait for it.
	f.facts("f3")
	if rep := f.run(t, time.Minute); rep.Failed != 1 || !slices.Equal(f.api.reads(), one) || !rep.Next.Equal(first.Add(time.Hour)) {
		t.Errorf("at a change: %+v", rep)
	}
	if held == "" || f.doc(pkgDoc+"/versions/1.0.1") != held || f.doc(stateDoc) != "" {
		t.Error("the package does not stand as it was within the hour")
	}
	f.now = first.Add(time.Hour)
	if rep := f.run(t, 0); rep.Failed != 1 || rep.Withheld != 1 || !rep.Next.Equal(f.now.Add(time.Hour)) {
		t.Errorf("after the hour: %+v", rep)
	}
	for path, raw := range f.store.Raw(regID) {
		if strings.HasPrefix(path, pkgDoc) && (path != stateDoc || string(raw) != `{"withheld":true}`) {
			t.Errorf("after the hour the catalogue holds %s: %s", path, raw)
		}
	}
	if x := f.failure(t); x.State != catalogue.StandsWithheld || !x.Since.Equal(first) || !x.StateAt.Equal(f.now) || !x.Until.IsZero() {
		t.Errorf("the failure kept after the hour: %+v", x)
	}
	f.api.broken = nil
	if rep := f.run(t, time.Hour); rep.Rendered != 1 || rep.Failed != 0 || !rep.Next.IsZero() {
		t.Errorf("after the answer is back: %+v", rep)
	}
	if f.doc(pkgDoc+"/versions/1.0.0") == "" || f.doc(stateDoc) != "" || f.failure(t) != nil {
		t.Errorf("the package is not whole: %+v", f.failure(t))
	}
}

// TestR_BAS_105_APackageOnlyItsChecksTimesAreBehindStays: a package that cannot be rendered while nothing but the time of a check moved keeps
// its documents without an end; the hour begins with the first render its content needs. Unit, milliseconds.
func TestR_BAS_105_APackageOnlyItsChecksTimesAreBehindStays(t *testing.T) {
	f := newFailing(t, 1)
	f.api.broken = map[string]catalogue.Answer{"/packages/" + pkgID + "/versions": problem(http.StatusServiceUnavailable, "database_timeout")}
	f.store.Packages[leftPad] = catalogue.Facts{Content: "f1", Checks: "newer"}
	f.run(t, 0)
	for range 5 {
		f.run(t, time.Hour)
	}
	if x := f.failure(t); x.State != catalogue.StandsKept || !x.Until.IsZero() || x.Attempts != 6 || f.doc(pkgDoc) == "" {
		t.Errorf("after five hours: %+v", x)
	}
	f.facts("f2")
	f.run(t, time.Minute)
	if x := f.failure(t); x.State != catalogue.StandsKept || !x.Until.Equal(f.now.Add(time.Hour)) {
		t.Errorf("at a change of the content: %+v", x)
	}
	if rep := f.run(t, time.Hour); rep.Withheld != 1 || f.doc(pkgDoc) != "" {
		t.Errorf("an hour after it: %+v", rep)
	}
}

// TestR_BAS_105_APackageNeverRenderedIsWithheld: a package whose first render fails has its state alone, and a repository's files that
// fail so have no document at all; an answer that cannot be read is a failure of its own kind. Unit, milliseconds.
func TestR_BAS_105_APackageNeverRenderedIsWithheld(t *testing.T) {
	f := &failing{api: &brokenAPI{versionsAPI: &versionsAPI{fakeAPI: newFake(), n: 1}}, store: &refusing{Memory: cataloguetest.New()}}
	f.api.broken = map[string]catalogue.Answer{
		"/versions/1.0.0/signatures": {Status: http.StatusOK, ContentType: "application/json", Body: []byte(`{"cut`)},
		"/repositories/files/items":  problem(http.StatusBadGateway, ""),
	}
	f.b = builder(f.store, f.api)
	if rep := run(t, f.b, reg(true, true)); rep.Failed != 2 || rep.Withheld != 2 {
		t.Errorf("%+v", rep)
	}
	for path, raw := range f.store.Raw(regID) {
		if strings.HasPrefix(path, "files/") || strings.HasPrefix(path, pkgDoc) && (path != stateDoc || string(raw) != `{"withheld":true}`) {
			t.Errorf("the catalogue holds %s: %s", path, raw)
		}
	}
	units, err := f.store.Units(t.Context(), regID)
	if err != nil {
		t.Fatal(err)
	}
	if x := units[pkgID].Failure; x == nil || x.Reason != catalogue.ReasonAnswerUnreadable || x.Status != http.StatusOK {
		t.Errorf("the package's failure: %+v", x)
	}
	if x := units["files/acme/files"].Failure; x == nil || x.Reason != catalogue.ReasonAnswerFailed || x.Status != http.StatusBadGateway ||
		x.Subject != (catalogue.Subject{Kind: catalogue.SubjectFiles, Format: "generic", Repository: "acme/files"}) {
		t.Errorf("the files' failure: %+v", x)
	}
}

// TestR_BAS_105_AWithholdingThatCannotBeWrittenIsTriedAgainAtOnce: where the documents of a package cannot be deleted at the end of its hour,
// the run counts no package as withheld and the next one comes after the first step; it deletes them. Unit, milliseconds.
func TestR_BAS_105_AWithholdingThatCannotBeWrittenIsTriedAgainAtOnce(t *testing.T) {
	f := newFailing(t, 1)
	f.api.broken = map[string]catalogue.Answer{"/versions/1.0.0/signatures": problem(http.StatusInternalServerError, "internal_error")}
	f.facts("f2")
	for _, step := range []time.Duration{0, time.Minute, 5 * time.Minute, 15 * time.Minute} {
		f.run(t, step)
	}
	f.now = f.now.Add(39 * time.Minute)
	f.store.refuse = true
	rep, _ := f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil) // the registration's own documents cannot be written either
	if rep.Withheld != 0 || rep.Failed != 1 || !rep.Next.Equal(f.now.Add(time.Minute)) || f.doc(pkgDoc) == "" {
		t.Errorf("a deletion that failed: %+v, want none withheld and the next run at %s", rep, f.now.Add(time.Minute))
	}
	f.store.refuse = false
	if rep := f.run(t, time.Minute); rep.Withheld != 1 || f.doc(pkgDoc) != "" || f.doc(stateDoc) != `{"withheld":true}` {
		t.Errorf("the run after it: %+v, the state %q", rep, f.doc(stateDoc))
	}
}

// TestR_BAS_105_ARunDoesNotRepeatAReadThatKeepsFailing: where the attempts of a run end alike three times in a row, the run leaves the
// other units that fail to the next one, which begins with those untried longest: no attempt of theirs is counted, and their hour begins
// and ends without one. A package that changed is rendered whatever the others do. Unit, milliseconds.
func TestR_BAS_105_ARunDoesNotRepeatAReadThatKeepsFailing(t *testing.T) {
	const packages = 20
	f := newFailing(t, 1)
	f.api.copies = packages
	f.run(t, 0)
	f.api.broken = map[string]catalogue.Answer{"/versions": problem(http.StatusServiceUnavailable, "database_timeout")}
	f.facts("f2")
	first := f.now
	if rep := f.run(t, 0); rep.Failed != packages {
		t.Fatalf("the first failures: %+v", rep)
	}
	asked := func() int {
		f.api.mu.Lock()
		defer f.api.mu.Unlock()
		n := 0
		for _, p := range f.api.paths {
			if strings.HasPrefix(p, "/api/v1/packages/") {
				n++
			}
		}
		f.api.paths = nil
		return n
	}
	attempts := func() (n, withheld int) {
		units, err := f.store.Units(t.Context(), regID)
		if err != nil {
			t.Fatal(err)
		}
		for _, u := range units {
			if u.Failure != nil {
				n += u.Failure.Attempts
				if u.Failure.State == catalogue.StandsWithheld {
					withheld++
				}
			}
		}
		return n, withheld
	}
	asked()
	for i := range 4 { // each run takes three others; the repository's files, which change, are rendered in every one
		f.store.Repositories["acme/files"] = catalogue.Facts{Content: strconv.Itoa(i)}
		rep := f.run(t, time.Minute)
		if n := asked(); n > 3 || rep.Waiting != packages-3 || rep.Rendered != 1 || !rep.Next.Equal(f.now.Add(time.Minute)) {
			t.Fatalf("run %d: %d reads, %+v", i, n, rep)
		}
	}
	if n, _ := attempts(); n != packages+4*3 {
		t.Errorf("%d attempts are counted, want one of each and three a run", n)
	}
	f.now = first.Add(time.Hour)
	if rep := f.run(t, 0); rep.Withheld != packages || asked() > 3 {
		t.Errorf("at the end of the hour: %+v", rep)
	}
	if _, n := attempts(); n != packages {
		t.Errorf("%d packages are withheld, want %d", n, packages)
	}
}

// TestR_BAS_105_AReducedPackageThatIsDueIsRenderedWhole: the attempt that is due is made also in a run that would write the times of a
// newer check alone. Unit, milliseconds.
func TestR_BAS_105_AReducedPackageThatIsDueIsRenderedWhole(t *testing.T) {
	f := newFailing(t, 2)
	f.api.broken = map[string]catalogue.Answer{grades: problem(http.StatusServiceUnavailable, "database_timeout")}
	f.facts("f2")
	f.run(t, 0)
	f.api.broken = nil
	f.store.Syncs["npm"] = f.now
	if rep := f.run(t, time.Second); rep.Checked != 1 || rep.Rendered != 0 || rep.Reduced != 1 {
		t.Errorf("before its attempt: %+v", rep)
	}
	f.store.Syncs["npm"] = f.now.Add(time.Hour) // the fingerprint takes a check's time by the hour
	if rep := f.run(t, time.Minute); rep.Rendered != 1 || rep.Reduced != 0 || f.failure(t) != nil || f.doc(pkgDoc+"/vulnerabilities") == "" {
		t.Errorf("at its attempt: %+v, %+v", rep, f.failure(t))
	}
}

// TestR_BAS_105_ARegistrationsOwnDocumentThatCannotBeReadHoldsBackNoOther: where a set-up, the anchors or the index of a project cannot be
// read, the kept one stays and the rest is written: a package that is public no longer leaves the index. The unit of the registration counts
// once, and the next run comes soon. A repository that became public and whose set-up cannot be read is not named before it has one. Unit,
// milliseconds.
func TestR_BAS_105_ARegistrationsOwnDocumentThatCannotBeReadHoldsBackNoOther(t *testing.T) {
	setup := iface.CataloguePath{Kind: iface.CatalogueSetup, Project: "acme", Repository: "npm-local", Client: "npm"}.String()
	for name, c := range map[string]struct {
		target, kept string
	}{
		"a set-up":           {"/repositories/npm-local/client-setup", setup},
		"a project's index":  {"?project=acme", iface.CataloguePath{Kind: iface.CatalogueProjectIndex, Project: "acme"}.String()},
		"today's signatures": {"/malware/signatures", ""},
	} {
		f := newFailing(t, 1)
		kept := f.doc(c.kept)
		if c.kept != "" && kept == "" {
			t.Fatalf("%s: the catalogue has no %s", name, c.kept)
		}
		f.api.gone = true // the package left the public set
		f.api.broken = map[string]catalogue.Answer{c.target: problem(http.StatusServiceUnavailable, "database_timeout")}
		rep := f.run(t, 0)
		if index := f.doc("index/0"); index == "" || strings.Contains(index, pkgID) {
			t.Errorf("%s: the index still holds the package: %s", name, index)
		}
		if f.doc(c.kept) != kept {
			t.Errorf("%s: %s is not the kept one: %q", name, c.kept, f.doc(c.kept))
		}
		if !strings.Contains(f.doc("state"), `"daily":28201`) {
			t.Errorf("%s: the state lost today's signatures: %s", name, f.doc("state"))
		}
		if rep.Failed != 1 || f.lost["database_timeout"] != 1 || !rep.Next.Equal(f.now.Add(15*time.Minute)) {
			t.Errorf("%s: %+v, lost %v", name, rep, f.lost)
		}
	}

	f := newFailing(t, 1)
	f.api.disabled = true
	f.run(t, 0)
	f.api.disabled = false
	f.api.broken = map[string]catalogue.Answer{"/repositories/npm-local/client-setup": problem(http.StatusInternalServerError, "internal_error")}
	if _, err := f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil); err == nil || publicOf(t, f.store) != "acme/files" {
		t.Errorf("a new repository without its set-up: %v, the public set is %q", err, publicOf(t, f.store))
	}
	f.api.broken = nil
	if f.run(t, 0); publicOf(t, f.store) != "acme/files acme/npm-local+wiki" {
		t.Errorf("with its set-up the public set is %q", publicOf(t, f.store))
	}

	// Three reads in a row past the database's bound: the next one is left to the next run, the index of the project is read all the same.
	slow := problem(http.StatusServiceUnavailable, "database_timeout")
	f.api.broken = map[string]catalogue.Answer{"/client-setup": slow, "/signing/trusted-root.json": slow, "/signing/chain.pem": slow}
	f.api.paths = nil
	_, _ = f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil) // it fails for the anchors, which the catalogue never held
	indexes := len(slices.DeleteFunc(slices.Clone(f.api.paths), func(p string) bool { return p != "/api/v1/packages" }))
	if !slices.Contains(f.api.paths, "/api/v1/signing/trusted-root.json") || slices.Contains(f.api.paths, "/api/v1/signing/chain.pem") || indexes != 4 {
		t.Errorf("asked: %q", f.api.paths)
	}
}

// TestR_MAL_042_AReadThatFailedIsNotAScanningThatIsOff: today's signatures are none while the main installation answers that its scanning
// is off; where the read itself failed the state keeps what it said. Unit, milliseconds.
func TestR_MAL_042_AReadThatFailedIsNotAScanningThatIsOff(t *testing.T) {
	f := newFailing(t, 1)
	kept := f.doc("state")
	for _, at := range []string{"/malware/signatures", "/vulnerabilities/database"} {
		f.api.broken = map[string]catalogue.Answer{at: problem(http.StatusServiceUnavailable, "database_timeout")}
		if rep := f.run(t, 0); rep.Failed != 1 || f.doc("state") != kept {
			t.Errorf("%s: %+v; the state: %s", at, rep, f.doc("state"))
		}
		f.api.broken = map[string]catalogue.Answer{at: problem(http.StatusServiceUnavailable, "unavailable")}
		if f.run(t, 0); f.doc("state") == kept {
			t.Errorf("%s: a scanning that is off leaves the state as it was", at)
		}
		f.api.broken = nil
		f.run(t, 0)
	}
}

// own are the registration's own documents the store names as failing, each with how it stands, its reason, its attempts and the time to its
// next one, in the order of their names.
func (f *failing) own(t *testing.T) string {
	t.Helper()
	units, err := f.store.Units(t.Context(), regID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for unit, u := range units {
		if u.Failure == nil || unit == pkgID {
			continue
		}
		s, err := json.Marshal(u.Failure.Subject)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join([]string{string(s), string(u.Failure.State), u.Failure.Reason, strconv.Itoa(u.Failure.Attempts), u.Failure.Next().Sub(f.now).String()}, " "))
	}
	slices.Sort(out)
	return strings.Join(out, "\n")
}

// TestR_BAS_105_TheCardNamesARegistrationsOwnDocument: a document of the registration as a whole that cannot be read is kept as a failure of
// its own, which the card names: the lists a run cannot go on without, whose attempts come after 1, 5 and 15 minutes, and every other one,
// which is read again after 15. Since when it stands so stays over the attempts, and the run that reads it takes it off. Unit, milliseconds.
func TestR_BAS_105_TheCardNamesARegistrationsOwnDocument(t *testing.T) {
	for name, c := range map[string]struct {
		target, subject string
		first, second   string // how it stands, its attempts and its next one after the first run and after the second
		ends            bool   // the run ends there
	}{
		"the formats":                   {"/formats", `{"kind":"part","format":"","part":"formats"}`, "1 1m0s", "2 5m0s", true},
		"the projects and repositories": {"/projects/acme/repositories", `{"kind":"part","format":"","part":"repositories"}`, "1 1m0s", "2 5m0s", true},
		"the packages":                  {"?include=vulnerabilities", `{"kind":"part","format":"","part":"packages"}`, "1 1m0s", "2 5m0s", true},
		"the packages of a project":     {"?project=acme", `{"kind":"part","format":"","name":"acme","part":"packages"}`, "1 15m0s", "2 15m0s", false},
		"the packages of a repository":  {"?repository=acme%2Fnpm-local", `{"kind":"part","format":"npm","repository":"acme/npm-local","part":"packages"}`, "1 15m0s", "2 15m0s", false},
		"the set-up of a repository":    {"/repositories/npm-local/client-setup", `{"kind":"part","format":"npm","repository":"acme/npm-local","part":"setup"}`, "1 15m0s", "2 15m0s", false},
		"the signatures' files":         {"/signatures/objects/" + sigObject, `{"kind":"part","format":"","part":"signatures"}`, "1 15m0s", "2 15m0s", false},
		"the dates of what scans":       {"/vulnerabilities/database", `{"kind":"part","format":"","part":"scanning"}`, "1 15m0s", "2 15m0s", false},
	} {
		t.Run("R-BAS-105 "+name, func(t *testing.T) {
			f := newFailing(t, 1)
			f.api.broken = map[string]catalogue.Answer{c.target: problem(http.StatusServiceUnavailable, "database_timeout")}
			for i, want := range []string{c.first, c.second} {
				f.now, f.lost = f.now.Add(time.Minute), map[string]int{}
				rep, err := f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil)
				if (err != nil) != c.ends {
					t.Fatalf("run %d: %v", i, err)
				}
				if got, want := f.own(t), c.subject+" kept database_timeout "+want; got != want {
					t.Errorf("run %d names\n%s, want\n%s", i, got, want)
				}
				if rep.Failed != 1 || f.lost["database_timeout"] != 1 || rep.Next.IsZero() {
					t.Errorf("run %d: %+v, lost %v", i, rep, f.lost)
				}
			}
			units, _ := f.store.Units(t.Context(), regID)
			for unit, u := range units {
				if unit != pkgID && u.Failure != nil && !u.Failure.Since.Equal(f.now.Add(-time.Minute)) {
					t.Errorf("it fails since %s, want the first attempt", u.Failure.Since)
				}
			}
			f.api.broken = nil
			if rep := f.run(t, time.Minute); f.own(t) != "" || !rep.Next.IsZero() {
				t.Errorf("read again it is still named: %s, %+v", f.own(t), rep)
			}
		})
	}

	// What the catalogue never held is not shown, and a list read meanwhile is no longer named where the next one fails.
	f := newFailing(t, 1)
	slow := problem(http.StatusServiceUnavailable, "database_timeout")
	f.api.broken = map[string]catalogue.Answer{"/signing/chain.pem": slow}
	_, _ = f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil)
	const anchors = `{"kind":"part","format":"","part":"anchors"} withheld database_timeout 1 `
	if got := f.own(t); got != anchors+"15m0s" {
		t.Errorf("the anchors: %s", got)
	}
	f.api.broken = map[string]catalogue.Answer{"/formats": slow}
	_, _ = f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil)
	f.api.broken = map[string]catalogue.Answer{"/projects": slow}
	_, _ = f.b.Run(t.Context(), []catalogue.Registration{reg(true, true)}, nil)
	if got := f.own(t); got != anchors+"15m0s\n"+`{"kind":"part","format":"","part":"repositories"} kept database_timeout 1 1m0s` {
		t.Errorf("after the formats were read the card names\n%s", got)
	}
}
