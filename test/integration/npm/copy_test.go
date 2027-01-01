//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// copyResult is the answer of a copy (R-STOR-019).
type copyResult struct {
	Files, Unchanged int
	Messages         []struct{ Level, Path, Code, Text string }
	// Versions is the report by version of R-UI-013's dialog.
	Versions []struct {
		Package, Version, Outcome string
		Notes                     []items.CopyNote
	}
}

// copyVersion copies a version through the version route of R-STOR-119.
func (r *renv) copyVersion(rep *testenv.Replica, token, from, name, version, to string, dryRun bool) (testenv.Answer, copyResult) {
	r.t.Helper()
	path := "/api/v1/projects/it/repositories/" + from + "/packages/" + escapeName(name) + "/versions/" + version + "/copy"
	a := r.st.Do(rep, http.MethodPost, path, token, map[string]any{"target": "it/" + to, "dryRun": dryRun})
	var res copyResult
	if a.Status == 200 {
		if err := json.Unmarshal(a.Body, &res); err != nil {
			r.t.Fatalf("%s: %v", a.Body, err)
		}
	}
	return a, res
}

// errorCodes are the codes of a copy's error messages.
func errorCodes(res copyResult) []string {
	var out []string
	for _, m := range res.Messages {
		if m.Level == "error" {
			out = append(out, m.Code)
		}
	}
	return out
}

