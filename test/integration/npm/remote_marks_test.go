//go:build integration

package npm

import (
	"fmt"
	"net/http"
	neturl "net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// documentURL is the path of a tarball below the registry URL of a repository.
func tarballRoute(repo, name, version string) string {
	return "/api/npm/it/" + repo + "/" + name + "/-/" + corpus.TarballFile(name, version)
}

func (r *renv) tarball(rep *testenv.Replica, repo, name, version, token string) testenv.Answer {
	r.t.Helper()
	return r.st.Do(rep, http.MethodGet, tarballRoute(repo, name, version), token, nil)
}

// listedVersions counts the versions the stored document of a package lists, and the unlisted ones.
func (r *renv) listedVersions(repo, name string) (listed, unlisted int64) {
	r.t.Helper()
	q := `SELECT count(*) FROM npm_remote_versions v JOIN repositories r ON r.id = v.repo_id WHERE r.key = $1 AND v.name = $2 AND v.listed = $3`
	return r.st.Number(q, repo, name, true), r.st.Number(q, repo, name, false)
}

func TestR_NPM_024_TwoReplicasThatFillOneDocumentAtOnceKeepTheNewerOne(t *testing.T) {
	// Valkey is stopped: the cross-replica lock does not exist, and both replicas fetch. The upstream
	// answers the first request with the current document and the second with an older copy, held
	// back so that it commits last; and the other way round: the older answer arrives first.
	for _, c := range []struct {
		name string
		mode func(string) npmstub.Mode
	}{
		{"the older copy commits last", func(n string) npmstub.Mode {
			return npmstub.Mode{StaleCopy: []string{n}, StaleCopySkip: 1, StaleCopyDelayMS: 700}
		}},
		{"the older copy arrives first", func(n string) npmstub.Mode {
			return npmstub.Mode{StaleCopy: []string{n}, DelayMS: map[string]int{"document": 100}}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRemoteEnv(t, remoteOptions{})
			reps := r.start(2)
			p := upstreamPackage(t, 4)
			newest := p.Versions[len(p.Versions)-1].Version
			if err := r.stub.SetMode(c.mode(p.Name)); err != nil {
				t.Fatal(err)
			}
			var wg sync.WaitGroup
			answers := make([]testenv.Answer, 2)
			for i := range reps {
				wg.Add(1)
				go func() {
					defer wg.Done()
					answers[i] = r.view(reps[i], rRemote, p.Name, r.tokA)
				}()
			}
			wg.Wait()
			for i, a := range answers {
				if a.Status != 200 {
					t.Fatalf("replica %d: %d %s", i, a.Status, a.Body)
				}
			}
			if got := r.upstreamDocs(p.Name); got != 2 {
				t.Fatalf("%d upstream requests: both replicas should have fetched", got)
			}
			if err := r.stub.SetMode(npmstub.Mode{}); err != nil {
				t.Fatal(err)
			}
			// Afterwards the stored document is the newer one, on every replica.
			for i, rep := range reps {
				a := r.view(rep, rRemote, p.Name, r.tokA)
				vs := versionsOf(t, a)
				if len(vs) != len(p.Versions) {
					t.Errorf("replica %d lists %d versions, the newer document has %d", i, len(vs), len(p.Versions))
				}
				// every tarball it lists installs
				addr := tarballsOf(t, a)[newest]
				if got := r.install(rep, addr, r.tokA); got.Status != 200 {
					t.Errorf("replica %d: the newest version does not install: %d %.200s", i, got.Status, got.Body)
				}
			}
			listed, unlisted := r.listedVersions(rRemote, p.Name)
			if listed != int64(len(p.Versions)) || unlisted != 0 {
				t.Errorf("npm_remote_versions: %d listed, %d unlisted; want %d and 0", listed, unlisted, len(p.Versions))
			}
			if n := r.events("npm.remote.version_removed", p.Name, ""); n != 0 {
				t.Errorf("%d npm.remote.version_removed events", n)
			}
		})
	}
}

// otherUpstream starts a second registry with the same corpus.
func (r *renv) otherUpstream() (*npmstub.Server, string) {
	r.t.Helper()
	other, err := npmstub.New(npmstub.Config{})
	if err != nil {
		r.t.Fatal(err)
	}
	run, err := other.Start("127.0.0.1:0", r.ss.ServerConfig())
	if err != nil {
		r.t.Fatal(err)
	}
	r.t.Cleanup(func() { _ = run.Close() })
	return other, run.URL + "/"
}

// moveTo gives the remote repository another upstream address. A replica started before keeps the one it read.
func (r *renv) moveTo(url string) {
	r.t.Helper()
	r.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,url}', to_jsonb($2::text)), config_version = config_version + 1
		WHERE key = $1`, rRemote, url)
}

// TestR_NPM_024_ADocumentOfAnotherAddressReplacesTheStoredOne (Q-REPO-206370): time.modified orders the documents of one upstream
// address. Under another remote.url the document that address serves is stored with its records, also where it says that it is older.
// Integration, area npm, about 1 s: one package of the corpus.
func TestR_NPM_024_ADocumentOfAnotherAddressReplacesTheStoredOne(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	p := upstreamPackage(t, 4)
	if vs := versionsOf(t, r.view(r.start(1)[0], rRemote, p.Name, r.tokA)); len(vs) != len(p.Versions) {
		t.Fatalf("the first address lists %d versions, want %d", len(vs), len(p.Versions))
	}
	other, url := r.otherUpstream()
	if err := other.SetMode(npmstub.Mode{StaleCopy: []string{p.Name}}); err != nil { // one version less, and an earlier time.modified
		t.Fatal(err)
	}
	r.moveTo(url)
	r.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute' WHERE path = $1`, p.Name) // as the invalidation of the update does
	rep := r.start(1)[0]                                                                                          // reads the repository as it is now
	for _, what := range []string{"the first read of the other address", "the next one"} {
		if vs := versionsOf(t, r.view(rep, rRemote, p.Name, r.tokA)); len(vs) != len(p.Versions)-1 {
			t.Errorf("%s lists %d versions, want the %d of that address", what, len(vs), len(p.Versions)-1)
		}
	}
	if n := other.Counts().Documents(p.Name); n != 1 {
		t.Errorf("%d requests for the document to the other address, want 1", n)
	}
	if listed, unlisted := r.listedVersions(rRemote, p.Name); listed != int64(len(p.Versions)-1) || unlisted != 1 {
		t.Errorf("npm_remote_versions: %d listed, %d unlisted; want %d and 1", listed, unlisted, len(p.Versions)-1)
	}
}

