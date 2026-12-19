//go:build integration

package npm

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// describedPackage is a plain package of the corpus with a deprecated version that has dependencies: the version a test caches, so
// that the description, the licence, the dependencies and the deprecation of its entry are all there to be shown.
func describedPackage(t testing.TB) (*corpus.Package, corpus.Version) {
	t.Helper()
	for _, p := range corpus.Default().Packages {
		if strings.HasPrefix(p.Name, "@") || len(p.Versions) < 2 || len(p.Versions) >= 30 {
			continue
		}
		for _, v := range p.Versions {
			if v.Deprecated != "" && len(v.Dependencies) > 0 {
				return p, v
			}
		}
	}
	t.Fatal("the corpus has no deprecated version with dependencies")
	return nil, corpus.Version{}
}

// TestR_NPM_050_ACachedVersionIsDescribedByItsEntryInTheStoredDocument: a version a remote repository cached has the row of its
// manifest a published one has, from its entry in the stored package document (R-NPM-050), and its README is read from the cached
// tarball (R-NPM-051). The package API answers the description, the licence, the dependencies and the deprecation of the entry, the
// README renders, and a version nobody fetched has no row. While its row is missing, the version's page takes the README and the facts of
// a local publish of the same tarball (api-and-ui.md Q-UI-2413): one publish of the cached tarball and two reads, well under a second.
func TestR_NPM_050_ACachedVersionIsDescribedByItsEntryInTheStoredDocument(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{Valkey: true})
	rep := r.start(1)[0]
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	p, v := describedPackage(t)

	doc := r.view(rep, rRemote, p.Name, r.tokA)
	if doc.Status != http.StatusOK {
		t.Fatalf("the package document: %d %.300s", doc.Status, doc.Body)
	}
	tgz := r.install(rep, tarballsOf(t, doc)[v.Version], r.tokA)
	if tgz.Status != http.StatusOK {
		t.Fatalf("the tarball: %d %.300s", tgz.Status, tgz.Body)
	}

	ops := r.st.Token(r.lead, scope.Default())
	// The management API's requests go to a replica of the role api, which serves no package protocol and builds no format host
	// (R-ARCH-001, Q-ARCH-1070).
	apiRep := r.st.Start(t, testenv.ReplicaOptions{Name: "api-a", Role: "api"})
	look := r.st.Do(apiRep, http.MethodGet, "/api/v1/packages/lookup?format=npm&name="+url.QueryEscape(p.Name), ops, nil)
	if look.Status != http.StatusOK {
		t.Fatalf("lookup: %d %s", look.Status, look.Body)
	}
	id, _ := look.JSON(t)["id"].(string)
	detail := "/api/v1/packages/" + id + "/versions/" + url.PathEscape(v.Version)
	var got map[string]any
	testenv.WaitFor(t, "the row of the cached version", 30*time.Second, func() bool {
		a := r.st.Do(rep, http.MethodGet, detail, ops, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the version: %d %s", a.Status, a.Body)
		}
		got = a.JSON(t)
		l, _ := got["licenses"].([]any)
		return len(l) > 0
	})
	if l, _ := got["licenses"].([]any); len(l) != 1 || l[0] != "MIT" {
		t.Errorf("licenses %v, want [MIT]", got["licenses"])
	}
	// The package's description is its newest version's: the one the remote cached.
	if pkg := r.st.Do(apiRep, http.MethodGet, "/api/v1/packages/"+id, ops, nil).JSON(t); pkg["description"] != p.Description {
		t.Errorf("description %v, want the entry's %q", pkg["description"], p.Description)
	}
	md, _ := got["metadata"].(map[string]any)
	deps, _ := md["dependencies"].(map[string]any)
	if len(deps) != len(v.Dependencies) {
		t.Errorf("dependencies %v, want %v", md["dependencies"], v.Dependencies)
	}
	for name, rng := range v.Dependencies {
		if deps[name] != rng {
			t.Errorf("dependency %s is %v, want %q", name, deps[name], rng)
		}
	}
	// The upstream's deprecation is the version's own member (R-API-085), not one of its metadata.
	if dep, _ := got["deprecation"].(map[string]any); dep["message"] != v.Deprecated || dep["scope"] != "version" || md["deprecated"] != nil {
		t.Errorf("deprecation %v, want the message %q", got["deprecation"], v.Deprecated)
	}
	if got["hasReadme"] != true {
		t.Errorf("hasReadme %v, want true: the cached tarball holds README.md", got["hasReadme"])
	}
	readme := r.st.Do(rep, http.MethodGet, detail+"/readme", ops, nil)
	if readme.Status != http.StatusOK || !strings.Contains(string(readme.Body), "Version "+v.Version+" of a synthetic package.") {
		t.Errorf("the README: %d %.300s", readme.Status, readme.Body)
	}

	repoID := r.st.Number(`SELECT id FROM repositories WHERE key = $1`, rRemote)
	if n := r.st.Number(`SELECT count(*) FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id
		JOIN packages pk ON pk.id = pv.package_id WHERE pk.repo_id = $1`, repoID); n != 1 {
		t.Errorf("the remote holds %d rows of npm_versions, want the one of the cached version", n)
	}
	if n := r.st.Number(`SELECT count(*) FROM npm_packages np JOIN packages pk ON pk.id = np.package_id WHERE pk.repo_id = $1`, repoID); n != 0 {
		t.Errorf("the remote holds %d rows of npm_packages: a cache has no dist-tags of its own", n)
	}
	// The dist-tags are the stored document's, for the versions the reader may read: those that name the cached version.
	tags, _ := md["distTags"].(map[string]any)
	for tag, ver := range p.DistTags {
		if (ver == v.Version) != (tags[tag] == ver) {
			t.Errorf("dist-tag %s at %s: the version answers %v", tag, ver, md["distTags"])
		}
	}
	if len(tags) > len(p.DistTags) {
		t.Errorf("dist-tags %v, the document has %v", tags, p.DistTags)
	}

	// The job read who the cached version depends on (api-and-ui.md R-API-086) from the manifest it wrote: the version is marked read and
	// its rows are the manifest's.
	if n := r.st.Number(`SELECT count(*) FROM package_dependency_reads d JOIN package_versions pv ON pv.id = d.version_id
		JOIN packages pk ON pk.id = pv.package_id WHERE pk.repo_id = $1`, repoID); n != 1 {
		t.Errorf("%d cached versions are marked read, want 1", n)
	}
	if got, want := r.st.Number(`SELECT count(*) FROM package_dependencies d JOIN package_versions pv ON pv.id = d.version_id
		JOIN packages pk ON pk.id = pv.package_id WHERE pk.repo_id = $1`, repoID), int64(len(v.Dependencies)); got != want {
		t.Errorf("%d rows of the cached version's dependencies, the version answers %d", got, want)
	}
	// A local publish of the same tarball, newer than the remote's copy, with a homepage of its own in its manifest.
	const homepage = "https://local.example.test/"
	r.publishTo(rep, rLocal2, r.tokA, pkg{Name: p.Name, Version: v.Version, Deps: v.Dependencies, Tarball: tgz.Body, Manifest: func(m map[string]any) {
		m["license"], m["homepage"] = "MIT", homepage
	}})
	// A version whose job failed after its attempts has no row: the task describe, which an operator runs (and a worker queues when it
	// starts), describes it without a request to the upstream; a second run finds nothing left and queues nothing.
	r.st.Exec(`DELETE FROM npm_versions WHERE version_id IN (SELECT pv.id FROM package_versions pv JOIN packages pk ON pk.id = pv.package_id
		WHERE pk.repo_id = $1)`, repoID)
	// Until then the page describes the remote's copy, the oldest, by the local copy of the identical tarball: its README, its licence
	// and its manifest's homepage (api-and-ui.md Q-UI-2413). A remote's copy described again since would show the corpus's homepage.
	borrowed := r.st.Do(rep, http.MethodGet, detail, ops, nil).JSON(t)
	files, _ := borrowed["files"].([]any)
	var fileURL any
	if len(files) == 1 {
		fileURL = files[0].(map[string]any)["downloadUrl"]
	}
	if md, _ := borrowed["metadata"].(map[string]any); borrowed["hasReadme"] != true || md["homepage"] != homepage ||
		!strings.Contains(fmt.Sprint(fileURL), "/"+rRemote+"/") {
		t.Errorf("the version without its row: hasReadme %v, homepage %v, file %v, want the local copy's README and facts on the remote's copy",
			borrowed["hasReadme"], md["homepage"], fileURL)
	}
	if l, _ := borrowed["licenses"].([]any); len(l) != 1 || l[0] != "MIT" {
		t.Errorf("licenses %v, want the local copy's [MIT]", borrowed["licenses"])
	}
	if readme := r.st.Do(rep, http.MethodGet, detail+"/readme", ops, nil); readme.Status != http.StatusOK ||
		!strings.Contains(string(readme.Body), "Version "+v.Version+" of a synthetic package.") {
		t.Errorf("the README of the version without its row: %d %.300s", readme.Status, readme.Body)
	}
	upstream := r.stub.Counts().Total()
	// The run queues the package, unless a run the scheduler queued (on a new database its latest due slot) queued it already.
	if res := runTask(t, r.st, rep, r.opsPAT, "describe"); !strings.Contains(res, `"queued": 1`) && !strings.Contains(res, `"queued": 0`) {
		t.Errorf("the first run's result %s, want one package queued or none", res)
	}
	testenv.WaitFor(t, "the row of the version described again", 30*time.Second, func() bool {
		return r.st.Number(`SELECT count(*) FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id
			JOIN packages pk ON pk.id = pv.package_id WHERE pk.repo_id = $1`, repoID) == 1
	})
	if res := runTask(t, r.st, rep, r.opsPAT, "describe"); !strings.Contains(res, `"queued": 0`) {
		t.Errorf("the second run's result %s, want nothing queued", res)
	}
	if after := r.stub.Counts().Total(); after != upstream {
		t.Errorf("the description of the cached version made %d requests to the upstream", after-upstream)
	}
}