// TestR_STOR_119_ANpmVersionIsCopiedDecidedAsAPublish: the version route copies @acme/ui@1.4.0 into another local repository, whose
// package document lists it and serves the same tarball, owned by the caller as a first publish makes it; a path copy into a target
// path of its own answers 422 target_path_fixed; and the shadowing check of R-REPO-048 refuses a deploy holder's copy of a name the
// upstream serves into a repository a virtual repository exposes with that upstream, also in a dry run, and lets a holder of manage
// copy it with repository.remote_package_shadowed recorded (R-STOR-019, R-NPM-008). One replica, three tarballs of a few hundred
// bytes, about 1 s past the stack.
func TestR_STOR_119_ANpmVersionIsCopiedDecidedAsAPublish(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	ui := pkg{Name: "@acme/ui", Version: "1.4.0"}
	r.publishTo(rep, rLocal, r.tokA, ui)

	a, res := r.copyVersion(rep, r.tokA, rLocal, ui.Name, ui.Version, rLocal2, false)
	if a.Status != 200 || res.Files != 1 || len(errorCodes(res)) != 0 {
		t.Fatalf("the version route: %d %s", a.Status, a.Body)
	}
	if v := res.Versions; len(v) != 1 || v[0].Package != ui.Name || v[0].Version != ui.Version || v[0].Outcome != "done" {
		t.Errorf("the report by version (R-UI-013): %+v", v)
	}
	doc := r.view(rep, rLocal2, ui.Name, r.tokA)
	if vs := versionsOf(t, doc); doc.Status != 200 || len(vs) != 1 || vs[0] != ui.Version {
		t.Fatalf("the target's document: %d %s", doc.Status, doc.Body)
	}
	if tags := tagsOf(t, doc); tags["latest"] != ui.Version {
		t.Errorf("the target's latest: %v", tags)
	}
	got := r.install(rep, tarballsOf(t, doc)[ui.Version], r.tokA)
	if want, _ := digests(tarballOf(t, ui)); got.Status != 200 || integrityOf(got.Body) != want {
		t.Errorf("the target's tarball: %d, integrity %s, want %s", got.Status, integrityOf(got.Body), want)
	}
	if o := r.owners(rLocal2, ui.Name); o != "alice" {
		t.Errorf("the copy's first version is owned by %q, want the caller", o)
	}
	if n := r.events("npm.publish", ui.Name, "copied"); n != 1 {
		t.Errorf("%d npm.publish events with the reason copied", n)
	}
	// The same copy again changes nothing; bob, who owns nothing of @acme/ui there, may not add a version to alice's package.
	if _, again := r.copyVersion(rep, r.tokA, rLocal, ui.Name, ui.Version, rLocal2, false); again.Unchanged != 1 || len(errorCodes(again)) != 0 ||
		len(again.Versions) != 1 || again.Versions[0].Outcome != "unchanged" {
		t.Errorf("the same copy again: %+v", again)
	}
	next := pkg{Name: ui.Name, Version: "1.5.0"}
	r.publishTo(rep, rLocal, r.tokA, next)
	if _, owned := r.copyVersion(rep, r.tokB, rLocal, next.Name, next.Version, rLocal2, false); len(errorCodes(owned)) != 1 || errorCodes(owned)[0] != "package_owned_by_other_owner" {
		t.Errorf("another owner's package: %+v", owned)
	}

	fixed := r.st.Do(rep, http.MethodPost, "/api/v1/content/copy", r.tokA, map[string]any{
		"source": map[string]string{"repository": "it/" + rLocal, "path": "@acme/ui/-/ui-1.4.0.tgz"},
		"target": map[string]string{"repository": "it/" + rLocal3, "path": "other/ui-1.4.0.tgz"},
	})
	if fixed.Status != 422 || !contains(string(fixed.Body), "target_path_fixed") || r.versions(rLocal3, ui.Name) != 0 {
		t.Errorf("another target path: %d %s", fixed.Status, fixed.Body)
	}

	// npm-local3 is a sandbox: the virtual repositories that contain it have no remote member, so its first publish shadows nothing.
	if err := r.stub.Publish("acme-internal", "99.0.0", nil); err != nil {
		t.Fatal(err)
	}
	internal := pkg{Name: "acme-internal", Version: "1.0.0"}
	r.publishTo(rep, rLocal3, r.tokA, internal)
	for _, dry := range []bool{true, false} {
		if _, refused := r.copyVersion(rep, r.tokA, rLocal3, internal.Name, internal.Version, rClaims, dry); len(errorCodes(refused)) != 1 || errorCodes(refused)[0] != "shadows_remote_package" ||
			len(refused.Versions) != 1 || refused.Versions[0].Outcome != "refused" {
			t.Errorf("a deploy holder's copy (dry run %v): %+v", dry, refused)
		}
	}
	if n := r.versions(rClaims, internal.Name); n != 0 {
		t.Errorf("%d versions stored by a refused copy", n)
	}
	if _, managed := r.copyVersion(rep, r.tokL, rLocal3, internal.Name, internal.Version, rClaims, false); managed.Files != 1 || len(errorCodes(managed)) != 0 {
		t.Fatalf("a manage holder's copy: %+v", managed)
	}
	if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND repository = $1 AND path = $2`, "it/"+rClaims, internal.Name); n != 1 {
		t.Errorf("%d repository.remote_package_shadowed events", n)
	}
	if n := r.versions(rClaims, internal.Name); n != 1 {
		t.Errorf("%d versions after the manage holder's copy", n)
	}
	// A version published here is the repository's own, so its copy claims the name as a publish does.
	if n := r.claims(rClaims, internal.Name); n != 1 {
		t.Errorf("%d claims of the copied name of an own package, want 1", n)
	}

	// A version the remote fetched is the upstream's: its copy claims nothing, and the virtual repository over both still answers the
	// name's other version from the remote.
	t.Run("R_REPO_023 a copy of a fetched version claims no name", func(t *testing.T) {
		r := r.at(t)
		const name = "acme-fetched"
		r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
		r.copiedBeside(rep, name, "1.0.0", "2.0.0")
		if n := r.claims(rClaims, name); n != 0 {
			t.Errorf("%d claims of a fetched version's name", n)
		}
		if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'npm.publish' AND repository = $1 AND path = $2 AND details->>'claim' = 'fetched'`,
			"it/"+rClaims, name); n != 1 {
			t.Errorf("%d npm.publish events that say why nothing was claimed", n)
		}
		doc := r.view(rep, rClaimed, name, r.tokL)
		if vs := versionsOf(t, doc); doc.Status != http.StatusOK || len(vs) != 2 {
			t.Fatalf("the virtual repository's document after the copy: %d %v", doc.Status, vs)
		}
		for v, address := range tarballsOf(t, doc) {
			if tgz := r.install(rep, address, r.tokL); tgz.Status != http.StatusOK {
				t.Errorf("%s %s through the virtual repository: %d %.300s", name, v, tgz.Status, tgz.Body)
			}
		}
	})
}

