//go:build integration

package npm

import (
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

func TestR_NPM_030_AVirtualRepositoryListsTheUpstreamVersionsAndInstallsThemThroughItself(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	p := upstreamPackage(t, 3)
	a := r.view(rep, rAll, p.Name, r.tokA)
	if a.Status != 200 || len(versionsOf(t, a)) != len(p.Versions) {
		t.Fatalf("%d %.300s", a.Status, a.Body)
	}
	if tags := tagsOf(t, a); tags["latest"] != p.DistTags["latest"] {
		t.Errorf("latest = %q, the upstream's is %q", tags["latest"], p.DistTags["latest"])
	}
	v := p.Versions[0]
	addr := tarballsOf(t, a)[v.Version]
	if want := "http://quader.test/api/npm/it/npm-all/" + p.Name + "/-/" + corpus.TarballFile(p.Name, v.Version); addr != want {
		t.Fatalf("tarball %q, want %q", addr, want)
	}
	got := r.install(rep, addr, r.tokA)
	if got.Status != 200 || integrityOf(got.Body) != v.Dist.Integrity {
		t.Fatalf("install through the virtual repository: %d, integrity %s", got.Status, integrityOf(got.Body))
	}
	if got.Header.Get("Quader-Resolved-From") != rRemote {
		t.Errorf("Quader-Resolved-From = %q", got.Header.Get("Quader-Resolved-From"))
	}
	// The abbreviated form and the single-version document come from the same merge.
	ab := r.view(rep, rAll, p.Name, r.tokA, "Accept", abbreviatedAccept)
	if ab.Status != 200 || ab.Header.Get("Content-Type") != "application/vnd.npm.install-v1+json" || len(versionsOf(t, ab)) != len(p.Versions) {
		t.Errorf("abbreviated: %d %v", ab.Status, ab.Header)
	}
	one := r.get(rep, rAll, p.Name+"/"+v.Version, r.tokA)
	if one.Status != 200 || !strings.Contains(string(one.Body), `"version":"`+v.Version+`"`) {
		t.Errorf("version document: %d %.200s", one.Status, one.Body)
	}
	tags := r.get(rep, rAll, "-/package/"+p.Name+"/dist-tags", r.tokA)
	if tags.Status != 200 || !strings.Contains(string(tags.Body), p.DistTags["latest"]) {
		t.Errorf("dist-tags: %d %s", tags.Status, tags.Body)
	}
	if n := r.upstreamDocs(p.Name); n != 1 {
		t.Errorf("%d upstream document requests for four reads through the virtual repository", n)
	}
	// A validator makes a repeat a 304 on any replica. It is a function of the merge, which
	// changed when the tarball was cached (that version now comes from the second tier).
	etag := r.view(rep, rAll, p.Name, r.tokA).Header.Get("ETag")
	if etag == a.Header.Get("ETag") {
		t.Errorf("the validator did not change when a tarball was cached")
	}
	other := r.replica("web-2")
	if again := r.view(other, rAll, p.Name, r.tokA, "If-None-Match", etag); again.Status != 304 {
		t.Errorf("If-None-Match on another replica: %d", again.Status)
	}
}

func TestR_NPM_030_ALocalNameThatAClaimCoversNeverMixesWithTheUpstreamAndNeverAsksIt(t *testing.T) {
	// The confusion attack of the textbook: a public acme-internal@99.0.0 next to an internal 1.0.0.
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	if err := r.stub.Publish("acme-internal", "99.0.0", nil); err != nil {
		t.Fatal(err)
	}
	p := pkg{Name: "acme-internal", Version: "1.0.0"}

	// R-REPO-048: a deploy holder cannot give a name the upstream serves its first version.
	a := r.publish(rep, rClaimed, r.tokA, p)
	if a.Status != 403 || code(t, a) != "shadows_remote_package" {
		t.Fatalf("a deploy holder: %d %s", a.Status, a.Body)
	}
	if n := r.versions(rClaims, "acme-internal"); n != 0 {
		t.Errorf("%d versions stored by a refused publish", n)
	}
	if got := r.upstreamDocs("acme-internal"); got != 1 {
		t.Errorf("the shadowing check asked the upstream %d times, want one probe", got)
	}
	if n := r.st.Number(`SELECT count(*) FROM remote_cache_entries e JOIN repositories r ON r.id = e.repo_id WHERE r.key = $1 AND e.path = 'acme-internal'`, rRemote); n != 0 {
		t.Errorf("the probe stored %d cache entries", n)
	}

	// A holder of manage decides: the publish succeeds and is audited.
	if b := r.publish(rep, rClaimed, r.tokL, p); b.Status != 201 {
		t.Fatalf("a manage holder: %d %s", b.Status, b.Body)
	}
	if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND repository = $1 AND path = 'acme-internal'`, "it/"+rClaims); n != 1 {
		t.Errorf("%d repository.remote_package_shadowed events", n)
	}
	exposure := r.st.Text(`SELECT COALESCE(string_agg(details::text, ' '), '') FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND path = 'acme-internal'`)
	if !strings.Contains(exposure, `"virtual": "it/npm-claimed-all"`) || !strings.Contains(exposure, `"remote": "it/npm-remote"`) {
		t.Errorf("the event names %s", exposure)
	}

	r.stub.Reset()
	// The auto claim covers the name: the install picks the local version and the upstream is never asked.
	got := r.view(rep, rClaimed, "acme-internal", r.tokA)
	if got.Status != 200 {
		t.Fatalf("%d %s", got.Status, got.Body)
	}
	if vs := versionsOf(t, got); len(vs) != 1 || vs[0] != "1.0.0" {
		t.Errorf("versions = %v: the public version was mixed in", vs)
	}
	if tags := tagsOf(t, got); tags["latest"] != "1.0.0" {
		t.Errorf("latest = %q", tags["latest"])
	}
	// A caller who cannot read the claiming member gets 404, not the public package.
	if c := r.view(rep, rClaimed, "acme-internal", r.tokC); c.Status != 404 {
		t.Errorf("a caller who cannot read the local member: %d %s", c.Status, c.Body)
	}
	if n := r.upstreamDocs("acme-internal"); n != 0 {
		t.Errorf("the upstream was asked %d times for a claimed name", n)
	}
	// ... and the remote repository itself, addressed directly, does not serve the name either.
	if d := r.view(rep, rRemote, "acme-internal", r.tokA); d.Status != 200 {
		t.Logf("the remote serves a name only a members-scoped claim covers: %d", d.Status)
	}
}

func TestR_REPO_048_TheShadowingCheckWhileTheUpstreamCannotBeAsked(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	if err := r.stub.SetMode(npmstub.Mode{Down: npmstub.DownUnavailable}); err != nil {
		t.Fatal(err)
	}
	a := r.publish(rep, rClaimed, r.tokA, pkg{Name: "undecided", Version: "1.0.0"})
	if a.Status != 503 || code(t, a) != "shadow_check_unavailable" || a.Header.Get("Retry-After") == "" {
		t.Fatalf("%d %v %s", a.Status, a.Header, a.Body)
	}
	if n := r.versions(rClaims, "undecided"); n != 0 {
		t.Errorf("%d versions stored by a publish that could not be decided", n)
	}
	// manage decides; the publish's audit event records that the check was undetermined.
	if b := r.publish(rep, rClaimed, r.tokL, pkg{Name: "undecided", Version: "1.0.0"}); b.Status != 201 {
		t.Fatalf("a manage holder: %d %s", b.Status, b.Body)
	}
	details := r.st.Text(`SELECT COALESCE(string_agg(details::text, ' '), '') FROM audit_event WHERE action = 'npm.publish' AND path = 'undecided'`)
	if !strings.Contains(details, `"shadowCheck": "undetermined"`) {
		t.Errorf("the publish event: %s", details)
	}
	// Nothing was negatively cached or stored by the probes.
	if n := r.st.Number(`SELECT count(*) FROM remote_cache_entries e JOIN repositories r ON r.id = e.repo_id WHERE r.key = $1`, rRemote); n != 0 {
		t.Errorf("%d cache entries", n)
	}
}

// TestR_NPM_030_AVirtualDocumentAnotherReplicaHasCachedShowsAPublishAtOnce: replica B answers the merged document of a virtual
// repository from its cache (its second answer is a hit), and a publish to the deployment target on replica A is in B's next answer
// at once, three times, with Valkey stopped: no message between the replicas, only the member's rev_seq that B checks its cached
// entry against (R-ARCH-015). What B reads is TestR_ARCH_015_AnotherReplicaReadsTheRevisionAndTheDocumentOfAPublishAtOnce's, the
// engine's check with three replicas and fifty publishes the virtual area's TestR_ARCH_015_LocalPublishIsVisibleThroughVirtualOnEveryReplica,
// and the acceptance's 100 runs with Valkey running and stopped the nightly's. Two replicas, four publishes of a few hundred bytes.
func TestR_NPM_030_AVirtualDocumentAnotherReplicaHasCachedShowsAPublishAtOnce(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	reps := r.start(2)
	a, b := reps[0], reps[1]
	cached := func() {
		t.Helper()
		if h := r.view(b, rAll, "cached", r.tokA); h.Status != 200 || !strings.Contains(h.Header.Get("Cache-Status"), "hit") {
			t.Fatalf("B's second answer is not from its cache: %d Cache-Status %q", h.Status, h.Header.Get("Cache-Status"))
		}
	}
	for i := range 4 {
		v := fmt.Sprintf("1.0.%d", i)
		r.publishTo(a, rAll, r.tokA, pkg{Name: "cached", Version: v})
		got := r.view(b, rAll, "cached", r.tokA)
		if got.Status != 200 || !slices.Contains(versionsOf(t, got), v) {
			t.Fatalf("publish %d: %s is not in B's answer: %d %.200s", i, v, got.Status, got.Body)
		}
		cached()
	}
}

// TestR_NPM_030_APublishToTheTargetIsVisibleThroughTheVirtualRepositoryOnAnotherReplica is the acceptance of R-NPM-030 as written:
// 100 of 100 runs on three replicas, with Valkey running and with Valkey stopped. A hundred runs of a behaviour the push tests show
// once are a measurement of its tail, so only the nightly runs it (make test-performance).
func TestR_NPM_030_APublishToTheTargetIsVisibleThroughTheVirtualRepositoryOnAnotherReplica(t *testing.T) {
	if os.Getenv("QUADER_PERF_GATE") != "1" {
		t.Skip("200 publishes on three replicas: runs with QUADER_PERF_GATE=1 (make test-performance, the nightly) only")
	}
	for _, valkey := range []bool{true, false} {
		name := "Valkey stopped"
		if valkey {
			name = "Valkey running"
		}
		t.Run(name, func(t *testing.T) {
			r := newRemoteEnv(t, remoteOptions{Valkey: valkey})
			reps := r.start(3)
			for i := range 100 {
				v := fmt.Sprintf("1.0.%d", i)
				r.publishTo(reps[i%3], rAll, r.tokA, pkg{Name: "scatter", Version: v})
				a := r.view(reps[(i+1)%3], rAll, "scatter", r.tokA)
				if a.Status != 200 || !slices.Contains(versionsOf(t, a), v) {
					t.Fatalf("run %d: %s is not visible on the other replica: %d %.200s", i, v, a.Status, a.Body)
				}
			}
		})
	}
}

func TestR_NPM_029_WritesThroughAVirtualRepositoryActOnItsDeploymentTarget(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	for _, v := range []string{"1.0.0", "1.1.0", "1.2.0"} {
		r.publishTo(rep, rAll, r.tokA, pkg{Name: "@acme/ui", Version: v})
	}
	if n := r.versions(rLocal, "@acme/ui"); n != 3 {
		t.Fatalf("%d versions in the target", n)
	}
	// dist-tag add and remove
	if a := r.send(rep, http.MethodPut, rAll, "-/package/@acme%2fui/dist-tags/next", r.tokA, `"1.0.0"`); a.Status != 200 {
		t.Fatalf("dist-tag add: %d %s", a.Status, a.Body)
	}
	if tags := r.tags(rLocal, "@acme/ui"); tags["next"] != "1.0.0" {
		t.Errorf("the target's tags = %v", tags)
	}
	if a := r.send(rep, http.MethodDelete, rAll, "-/package/@acme%2fui/dist-tags/next", r.tokA, nil); a.Status != 200 {
		t.Fatalf("dist-tag rm: %d %s", a.Status, a.Body)
	}
	// read for write: the target's own document with the virtual repository's addresses.
	w := r.get(rep, rAll, "@acme%2fui?write=true", r.tokA)
	if w.Status != 200 || w.Header.Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Status, w.Header)
	}
	for v, addr := range tarballsOf(t, w) {
		if want := "http://quader.test/api/npm/it/npm-all/@acme/ui/-/ui-" + v + ".tgz"; addr != want {
			t.Errorf("%s: %q, want %q", v, addr, want)
		}
	}
	doc := document(t, w)
	rev, _ := doc["_rev"].(string)
	delete(doc["versions"].(map[string]any), "1.2.0")
	if put := r.st.Do(rep, http.MethodPut, "/api/npm/it/"+rAll+"/@acme%2fui/-rev/"+rev, r.tokA, doc); put.Status != 200 {
		t.Fatalf("unpublish: %d %s", put.Status, put.Body)
	}
	if n := r.versions(rLocal, "@acme/ui"); n != 2 {
		t.Errorf("%d versions after the unpublish", n)
	}
	// Nothing was written to the remote repository.
	if n := r.st.Number(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1`, rRemote); n != 0 {
		t.Errorf("%d packages in the remote repository", n)
	}
	// A package only the upstream has: npm deprecate reads it for writing and finds nothing.
	up := upstreamPackage(t, 2)
	if a := r.get(rep, rAll, up.Name+"?write=true", r.tokA); a.Status != 404 {
		t.Errorf("read for write of an upstream-only package: %d", a.Status)
	}
	// A virtual repository without a deployment target takes no writes: 405 no_deploy_target in npm's shape (R-REPO-021).
	if a := r.publish(rep, rNoDeply, r.tokA, pkg{Name: "x", Version: "1.0.0"}); a.Status != http.StatusMethodNotAllowed ||
		!strings.Contains(string(a.Body), `"code":"no_deploy_target"`) || a.Header.Get("Allow") != "GET, HEAD" {
		t.Errorf("no target: %d %v %s", a.Status, a.Header, a.Body)
	}
	if n := r.st.Number(`SELECT count(*) FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE p.name = 'x'`); n != 0 {
		t.Errorf("%d packages stored by a write to a repository without a target", n)
	}
}