// heldRow says whether the job described the cached version (R-NPM-050): its row of npm_versions is the entry the served document
// keeps once the upstream drops the version.
func (r *renv) heldRow(repo, name, version string) bool {
	r.t.Helper()
	return r.st.Number(`SELECT count(*) FROM npm_versions nv JOIN package_versions pv ON pv.id = nv.version_id
		JOIN packages pk ON pk.id = pv.package_id JOIN repositories rp ON rp.id = pk.repo_id
		WHERE rp.key = $1 AND pk.name = $2 AND pv.version = $3`, repo, name, version) == 1
}

// TestR_NPM_026_AVersionTheUpstreamDroppedStaysInTheDocumentAndItsTarballIsServed is the owner's rule of 2026-12-02 (Q-REPO-494):
// what the cache holds stays served and listed when the upstream deletes it. The period is 0, so the document is expired at once.
func TestR_NPM_026_AVersionTheUpstreamDroppedStaysInTheDocumentAndItsTarballIsServed(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: everyRequest, Valkey: true})
	reps := r.start(2)
	rep := reps[0]
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	p := upstreamPackage(t, 4)
	held := p.Versions[1]
	if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
		t.Fatal(a.Status)
	}
	if a := r.tarball(rep, rRemote, p.Name, held.Version, r.tokA); a.Status != 200 {
		t.Fatalf("the tarball is not cached: %d", a.Status)
	}
	testenv.WaitFor(t, "the row of the cached version", 30*time.Second, func() bool { return r.heldRow(rRemote, p.Name, held.Version) })
	if err := r.stub.Drop(p.Name, held.Version); err != nil {
		t.Fatal(err)
	}
	r.stub.Reset()

	// A lockfile install asks for the cached tarball alone: it is served from the cache, and the upstream is not asked, although
	// the package document expired.
	if a := r.tarball(rep, rRemote, p.Name, held.Version, r.tokA); a.Status != 200 || integrityOf(a.Body) != held.Dist.Integrity {
		t.Fatalf("the cached tarball: %d", a.Status)
	}
	if got := r.stub.Counts().Total(); got != 0 {
		t.Errorf("the upstream saw %d requests before a cached tarball was served, want none", got)
	}

	// The expired document is revalidated and still lists the version, whose tarball installs from the address it names.
	doc := r.view(reps[1], rRemote, p.Name, r.tokA)
	if vs := versionsOf(t, doc); len(vs) != len(p.Versions) || !contains(","+strings.Join(vs, ",")+",", ","+held.Version+",") {
		t.Fatalf("the document lists %v", vs)
	}
	if a := r.install(reps[1], tarballsOf(t, doc)[held.Version], r.tokA); a.Status != 200 {
		t.Errorf("the address the document names: %d", a.Status)
	}
	if listed, unlisted := r.listedVersions(rRemote, p.Name); unlisted != 1 || listed != int64(len(p.Versions)-1) {
		t.Errorf("npm_remote_versions: %d listed, %d unlisted", listed, unlisted)
	}
	if n := r.events("npm.remote.version_removed", p.Name, ""); n != 1 {
		t.Errorf("%d npm.remote.version_removed events", n)
	}
	// A virtual repository with the remote as a member merges it too.
	if vs := versionsOf(t, r.view(rep, rAll, p.Name, r.tokA)); !contains(","+strings.Join(vs, ",")+",", ","+held.Version+",") {
		t.Errorf("the virtual repository lists %v", vs)
	}
	// The files address and the cache view serve it, and so does a replica that holds nothing from Valkey or memory.
	files := r.st.Do(reps[1], http.MethodGet, "/files/it/"+rRemote+"/"+p.Name+"/-/"+corpus.TarballFile(p.Name, held.Version), r.tokA, nil)
	if files.Status != 200 {
		t.Errorf("/files/: %d", files.Status)
	}
	if cv := r.st.Do(reps[1], http.MethodGet, strings.Replace(tarballRoute(rRemote, p.Name, held.Version), rRemote, rRemote+"~cache", 1), r.tokA, nil); cv.Status != 200 {
		t.Errorf("cache view: %d", cv.Status)
	}
	if got := r.tarball(r.replica("web-fresh"), rRemote, p.Name, held.Version, r.tokA); got.Status != 200 {
		t.Errorf("a replica without any cache: %d", got.Status)
	}
}