// copiedBeside leaves npm-claims, a local repository at its default that claims names, with a version of a package as its only one that
// npm-remote, its neighbour in npm-claimed-all, fetched from the upstream and the manage holder copied; the upstream serves the package
// with the copied version and the others. A worker of the caller's describes the fetched tarball, which a copy waits for.
func (r *renv) copiedBeside(rep *testenv.Replica, name, copied string, others ...string) {
	r.t.Helper()
	r.copiedInto(rep, rClaims, name, copied, others...)
}

// copiedInto is copiedBeside for another local repository beside npm-remote.
func (r *renv) copiedInto(rep *testenv.Replica, to, name, copied string, others ...string) {
	r.t.Helper()
	for _, v := range append([]string{copied}, others...) {
		if err := r.stub.Publish(name, v, nil); err != nil {
			r.t.Fatal(err)
		}
	}
	r.copyFetched(rep, r.tokL, name, copied, to)
	if n := r.versions(to, name); n != 1 {
		r.t.Fatalf("%s holds %d versions of %s after the copy", to, n, name)
	}
}

// copyFetched fetches a version through npm-remote and copies it into a local repository as the token's holder.
func (r *renv) copyFetched(rep *testenv.Replica, token, name, version, to string) {
	r.t.Helper()
	doc := r.view(rep, rRemote, name, token)
	if tgz := r.install(rep, tarballsOf(r.t, doc)[version], token); tgz.Status != http.StatusOK {
		r.t.Fatalf("the fill of %s %s: %d %.300s", name, version, tgz.Status, tgz.Body)
	}
	testenv.WaitFor(r.t, "the copy of a tarball the worker read", 30*time.Second, func() bool {
		a, res := r.copyVersion(rep, token, rRemote, name, version, to, false)
		if codes := errorCodes(res); a.Status != http.StatusOK || len(codes) != 0 && codes[0] != "not_described_yet" {
			r.t.Fatalf("the copy of %s %s: %d %s", name, version, a.Status, a.Body)
		}
		return res.Files == 1
	})
}

// claims counts the claims of a repository with a pattern.
func (r *renv) claims(repo, pattern string) int64 {
	r.t.Helper()
	return r.st.Number(`SELECT count(*) FROM namespace_claims c JOIN repositories r ON r.id = c.repo_id WHERE r.key = $1 AND c.pattern = $2`, repo, pattern)
}

