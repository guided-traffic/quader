//go:build integration

package conanlocal

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// ruleUnit is a mark, an exception or a run's item as the API answers it.
type ruleUnit struct {
	ID, Package, Version, Path, Status string
	RevisedAt                          *time.Time
	SizeBytes, BytesFreed              int64
}

// ruleRun is a run as the API answers it.
type ruleRun struct {
	ID, Status                      string
	Removed, Marked, Kept, Unmarked int
}

// ruled sends a request about the rules of the repository as its maintainer, wants the status and reads the answer.
func (e *env) ruled(method, path string, body any, want int, out any, hdr ...string) {
	e.t.Helper()
	a := e.st.Do(e.r, method, path, e.alice, body, hdr...)
	if a.Status != want {
		e.t.Fatalf("%s %s: %d %s, want %d", method, path, a.Status, a.Body, want)
	}
	if out != nil {
		if err := json.Unmarshal(a.Body, out); err != nil {
			e.t.Fatalf("%s %s: %v in %s", method, path, err, a.Body)
		}
	}
}

func (e *env) units(path string) []ruleUnit {
	e.t.Helper()
	var page struct{ Items []ruleUnit }
	e.ruled(http.MethodGet, path, nil, http.StatusOK, &page)
	return page.Items
}

// scheduledRevisions wants the read of a package's version 1.0.0 to name exactly these scheduled revisions, each as revision=mark; none
// leaves the member out.
func (e *env) scheduledRevisions(pkg string, want ...string) {
	e.t.Helper()
	var version struct {
		RevisionCleanup []struct {
			Revision string
			Cleanup  struct{ MarkID string }
		}
	}
	e.ruled(http.MethodGet, "/api/v1/packages/"+view.ID("conan", pkg)+"/versions/1.0.0", nil, http.StatusOK, &version)
	var got []string
	for _, r := range version.RevisionCleanup {
		got = append(got, r.Revision+"="+r.Cleanup.MarkID)
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		e.t.Fatalf("the scheduled revisions of %s 1.0.0: %v, want %v", pkg, got, want)
	}
}

// ended triggers a run of a rule and waits for its end.
func (e *env) ended(path string) ruleRun {
	e.t.Helper()
	var run ruleRun
	e.ruled(http.MethodPost, path, nil, http.StatusAccepted, &run)
	for deadline := time.Now().Add(30 * time.Second); run.Status == "queued" || run.Status == "running"; time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			e.t.Fatalf("the run did not end: %+v", run)
		}
		e.ruled(http.MethodGet, "/api/v1/cleanup-runs/"+run.ID, nil, http.StatusOK, &run)
	}
	return run
}