// TestR_NPM_026_ManyVersionsGoneAtOnceAreOneEvent (Q-NPM-138): a refresh that finds 101 versions of a package gone marks each of them and
// writes one event with their number and the first 100 names. Integration, about 0.2 s after the stack, 102 tarballs of a few hundred
// bytes that only the upstream holds and a document of some 60 KB.
func TestR_NPM_026_ManyVersionsGoneAtOnceAreOneEvent(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: everyRequest})
	rep := r.start(1)[0]
	const name, gone = "quader-test-shrinking", 101
	for i := range gone + 1 {
		if err := r.stub.Publish(name, fmt.Sprintf("1.0.%d", i), nil); err != nil {
			t.Fatal(err)
		}
	}
	if a := r.view(rep, rRemote, name, r.tokA); a.Status != 200 || len(versionsOf(t, a)) != gone+1 {
		t.Fatalf("the document: %d", a.Status)
	}
	for i := range gone {
		if err := r.stub.Drop(name, fmt.Sprintf("1.0.%d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if a := r.view(rep, rRemote, name, r.tokA); a.Status != 200 || len(versionsOf(t, a)) != 1 {
		t.Fatalf("the document after the upstream dropped %d versions: %d", gone, a.Status)
	}
	if listed, unlisted := r.listedVersions(rRemote, name); listed != 1 || unlisted != gone {
		t.Errorf("npm_remote_versions: %d listed, %d unlisted", listed, unlisted)
	}
	got := r.st.Text(`SELECT string_agg(concat_ws(' ', details ->> 'package', details ->> 'count', jsonb_array_length(details -> 'versions'),
			details -> 'versions' ->> 0, details -> 'versions' ->> 99, details ->> 'version'), ', ')
		FROM audit_event WHERE action = 'npm.remote.version_removed' AND path = $1`, name)
	if want := name + " 101 100 1.0.0 1.0.99"; got != want {
		t.Errorf("the events read %q, want %q", got, want)
	}
}

// TestR_NPM_026_RefusingRemovedVersionsADroppedVersionIsGoneFromDocumentsAndTarballs: with npm.serveRemovedVersions false a version
// the upstream stopped listing is refused on every route and left out of the documents, cached or not (Q-NPM-13).
func TestR_NPM_026_RefusingRemovedVersionsADroppedVersionIsGoneFromDocumentsAndTarballs(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: 2, NPM: map[string]any{"serveRemovedVersions": false}})
	reps := r.start(2)
	rep := reps[0]
	p := upstreamPackage(t, 4)
	evil := p.Versions[1].Version
	if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 200 {
		t.Fatal(a.Status)
	}
	if a := r.tarball(rep, rRemote, p.Name, evil, r.tokA); a.Status != 200 {
		t.Fatalf("the tarball is not cached: %d", a.Status)
	}
	if err := r.stub.Drop(p.Name, evil); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2200 * time.Millisecond)
	r.stub.Reset()

	// A lockfile install pins the version and asks no document: 404, one conditional document request.
	a := r.tarball(rep, rRemote, p.Name, evil, r.tokA)
	if a.Status != 404 {
		t.Fatalf("the dropped version answers %d", a.Status)
	}
	if docs, cond := r.upstreamDocs(p.Name), r.stub.Counts().ConditionalDocuments(p.Name); docs != 1 || cond != 1 {
		t.Errorf("%d document requests, %d conditional; want one conditional request", docs, cond)
	}
	if listed, unlisted := r.listedVersions(rRemote, p.Name); unlisted != 1 || listed != int64(len(p.Versions)-1) {
		t.Errorf("npm_remote_versions: %d listed, %d unlisted", listed, unlisted)
	}
	if n := r.events("npm.remote.version_removed", p.Name, ""); n != 1 {
		t.Errorf("%d npm.remote.version_removed events", n)
	}
	// Repeated within the period, the upstream records no request.
	for _, rp := range reps {
		if got := r.tarball(rp, rRemote, p.Name, evil, r.tokA); got.Status != 404 {
			t.Errorf("another request: %d", got.Status)
		}
	}
	if got := r.stub.Counts().Total(); got != 1 {
		t.Errorf("the upstream saw %d requests, want the one conditional request", got)
	}

	// Documents no longer list it, and neither the files address nor the cache view serves it.
	if vs := versionsOf(t, r.view(reps[1], rRemote, p.Name, r.tokA)); len(vs) != len(p.Versions)-1 || contains(strings.Join(vs, ","), evil+",") {
		t.Errorf("the document lists %v", vs)
	}
	files := r.st.Do(reps[1], http.MethodGet, "/files/it/"+rRemote+"/"+p.Name+"/-/"+corpus.TarballFile(p.Name, evil), r.tokA, nil)
	if files.Status != 404 {
		t.Errorf("/files/: %d", files.Status)
	}
	if cv := r.st.Do(reps[1], http.MethodGet, strings.Replace(tarballRoute(rRemote, p.Name, evil), rRemote, rRemote+"~cache", 1), r.tokA, nil); cv.Status != 404 {
		t.Errorf("cache view: %d", cv.Status)
	}
	// The marks are PostgreSQL state: a replica that holds nothing from Valkey or memory (the state
	// after FLUSHALL and a restart) answers alike.
	fresh := r.replica("web-fresh")
	if got := r.tarball(fresh, rRemote, p.Name, evil, r.tokA); got.Status != 404 {
		t.Errorf("a replica without any cache: %d", got.Status)
	}
	// Another version still installs.
	other := p.Versions[0].Version
	if got := r.tarball(fresh, rRemote, p.Name, other, r.tokA); got.Status != 200 {
		t.Errorf("an unaffected version: %d", got.Status)
	}
}