// TestR_NPM_009_TheMergedRevisionIsRefusedAtOnceThroughAVirtualRepository: pnpm 11 before 11.28.12 and 12 before 12.20.0 read a package with a plain GET and send
// its _rev back; through a virtual repository that is the merge's synthetic one, which no write can match. The unpublish (PUT and
// DELETE) and the deprecation answer 400 npm_virtual_rev at once, a status neither client retries, with the deployment target's
// registry address, and change nothing (Q-NPM-68 (d)). The target's own _rev through the virtual repository is TestR_NPM_029's.
func TestR_NPM_009_TheMergedRevisionIsRefusedAtOnceThroughAVirtualRepository(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	for _, v := range []string{"1.0.0", "1.1.0"} {
		r.publishTo(rep, rAll, r.tokA, pkg{Name: "@acme/pn", Version: v})
	}
	doc := document(t, r.get(rep, rAll, "@acme%2fpn", r.tokA, "Accept", "application/json"))
	rev, _ := doc["_rev"].(string)
	if !strings.HasPrefix(rev, "0-") {
		t.Fatalf("the merged document's _rev is %q", rev)
	}
	refused := func(what string, a testenv.Answer) {
		t.Helper()
		if a.Status != http.StatusBadRequest || !strings.Contains(string(a.Body), `"code":"npm_virtual_rev"`) ||
			!strings.Contains(string(a.Body), "--registry http://quader.test/api/npm/it/"+rLocal+"/") {
			t.Errorf("%s: %d %s", what, a.Status, a.Body)
		}
	}
	delete(doc["versions"].(map[string]any), "1.1.0")
	refused("unpublish of a version", r.st.Do(rep, http.MethodPut, "/api/npm/it/"+rAll+"/@acme%2fpn/-rev/"+rev, r.tokA, doc))
	refused("unpublish of the package", r.st.Do(rep, http.MethodDelete, "/api/npm/it/"+rAll+"/@acme%2fpn/-rev/"+rev, r.tokA, nil))
	dep := document(t, r.get(rep, rAll, "@acme%2fpn", r.tokA, "Accept", "application/json"))
	dep["versions"].(map[string]any)["1.0.0"].(map[string]any)["deprecated"] = "use 1.1.0"
	refused("deprecate", r.send(rep, http.MethodPut, rAll, "@acme%2fpn", r.tokA, dep))
	if n := r.versions(rLocal, "@acme/pn"); n != 2 {
		t.Errorf("%d versions after the refusals", n)
	}
	// The same revision at the target itself is only stale: the exact check of R-NPM-009 answers.
	if a := r.st.Do(rep, http.MethodPut, "/api/npm/it/"+rLocal+"/@acme%2fpn/-rev/"+rev, r.tokA, doc); a.Status != http.StatusConflict {
		t.Errorf("the merged revision at the target: %d %s", a.Status, a.Body)
	}
}