// newestRevisions is R-STOR-038 over the recipe revisions of a Conan version (R-CONAN-027): a rule that keeps the newest revision of each
// version marks the older two of three, named by package, version and time; the version's read names both (R-CONAN-026, R-STOR-041) and
// after Keep the other alone; every file that goes with a marked revision, its binary's too, shows the mark, and the scheduled bytes count them; the revision a person keeps stays; the button moves the other to the trash can as one
// deletion with its binary, and frees what no other revision holds; the version keeps its newest. A rule changed to select versions loses
// the marks it set on revisions. Five revisions of a few hundred bytes, about 50 requests.
func (e *env) newestRevisions() {
	e.base = "/api/conan/" + project + "/" + cleaned + "/"
	one, two, three := conantest.Recipe("acme-often/1.0.0", "one"), conantest.Recipe("acme-often/1.0.0", "two"), conantest.Recipe("acme-often/1.0.0", "three")
	binary, alone := conantest.Binary(one, "FreeBSD", "one"), conantest.Recipe("acme-seldom/1.0.0", "one")
	// The binary is the installation's only one for FreeBSD, so no other case holds its conaninfo.txt.
	var size, shared int64
	for _, r := range []conantest.Revision{one, binary} {
		for _, f := range r.Files {
			size += int64(len(f.Data))
			if f.Name == "conanfile.py" {
				shared = int64(len(f.Data)) // the three revisions hold the same recipe file
			}
		}
	}
	for _, r := range []conantest.Revision{one, binary, two, three, alone} {
		e.upload(r)
	}
	const (
		repoURL = "/api/v1/projects/" + project + "/repositories/" + cleaned
		rules   = repoURL + "/cleanup-rules"
		rule    = rules + "/newest-revision"
	)
	spec := func(cond map[string]any) map[string]any {
		return map[string]any{"key": "newest-revision", "lifetime": "permanent", "schedule": "30 2 * * *", "spec": map[string]any{"conditions": cond}}
	}
	e.ruled(http.MethodPost, rules, spec(map[string]any{"keepNewestRevisions": 1}), http.StatusCreated, nil)
	if run := e.ended(rule + "/runs"); run.Status != "completed" || run.Marked != 2 || run.Kept != 0 {
		e.t.Fatalf("the run %+v: want the two older revisions marked", run)
	}
	marks := map[string]ruleUnit{} // by the revision's time
	list := e.units(rule + "/marks")
	for _, m := range list {
		if m.Package != "acme-often" || m.Version != "1.0.0" || m.RevisedAt == nil {
			e.t.Fatalf("the mark %+v: want the package, the version and the revision's time", m)
		}
		marks[m.RevisedAt.String()] = m
	}
	if len(list) != 2 || len(marks) != 2 {
		e.t.Fatalf("the marks: %+v", list)
	}
	first, second := list[0], list[1]
	if first.RevisedAt.After(*second.RevisedAt) {
		first, second = second, first
	}

	e.scheduledRevisions("acme-often", one.RRev+"="+first.ID, two.RRev+"="+second.ID)
	e.scheduledRevisions("acme-seldom")

	var file struct{ Cleanup *struct{ MarkID string } }
	e.ruled(http.MethodGet, repoURL+"/items?path="+url.QueryEscape(binary.Stored("conan_package.tgz")), nil, http.StatusOK, &file)
	if file.Cleanup == nil || file.Cleanup.MarkID != first.ID {
		e.t.Fatalf("the read of the binary's file: %+v, want the mark of its recipe revision", file.Cleanup)
	}
	file.Cleanup = nil
	if e.ruled(http.MethodGet, repoURL+"/items?path="+url.QueryEscape(three.Stored("conanfile.py")), nil, http.StatusOK, &file); file.Cleanup != nil {
		e.t.Fatalf("the read of the newest revision's file: %+v, want no mark", file.Cleanup)
	}

	e.ruled(http.MethodPost, "/api/v1/cleanup-marks/"+second.ID+"/keep", nil, http.StatusOK, nil)
	if ex := e.units(rule + "/exceptions"); len(ex) != 1 || ex[0].Version != "1.0.0" || ex[0].RevisedAt == nil || !ex[0].RevisedAt.Equal(*second.RevisedAt) {
		e.t.Fatalf("the exceptions: %+v", ex)
	}
	e.scheduledRevisions("acme-often", one.RRev+"="+first.ID)
	var quota struct{ ScheduledBytes int64 }
	e.ruled(http.MethodGet, repoURL+"/storage-quota", nil, http.StatusOK, &quota)
	if quota.ScheduledBytes != size {
		e.t.Fatalf("scheduled bytes %d, want the %d of the revision and its binary", quota.ScheduledBytes, size)
	}

	run := e.ended(rule + "/execute")
	items := e.units("/api/v1/cleanup-runs/" + run.ID + "/items")
	if run.Status != "completed" || run.Removed != 1 || len(items) != 1 || items[0].RevisedAt == nil || !items[0].RevisedAt.Equal(*first.RevisedAt) ||
		items[0].SizeBytes != size || items[0].BytesFreed != size-shared {
		e.t.Fatalf("the execution %+v with %+v: want the oldest revision of %d bytes, %d of them shared", run, items, size, shared)
	}
	for _, c := range []struct {
		r    conantest.Revision
		want int
	}{{one, http.StatusNotFound}, {binary, http.StatusNotFound}, {two, http.StatusOK}, {three, http.StatusOK}, {alone, http.StatusOK}} {
		if a := e.get(e.carol, c.r.Path("conanmanifest.txt")); a.Status != c.want {
			e.t.Fatalf("%s after the execution: %d, want %d", c.r.Dir(), a.Status, c.want)
		}
	}
	var trash struct {
		Items []struct {
			Cause string
			Items int
		}
	}
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/trash-can/operations?repository="+url.QueryEscape(project+"/"+cleaned), e.admin, nil)
	if err := json.Unmarshal(a.Body, &trash); err != nil || len(trash.Items) != 1 || trash.Items[0].Cause != "cleanup" ||
		trash.Items[0].Items != len(one.Files)+len(binary.Files) {
		e.t.Fatalf("the trash can: %d %s", a.Status, a.Body)
	}

	e.scheduledRevisions("acme-often")

	e.upload(conantest.Recipe("acme-often/1.0.0", "four"))
	if run := e.ended(rule + "/runs"); run.Marked != 1 || run.Kept != 1 {
		e.t.Fatalf("the run after a fourth revision %+v: want the third marked and the second kept", run)
	}
	e.ruled(http.MethodPut, rule, spec(map[string]any{"keepNewest": 1}), http.StatusOK, nil, "If-Match", "*")
	if left := e.units(rule + "/marks"); len(left) != 0 {
		e.t.Fatalf("the marks of a rule that selects versions now: %+v", left)
	}
}