// TestR_NPM_025_RefusingRemovedVersionsADeletedPackageIs404: with npm.serveRemovedVersions false the document and the cached
// tarballs of a package the upstream deleted answer 404 (R-NPM-026). It is the case that reads the withdrawal from PostgreSQL
// (upstream_gone_at into the tarball's facts); the rule itself is the gate's unit test. The period is 0: nothing waits for a clock.
func TestR_NPM_025_RefusingRemovedVersionsADeletedPackageIs404(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{MetadataTTL: everyRequest, NPM: map[string]any{"serveRemovedVersions": false}})
	rep := r.start(1)[0]
	p := upstreamPackage(t, 3)
	v := p.Versions[0].Version
	r.view(rep, rRemote, p.Name, r.tokA)
	if a := r.tarball(rep, rRemote, p.Name, v, r.tokA); a.Status != 200 {
		t.Fatal(a.Status)
	}
	if err := r.stub.SetMode(npmstub.Mode{Gone: []string{p.Name}}); err != nil {
		t.Fatal(err)
	}
	if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 404 {
		t.Errorf("the document of a gone package: %d", a.Status)
	}
	if a := r.tarball(rep, rRemote, p.Name, v, r.tokA); a.Status != 404 {
		t.Errorf("the tarball of a gone package: %d", a.Status)
	}
	if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'proxy.upstream_gone' AND repository = $1`, "it/"+rRemote); n < 1 {
		t.Errorf("%d proxy.upstream_gone events", n)
	}
}

// TestR_NPM_026_ADeletionCountsAtTheAddressThatAnswered (Q-REPO-206370): with npm.serveRemovedVersions false a package the upstream
// deleted is served again from the cache once the repository has another address that has not said so, through a virtual repository too,
// and the search finds it. A cached tarball is served there after its package's document was read at that address, whatever period the
// stored one has left. Integration, area npm, about 1 s: two packages of the corpus.
func TestR_NPM_026_ADeletionCountsAtTheAddressThatAnswered(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{NPM: map[string]any{"serveRemovedVersions": false}})
	rep := r.start(1)[0]
	p := upstreamPackage(t, 3)
	q := corpus.Default().Packages[slices.IndexFunc(corpus.Default().Packages, func(o *corpus.Package) bool {
		return o != p && !strings.HasPrefix(o.Name, "@") && len(o.Versions) > 0
	})]
	v, w := p.Versions[0].Version, q.Versions[0].Version
	for name, version := range map[string]string{p.Name: v, q.Name: w} {
		r.view(rep, rRemote, name, r.tokA)
		if a := r.tarball(rep, rRemote, name, version, r.tokA); a.Status != 200 {
			t.Fatalf("%s: %d", name, a.Status)
		}
	}
	if err := r.stub.SetMode(npmstub.Mode{Gone: []string{p.Name}}); err != nil {
		t.Fatal(err)
	}
	r.st.Exec(`UPDATE remote_cache_entries SET expires_at = now() - interval '1 minute' WHERE path = $1`, p.Name)
	if a := r.view(rep, rRemote, p.Name, r.tokA); a.Status != 404 {
		t.Errorf("the document of a deleted package: %d, want 404", a.Status)
	}
	if a := r.tarball(rep, rRemote, p.Name, v, r.tokA); a.Status != 404 {
		t.Errorf("the tarball of a deleted package: %d, want 404", a.Status)
	}

	other, url := r.otherUpstream()
	r.moveTo(url)
	rep = r.start(1)[0]
	if a := r.tarball(rep, rRemote, q.Name, w, r.tokA); a.Status != 200 {
		t.Errorf("a tarball whose document has a period left: %d", a.Status)
	}
	if n := other.Counts().Documents(q.Name); n != 1 {
		t.Errorf("%d requests for its document to the other address, want 1", n)
	}
	if err := other.SetMode(npmstub.Mode{Down: npmstub.DownUnavailable}); err != nil {
		t.Fatal(err)
	}
	if a := r.tarball(rep, rRemote, p.Name, v, r.tokA); a.Status != 200 {
		t.Errorf("the tarball while the other address fails: %d, want the cached one", a.Status)
	}
	if a := r.view(rep, rAll, p.Name, r.tokA); a.Status != 200 || !slices.Contains(versionsOf(t, a), v) {
		t.Errorf("the package through a virtual repository while the other address fails: %d, want the stored document's versions", a.Status)
	}
	hits, _ := r.searchHits(rep, rRemote, r.tokA, neturl.Values{"text": {p.Name}})
	if !slices.ContainsFunc(hits, func(h string) bool { return strings.HasPrefix(h, p.Name+"@") }) {
		t.Errorf("the search finds %v, want %s among them", hits, p.Name)
	}
}
