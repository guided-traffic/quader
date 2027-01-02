//go:build integration

package debvirtual

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-DEB-025, Q-REPO-494: a virtual repository keeps listing a package file its remote member cached after the member's upstream dropped
// the package: the next generation of its signed index carries the upstream's paragraph unchanged, the Release and by-hash name the new
// index, and the file is served from the cache without asking the upstream. A dropped package the member did not cache leaves the index,
// and the held paragraph leaves it once the cache loses the file. The names of both files the member holds are refused to a first upload,
// whichever suite listed the file when it was cached. Data: the stub's archive, a few kilobytes; three builds.
func TestR_DEB_025_AVirtualRepositoryKeepsListingWhatItsRemoteMemberHoldsAfterTheUpstreamDroppedIt(t *testing.T) {
	e := newEnv(t, options{remoteTTL: 1, mergeTTL: 1})
	testenv.WaitFor(t, "the virtual index to list quader-hello and quader-tools", hung, func() bool {
		if s, ok := e.suite(rNoDeploy, "stable"); !ok || s.Generation == 0 {
			return false
		}
		list := e.packages(rNoDeploy, "stable", e.admin)
		_, hello := find(list, "quader-hello", "1.0-1")
		_, tools := find(list, "quader-tools", "")
		return hello && tools
	})
	before, _ := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello", "1.0-1")
	if a := e.get(rNoDeploy, before.Value("Filename"), e.alice); a.Status != 200 {
		t.Fatalf("the first read of %s, which caches it: %d %s", before.Value("Filename"), a.Status, a.Body)
	}
	e.cachedInAnotherSuite("quader-hello-doc")
	for _, name := range []string{"quader-hello", "quader-hello-doc", "quader-tools"} {
		if _, err := e.stub.DropPackage(debstub.SuiteStable, name); err != nil {
			t.Fatal(err)
		}
	}
	e.withoutTools()

	t.Run("the held paragraph is the upstream's and the signed index names it", func(t *testing.T) {
		e := e.at(t)
		gz := e.get(rNoDeploy, "dists/stable/main/binary-amd64/Packages.gz", e.admin)
		after, ok := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello", "1.0-1")
		if !ok {
			t.Fatal("quader-hello 1.0-1, which the remote member holds, left the virtual index when the upstream dropped it")
		}
		if after.String() != before.String() {
			t.Errorf("the held paragraph changed:\n%s\nwant\n%s", after.String(), before.String())
		}
		sum := sha256.Sum256(gz.Body)
		if !strings.Contains(e.verifies(rNoDeploy, "stable").Value("SHA256"), hex.EncodeToString(sum[:])+" ") {
			t.Error("the signed Release does not name the SHA-256 of the Packages.gz that holds the paragraph")
		}
		if a := e.get(rNoDeploy, "dists/stable/main/binary-amd64/by-hash/SHA256/"+hex.EncodeToString(sum[:]), e.admin); a.Status != 200 || string(a.Body) != string(gz.Body) {
			t.Errorf("by-hash of the new Packages.gz: %d", a.Status)
		}
	})
	t.Run("R-DEB-023 a first upload of the held name to a local member is refused", func(t *testing.T) {
		e := e.at(t)
		var last testenv.Answer
		testenv.WaitFor(t, "the shadowing check to answer", hung, func() bool {
			last = e.upload(rLocal, e.alice, "quader-hello", "9.9-1", "stable")
			return codeOf(last) != "shadow_check_unavailable"
		})
		if last.Status != 403 || codeOf(last) != "shadows_remote_package" {
			t.Errorf("an upload of a name the remote member holds and its upstream dropped = %d %s", last.Status, last.Body)
		}
		// A file of a name that was recorded for another suite alone counts where the virtual repository keeps listing it (Q-DEB-105270).
		if _, ok := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello-doc", ""); !ok {
			t.Error("quader-hello-doc, which the remote member holds, left the virtual index when the upstream dropped it")
		}
		if a := e.upload(rLocal, e.alice, "quader-hello-doc", "9.9-1", "stable"); a.Status != 403 || codeOf(a) != "shadows_remote_package" {
			t.Errorf("an upload of a name the virtual repository lists and another suite is recorded for = %d %s", a.Status, a.Body)
		}
		if a := e.upload(rLocal, e.alice, "quader-tools", "9.9-1", "stable"); a.Status != 201 {
			t.Errorf("an upload of a name the upstream dropped and the remote member never held = %d %s", a.Status, a.Body)
		}
	})
	t.Run("the held file is served from the cache", func(t *testing.T) {
		e := e.at(t)
		e.stub.Reset()
		a := e.get(rNoDeploy, before.Value("Filename"), e.alice)
		sum := sha256.Sum256(a.Body)
		if a.Status != 200 || hex.EncodeToString(sum[:]) != before.Value("SHA256") {
			t.Errorf("%s: %d, SHA-256 %x, want 200 with %s", before.Value("Filename"), a.Status, sum, before.Value("SHA256"))
		}
		if n := e.stub.Counts().OfKind(debstub.ClassPool, ""); n != 0 {
			t.Errorf("the read of the held file reached the upstream %d times", n)
		}
	})
	t.Run("a held paragraph leaves the index with its file", func(t *testing.T) {
		e := e.at(t)
		file := strings.TrimPrefix(before.Value("Filename"), e.below(rRemote))
		// The file leaves the cache as an eviction takes it (R-REPO-032).
		e.st.Exec(`UPDATE items i SET trashed_at = now() FROM repositories r WHERE r.id = i.repo_id AND r.key = $1 AND i.path = $2`, rRemote, file)
		e.rebuild(rNoDeploy)
		testenv.WaitFor(t, "the virtual index without the paragraph whose file is gone", hung, func() bool {
			_, found := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello", "1.0-1")
			return !found
		})
	})
}