// runTask runs a maintenance task as an operator does and returns the result of its job once it succeeded.
func runTask(t *testing.T, st *testenv.Stack, rep *testenv.Replica, token, task string) string {
	t.Helper()
	// A run the scheduler queued (on a new database its latest due slot) ends first: a task runs once at a time.
	testenv.WaitFor(t, "the task to be idle", 60*time.Second, func() bool {
		return st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND state IN ('queued', 'running')`, task) == 0
	})
	before := st.Number(`SELECT count(*) FROM job WHERE kind = $1`, task)
	if a := st.Do(rep, http.MethodPost, "/api/v1/system/tasks/"+task+"/run", token, nil); a.Status != http.StatusAccepted {
		t.Fatalf("run %s: %d %s", task, a.Status, a.Body)
	}
	testenv.WaitFor(t, "the run of "+task, 60*time.Second, func() bool {
		return st.Number(`SELECT count(*) FROM job WHERE kind = $1`, task) > before &&
			st.Number(`SELECT count(*) FROM job WHERE kind = $1 AND state IN ('queued', 'running')`, task) == 0
	})
	if s := st.Text(`SELECT state::text FROM job WHERE kind = $1 ORDER BY created_at DESC LIMIT 1`, task); s != "succeeded" {
		t.Fatalf("the run of %s ended %s: %s", task, s, st.Text(`SELECT COALESCE(error::text, '') FROM job WHERE kind = $1 ORDER BY created_at DESC LIMIT 1`, task))
	}
	return st.Text(`SELECT COALESCE(result::text, '') FROM job WHERE kind = $1 ORDER BY created_at DESC LIMIT 1`, task)
}
