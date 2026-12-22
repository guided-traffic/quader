//go:build integration

package querybudget

import (
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/debstub/debgen"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// debLocal is the local Debian repository of the download budget (R-ARCH-027, R-DEB-035): a replica of the role all, whose job builds
// the suite's indexes after deb.index_delay, and the repository's protocol base.
type debLocal struct {
	r    *testenv.Replica
	base string
}

// uploadDeb starts the replica of the role all in the area's installation, gives the repository its signing key and uploads one package
// to the suite stable. The build of the suite's indexes runs while the caller fills and counts the other formats; debRoutes waits for
// what is left of it. The replica runs its scheduler's first tick (the weekly orphan sweep among the tasks) beside the downloads; its
// statements carry no request ID and count nowhere (perRequestAs).
func uploadDeb(t *testing.T, e *env) debLocal {
	t.Helper()
	r := e.start(t, testenv.ReplicaOptions{Name: "deb-all", Role: "all", Env: []string{"QUADER_DEB_INDEX_DELAY=1s"}})
	keys := "/api/v1/projects/it/repositories/" + rDeb + "/signing-keys"
	if a := e.st.Do(r, "POST", keys, e.tokAdmin, map[string]any{"generate": true}); a.Status/100 != 2 {
		t.Fatalf("first key: %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(r, "POST", keys+"/promote", e.tokAdmin, nil); a.Status/100 != 2 {
		t.Fatalf("promote: %d %s", a.Status, a.Body)
	}
	d, err := debgen.Build(debgen.Hello("budget", "1.0-1", "amd64"))
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/deb/it/" + rDeb + "/"
	up := e.st.Do(r, "PUT", base+"upload/budget_1.0-1_amd64.deb?distribution=stable", e.tokAdmin, d.Bytes, "Content-Type", "application/vnd.debian.binary-package")
	if up.Status != 201 {
		t.Fatalf("upload: %d %s", up.Status, up.Body)
	}
	return debLocal{r: r, base: base}
}

// debRoutes waits for the suite's published index and returns the Debian routes that serve a stored file: a package file, InRelease,
// a plain index path (a generated item) and a by-hash path. The item lookup of an index file carries whether the suite's
// files are withheld (the serve-facts kind index_unit), so each costs one statement.
func (d debLocal) debRoutes(t *testing.T, e *env) []budgetRoute {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for e.st.Do(d.r, "GET", d.base+"dists/stable/InRelease", e.tokReader, nil).Status != 200 {
		if time.Now().After(deadline) {
			t.Fatal("the index was not published")
		}
		time.Sleep(300 * time.Millisecond)
	}
	var byHash string
	for _, l := range strings.Split(string(e.st.Do(d.r, "GET", d.base+"dists/stable/Release", e.tokReader, nil).Body), "\n") {
		if f := strings.Fields(l); len(f) == 3 && f[2] == "main/binary-amd64/Packages.gz" {
			byHash = d.base + "dists/stable/main/binary-amd64/by-hash/SHA256/" + f[0]
		}
	}
	if byHash == "" {
		t.Fatal("the Release lists no Packages.gz")
	}
	return []budgetRoute{
		{"a package file of a local Debian repository", d.base + "pool/b/budget/budget_1.0-1_amd64.deb", 1, d.r},
		{"InRelease of a local Debian repository", d.base + "dists/stable/InRelease", 1, d.r},
		{"Packages.gz at its plain path", d.base + "dists/stable/main/binary-amd64/Packages.gz", 1, d.r},
		{"Packages.gz by its hash", byHash, 1, d.r},
	}
}
