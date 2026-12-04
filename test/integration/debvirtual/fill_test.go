//go:build integration

package debvirtual

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-DEB-027, R-AUTHZ-008, Q-DEB-148: with cacheFillAction deploy on the remote member, a reader (who holds read only) reads the virtual
// repository's cached-only index: signed with the repository's key, it lists the local member's package and none of the remote member's
// files it has not stored, so the reader is shown no file it gets a 404 for. An administrator, who may fill, reads the index of every member
// and stores a file; at the next check the reader's index lists it and the reader downloads it. Data: the stub's archive, a few kilobytes.
func TestR_DEB_027_AReaderWhoMayNotFillReadsTheCachedOnlyIndexAndGetsEveryFileItLists(t *testing.T) {
	e := newEnv(t, options{fillAction: "deploy", mergeTTL: 1})
	e.ready("local-tool")
	hello, ok := find(e.packages(rApt, "stable", e.admin), "quader-hello", "")
	if !ok {
		t.Fatal("the index of an administrator, who may fill, does not list the remote member's quader-hello")
	}
	path := hello.Value("Filename")

	reader := e.packages(rApt, "stable", e.alice)
	if _, found := find(reader, "quader-hello", ""); found {
		t.Error("the reader's index lists a file of the remote member that it has not stored")
	}
	if _, found := find(reader, "local-tool", "1.0-1"); !found {
		t.Error("the reader's index does not list the local member's package")
	}
	gz := e.get(rApt, "dists/stable/main/binary-amd64/Packages.gz", e.alice)
	sum := sha256.Sum256(gz.Body)
	if !strings.Contains(e.verifiesAs(rApt, "stable", e.alice).Value("SHA256"), hex.EncodeToString(sum[:])+" ") {
		t.Error("the reader's signed Release does not name the SHA-256 of the Packages.gz the reader got")
	}
	if a := e.get(rApt, "dists/stable/main/binary-amd64/by-hash/SHA256/"+hex.EncodeToString(sum[:]), e.alice); a.Status != 200 || string(a.Body) != string(gz.Body) {
		t.Errorf("by-hash of the reader's Packages.gz: %d", a.Status)
	}
	if a := e.get(rApt, "dists/stable/_cached/InRelease", e.admin); a.Status != 404 {
		t.Errorf("a client addresses the cached-only index by its own path: %d", a.Status)
	}
	if a := e.get(rApt, path, e.alice); a.Status != 404 {
		t.Errorf("a reader, file not stored: %d", a.Status)
	}

	if a := e.get(rApt, path, e.admin); a.Status != 200 {
		t.Fatalf("an administrator fills the cache: %d %s", a.Status, a.Body)
	}
	if a := e.get(rApt, path, e.alice); a.Status != 200 {
		t.Errorf("a reader, file stored: %d", a.Status)
	}
	before := mustSuite(t, e, rApt)
	e.rebuild()
	testenv.WaitFor(t, "the reader's index to list the stored file", 90*time.Second, func() bool {
		if s, ok := e.suite(rApt, "stable"); !ok || s.Generation <= before.Generation {
			return false
		}
		p, found := find(e.packages(rApt, "stable", e.alice), "quader-hello", hello.Value("Version"))
		return found && p.Value("Filename") == path
	})
}

// R-DEB-025, R-DEB-026, Q-DEB-148: the cache state of a remote member, an input of every suite it takes part in, counts the package files
// it holds, which are what the cached-only index lists. An index the build reads by hash is stored in the member's cache too; were it
// counted, the build would record the state before its own read, and the next check, with nothing changed, would publish a new
// generation: in the bound of R-DEB-026, a generation built before an upload's that does not list it. A package file that enters the cache
// changes the state. Data: the stub's archive, a few kilobytes; two builds.
func TestR_DEB_025_AnIndexTheBuildReadsLeavesTheCacheStateOfTheRemoteMember(t *testing.T) {
	e := newEnv(t, options{remoteTTL: 1, mergeTTL: 1})
	e.ready("local-tool")
	member := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, rRemote)
	state := func() string {
		t.Helper()
		s, err := e.r.App.DebIndexer().Store.CacheState(context.Background(), member)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	byHash := func() int64 {
		t.Helper()
		return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
			WHERE r.key = $1 AND i.kind = 'file' AND i.trashed_at IS NULL AND i.path LIKE 'dists/%/by-hash/%'`, rRemote)
	}
	before, indexes := state(), byHash()

	// The upstream publishes a release with one more package: the build that merges it reads the new index by hash into the cache.
	if _, err := e.stub.NewGeneration(debstub.SuiteStable); err != nil {
		t.Fatal(err)
	}
	e.rebuild()
	testenv.WaitFor(t, "the virtual index to list the upstream's new package", 90*time.Second, func() bool {
		_, found := find(e.packages(rApt, "stable", e.admin), "quader-zz-g001", "1.0-1")
		return found
	})
	if n := byHash(); n <= indexes {
		t.Fatalf("the remote member's cache holds %d indexes by hash, as before the new release: the build read no new index", n)
	}
	if after := state(); after != before {
		t.Errorf("the index the build read changed the cache state of the remote member: %s -> %s", before, after)
	}

	hello, ok := find(e.packages(rApt, "stable", e.admin), "quader-hello", "")
	if !ok {
		t.Fatal("the virtual index does not list the remote member's quader-hello")
	}
	if a := e.get(rApt, hello.Value("Filename"), e.admin); a.Status != 200 {
		t.Fatalf("an administrator fills the cache: %d %s", a.Status, a.Body)
	}
	if after := state(); after == before {
		t.Errorf("a package file entered the cache and the cache state stayed %s", after)
	}
}