// TestR_STOR_019_ATarballTheRemoteCouldNotReadIsNotCopied: a remote serves a tarball the reader of a publish refuses, here by the
// installation's bound of one entry, the job npm-remote-describe marks it beside the version's row, and a copy into a local repository, a
// dry run too, is refused with upload_would_be_refused and the publish's reason and stores nothing (Q-STOR-8750); the version's API answer
// names the code at the file, files[].unread, as long as the mark stands (Q-STOR-2210). A worker with other bounds
// reads the stored tarball again when it starts: the version gets the tarball's facts, the mark and its stamp go, the upstream is not
// asked for it, and the copy stores it. One web and two worker replicas one after the other, one tarball of about 5 KB, about 4 s past the stack.
func TestR_STOR_019_ATarballTheRemoteCouldNotReadIsNotCopied(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	bounded := r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker", Env: []string{"QUADER_NPM_PUBLISH_MAX_TAR_ENTRIES=1"}})
	if err := r.stub.Publish("acme-unread", "1.0.0", nil); err != nil {
		t.Fatal(err)
	}
	doc := r.view(rep, rRemote, "acme-unread", r.tokA)
	if doc.Status != http.StatusOK {
		t.Fatalf("the package document: %d %.300s", doc.Status, doc.Body)
	}
	if tgz := r.install(rep, tarballsOf(t, doc)["1.0.0"], r.tokA); tgz.Status != http.StatusOK {
		t.Fatalf("the remote serves the tarball: %d %.300s", tgz.Status, tgz.Body)
	}
	testenv.WaitFor(t, "the mark of the cached tarball", 30*time.Second, func() bool {
		return r.st.Number(`SELECT count(*) FROM item_properties WHERE key = 'npm.unread' AND value = 'npm_too_large'`) == 1
	})
	id, _ := r.st.Do(rep, http.MethodGet, "/api/v1/packages/lookup?format=npm&name=acme-unread", r.tokA, nil).JSON(t)["id"].(string)
	said := func(when string, want any) {
		t.Helper()
		a := r.st.Do(rep, http.MethodGet, "/api/v1/packages/"+id+"/versions/1.0.0", r.tokA, nil)
		files, _ := a.JSON(t)["files"].([]any)
		if len(files) != 1 {
			t.Fatalf("%s: the version %d %s, want its one file", when, a.Status, a.Body)
		}
		if f, _ := files[0].(map[string]any); f["unread"] != want {
			t.Errorf("%s: files[0].unread is %v, want %v", when, f["unread"], want)
		}
	}
	said("the marked tarball", "npm_too_large")
	for _, dry := range []bool{true, false} {
		a, res := r.copyVersion(rep, r.tokA, rRemote, "acme-unread", "1.0.0", rLocal3, dry)
		if codes := errorCodes(res); len(codes) != 1 || codes[0] != "upload_would_be_refused" || len(res.Versions) != 1 || res.Versions[0].Outcome != "refused" ||
			!strings.HasPrefix(res.Messages[0].Text, "An upload of acme-unread/-/acme-unread-1.0.0.tgz would be refused: A limit of the publish is exceeded") {
			t.Errorf("the copy (dry run %v): %d %s", dry, a.Status, a.Body)
		}
	}
	if n := r.versions(rLocal3, "acme-unread"); n != 0 {
		t.Errorf("%d versions stored by the refused copy", n)
	}

	if by := r.st.Text(`SELECT value FROM item_properties WHERE key = 'npm.unreadBy'`); !strings.Contains(by, " ") {
		t.Errorf("the stamp %q, want the release and the limits that refused the tarball", by)
	}
	r.st.WaitJobsOfKind(t, "describe") // a run cut by the stop would go on behind npm's entry
	if err := bounded.Stop(); err != nil {
		t.Fatal(err)
	}
	fetches := func() (n int) {
		for _, q := range r.stub.Requests().Requests {
			if strings.HasSuffix(q.Path, ".tgz") {
				n++
			}
		}
		return n
	}
	asked := fetches()
	marked := r.st.CatalogueContent(t, "npm", "acme-unread")
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker-2", Role: "worker"})
	testenv.WaitFor(t, "the second read of the stored tarball", 30*time.Second, func() bool {
		return r.st.Number(`SELECT count(*) FROM item_properties WHERE key LIKE 'npm.unread%'`) == 0
	})
	if n := r.st.Number(`SELECT count(*) FROM npm_versions v JOIN package_versions pv ON pv.id = v.version_id JOIN packages p ON p.id = pv.package_id
		WHERE p.name = 'acme-unread' AND v.file_count > 1`); n != 1 {
		t.Errorf("%d rows with the tarball's facts, want 1", n)
	}
	if n := fetches(); n != asked {
		t.Errorf("the second read asked the upstream for the tarball %d times", n-asked)
	}
	said("the tarball read again", nil)
	if content := r.st.CatalogueContent(t, "npm", "acme-unread"); content == marked || marked == "" {
		t.Errorf("the catalogue's fingerprint of the package is %q with the mark and %q without it", marked, content)
	}
	if a, res := r.copyVersion(rep, r.tokA, rRemote, "acme-unread", "1.0.0", rLocal3, false); a.Status != http.StatusOK || res.Files != 1 || r.versions(rLocal3, "acme-unread") != 1 {
		t.Errorf("the copy after the second read: %d %s", a.Status, a.Body)
	}
}