// cachedInAnotherSuite caches the file of a package of stable and leaves the record of a file that only the codename's suite listed then.
func (e *venv) cachedInAnotherSuite(name string) {
	e.t.Helper()
	p, _ := find(e.packages(rNoDeploy, "stable", e.admin), name, "")
	if a := e.get(rNoDeploy, p.Value("Filename"), e.alice); a.Status != 200 {
		e.t.Fatalf("the first read of %s: %d %s", p.Value("Filename"), a.Status, a.Body)
	}
	testenv.WaitFor(e.t, "the record of "+name, hung, func() bool {
		return e.st.Number(`WITH moved AS (UPDATE deb_remote_coordinates c SET suite = $1
			  FROM items i JOIN repositories r ON r.id = i.repo_id
			 WHERE i.id = c.item_id AND r.key = $2 AND i.path = $3 AND c.suite = 'stable' RETURNING 1)
			SELECT count(*) FROM moved`, debstub.CodenameStable, rRemote, strings.TrimPrefix(p.Value("Filename"), e.below(rRemote))) == 1
	})
}

// withoutTools builds the virtual repository of the remote member alone until its index lacks quader-tools, which the upstream dropped
// last: the remote member then holds the release that lacks both packages. The names it answers a first upload with are those of its
// parsed rows, which a job of their own renews after the build (R-DEB-023): it waits for them too.
func (e *venv) withoutTools() {
	e.t.Helper()
	e.rebuild(rNoDeploy)
	testenv.WaitFor(e.t, "the virtual index without quader-tools", hung, func() bool {
		_, tools := find(e.packages(rNoDeploy, "stable", e.admin), "quader-tools", "")
		return !tools
	})
	testenv.WaitFor(e.t, "the remote member's rows without quader-tools", hung, func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_remote_entries n
			  JOIN deb_remote_indexes x ON x.repo_id = n.repo_id AND x.dir = n.dir AND x.path = n.index_path AND x.generation = n.generation
			  JOIN repositories r ON r.id = n.repo_id
			 WHERE r.key = $1 AND n.dir = 'dists/stable' AND n.package = 'quader-tools'`, rRemote) == 0
	})
}

// R-DEB-025, Q-DEB-13: a virtual repository created after the upstream dropped a package its remote member cached lists the package:
// no generation of its own listed it, so the paragraph comes from the suite and component the member recorded when it cached the file,
// with the digests of the stored file, and the file is served through the new repository. A dropped package the member never cached
// stays out. Data: the stub's archive, a few kilobytes; one build of the new repository.
func TestR_DEB_025_AVirtualRepositoryCreatedAfterTheUpstreamDroppedAPackageListsWhatItsRemoteMemberHolds(t *testing.T) {
	e := newEnv(t, options{remoteTTL: 1, mergeTTL: 1})
	testenv.WaitFor(t, "the virtual index to list quader-hello", hung, func() bool {
		if s, ok := e.suite(rNoDeploy, "stable"); !ok || s.Generation == 0 {
			return false
		}
		_, ok := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello", "1.0-1")
		return ok
	})
	before, _ := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello", "1.0-1")
	if a := e.get(rNoDeploy, before.Value("Filename"), e.alice); a.Status != 200 {
		t.Fatalf("the read of %s, which caches it: %d %s", before.Value("Filename"), a.Status, a.Body)
	}
	// The fill records the suite and component when the member's index is parsed already, the parse when it ends after the fill; the
	// paragraph of a cached file is its row, which the description job writes seconds after the fill (R-DEB-037).
	testenv.WaitFor(t, "the cached file's suite and component and its row", hung, func() bool {
		return e.st.Number(`SELECT count(*) FROM deb_remote_coordinates c JOIN repositories r ON r.id = c.repo_id
		                    WHERE r.key = $1 AND c.suite = 'stable' AND c.component = 'main'`, rRemote) == 1 &&
			e.st.Number(`SELECT count(*) FROM deb_binaries b JOIN repositories r ON r.id = b.repo_id
		                    WHERE r.key = $1 AND b.package = 'quader-hello'`, rRemote) == 1
	})
	for _, name := range []string{"quader-hello", "quader-tools"} {
		if _, err := e.stub.DropPackage(debstub.SuiteStable, name); err != nil {
			t.Fatal(err)
		}
	}
	// The first generation of the new repository merges the release its member holds, so that is the new one before it is created.
	e.withoutTools()
	const late = "apt-late"
	if a := e.st.Do(e.r, "POST", "/api/v1/projects/"+project+"/repositories", e.admin, map[string]any{
		"key": late, "class": "virtual", "format": "deb",
		"deb":     map[string]any{"suites": []string{"stable"}, "components": []string{"main"}, "architectures": []string{"amd64"}},
		"virtual": map[string]any{"members": []string{rRemote}},
	}); a.Status != 201 {
		t.Fatalf("create %s: %d %s", late, a.Status, a.Body)
	}
	testenv.WaitFor(t, "the new virtual repository's first generation", hung, func() bool {
		e.enqueueDue()
		s, ok := e.suite(late, "stable")
		return ok && s.Generation > 0
	})
	list := e.packages(late, "stable", e.admin)
	if _, tools := find(list, "quader-tools", ""); tools {
		t.Error("quader-tools, which the upstream dropped and the member never cached, is listed")
	}
	got, ok := find(list, "quader-hello", "1.0-1")
	if !ok {
		t.Fatalf("quader-hello 1.0-1, which the remote member holds, is not listed by a virtual repository created after the upstream dropped it; the builds:\n%s", e.builds(late))
	}
	for _, field := range []string{"Filename", "Size", "SHA256"} {
		if got.Value(field) != before.Value(field) {
			t.Errorf("%s = %q, want %q, the upstream's", field, got.Value(field), before.Value(field))
		}
	}
	e.verifies(late, "stable")
	// Q-DEB-148: every virtual repository with a remote member has the cached-only index, here with cacheFillAction read and no
	// endpoint that fills no cache.
	if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
	                      WHERE r.key = $1 AND i.path = 'dists/stable/_cached/InRelease' AND i.trashed_at IS NULL`, late); n != 1 {
		t.Errorf("%s has %d cached-only InRelease, want 1", late, n)
	}
	a := e.get(late, got.Value("Filename"), e.admin)
	if sum := sha256.Sum256(a.Body); a.Status != 200 || hex.EncodeToString(sum[:]) != before.Value("SHA256") {
		t.Errorf("%s through %s: %d, SHA-256 %x, want 200 with %s", got.Value("Filename"), late, a.Status, sum, before.Value("SHA256"))
	}
}
