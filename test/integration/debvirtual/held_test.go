//go:build integration

package debvirtual

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// R-DEB-025, Q-REPO-494: a virtual repository keeps listing a package file its remote member cached after the member's upstream dropped
// the package: the next generation of its signed index carries the upstream's paragraph unchanged, the Release and by-hash name the new
// index, and the file is served from the cache without asking the upstream. A dropped package the member did not cache leaves the index,
// and the held paragraph leaves it once the cache loses the file. Data: the stub's archive, a few kilobytes; three builds.
func TestR_DEB_025_AVirtualRepositoryKeepsListingWhatItsRemoteMemberHoldsAfterTheUpstreamDroppedIt(t *testing.T) {
	e := newEnv(t, options{remoteTTL: 1, mergeTTL: 1})
	testenv.WaitFor(t, "the virtual index to list quader-hello and quader-tools", 90*time.Second, func() bool {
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
	for _, name := range []string{"quader-hello", "quader-tools"} {
		if _, err := e.stub.DropPackage(debstub.SuiteStable, name); err != nil {
			t.Fatal(err)
		}
	}
	first := mustSuite(t, e, rNoDeploy)
	e.rebuild()
	testenv.WaitFor(t, "the virtual index without quader-tools", 90*time.Second, func() bool {
		if s, ok := e.suite(rNoDeploy, "stable"); !ok || s.Generation <= first.Generation {
			return false
		}
		_, tools := find(e.packages(rNoDeploy, "stable", e.admin), "quader-tools", "")
		return !tools
	})

	t.Run("the held paragraph is the upstream's and the signed index names it", func(t *testing.T) {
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
	t.Run("the held file is served from the cache", func(t *testing.T) {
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
		held := mustSuite(t, e, rNoDeploy)
		file := strings.TrimPrefix(before.Value("Filename"), "members/"+rRemote+"/")
		// The file leaves the cache as an eviction takes it (R-REPO-032).
		e.st.Exec(`UPDATE items i SET trashed_at = now() FROM repositories r WHERE r.id = i.repo_id AND r.key = $1 AND i.path = $2`, rRemote, file)
		e.rebuild()
		testenv.WaitFor(t, "the virtual index without the paragraph whose file is gone", 90*time.Second, func() bool {
			if s, ok := e.suite(rNoDeploy, "stable"); !ok || s.Generation <= held.Generation {
				return false
			}
			_, found := find(e.packages(rNoDeploy, "stable", e.admin), "quader-hello", "1.0-1")
			return !found
		})
	})
}
