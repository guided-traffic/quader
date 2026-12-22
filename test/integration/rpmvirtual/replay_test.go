//go:build integration

package rpmvirtual

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rpmstub"
)

// Further roots of the local member: extra gains a package in the replay and loses none, quiet is in no entry of the journal. late lost a
// package just before the restore point and no build ran since; behind did too, and only the virtual repository's build is outstanding.
const (
	extra  = "el10/Extra/x86_64/os"
	quiet  = "el10/Quiet/x86_64/os"
	late   = "el10/Late/x86_64/os"
	behind = "el10/Behind/x86_64/os"
)

// TestR_RPM_012_AfterARestoreNoIndexNamesAFileThatIsNotServed: `quader admin post-restore` replays the deletion of a package, a restore
// from the trash and a package that moved from one root to another into the database of a restore point. Until a build has published the
// root a package left, its metadata answer 503 with Retry-After in the local repository and in the virtual one above it; the roots no
// package left are served; once a worker ran, both list what the source lists, and every package they list is served (Q-ARCH-1534). The
// same holds for a package deleted before the restore point whose build was still outstanding there, in the repository or only in the
// virtual one above it (Q-ARCH-1535). The restore point is a copy of the installation's database, the command the binary, the view a
// replica's on the copy. One installation, eleven packages of a few hundred bytes.
func TestR_RPM_012_AfterARestoreNoIndexNamesAFileThatIsNotServed(t *testing.T) {
	e := newEnv(t, "QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s")
	at := func(root, name string) string { return root + "/Packages/" + name + "-1.0-1.el10.x86_64.rpm" }
	put := func(root, name string) {
		t.Helper()
		p := rpmstub.Package{Name: name, Version: "1.0", Release: "1.el10", Arch: "x86_64"}
		status(t, e.do(http.MethodPut, rLocal, at(root, name), e.admin, pkg(p, root)), http.StatusCreated, "")
	}
	remove := func(path string) {
		t.Helper()
		status(t, e.do(http.MethodDelete, rLocal, path, e.admin, nil), http.StatusNoContent, "")
	}
	restore := func(path string) {
		t.Helper()
		op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = $1 AND trashed_at IS NOT NULL`, path)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK {
			t.Fatalf("the restoration of %s: %d %s", path, a.Status, a.Body)
		}
	}
	for _, p := range [][2]string{
		{own, "stays"},
		{own, "gone"},
		{own, "back"},
		{own, "moved"},
		{extra, "stays"},
		{extra, "moved"},
		{quiet, "stays"},
		{late, "stays"},
		{late, "gone"},
		{behind, "stays"},
		{behind, "gone"},
	} {
		put(p[0], p[1])
	}
	remove(at(own, "back"))
	remove(at(extra, "moved"))
	// lists waits until both repositories list the packages in each root.
	lists := func(want map[string][]string) {
		t.Helper()
		for root, names := range want {
			var local, above []string
			for _, n := range names {
				href := "Packages/" + n + "-1.0-1.el10.x86_64.rpm"
				local, above = append(local, href), append(above, "members/"+rLocal+"/"+href)
			}
			e.waitListed(rLocal, root, 30*time.Second, local...)
			e.waitListed(rVirtual, root, 30*time.Second, above...)
		}
	}
	lists(map[string][]string{own: {"gone", "moved", "stays"}, extra: {"stays"}, quiet: {"stays"}, late: {"gone", "stays"}, behind: {"gone", "stays"}})
	releaseAbove := e.st.HoldBuilds(rVirtual)
	remove(at(behind, "gone"))
	e.waitListed(rLocal, behind, 30*time.Second, "Packages/stays-1.0-1.el10.x86_64.rpm")
	releaseLocal := e.st.HoldBuilds(rLocal)
	remove(at(late, "gone"))
	database, point := e.st.RestorePoint(t)
	releaseAbove()
	releaseLocal()
	remove(at(own, "gone"))
	restore(at(own, "back"))
	remove(at(own, "moved"))
	restore(at(extra, "moved"))
	source := map[string][]string{own: {"back", "stays"}, extra: {"moved", "stays"}, quiet: {"stays"}, late: {"stays"}, behind: {"stays"}}
	lists(source)
	out := e.st.PostRestore(t, database, point)
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}

	// gone are the packages a root's metadata list and the repository does not serve.
	gone := func(repo, root string) []string {
		var missing []string
		for _, href := range e.listed(repo, root) {
			if a := e.get(repo, root+"/"+href, e.admin); a.Status != http.StatusOK {
				missing = append(missing, href)
			}
		}
		return missing
	}
	onCopy := []string{"QUADER_DATABASE_NAME=" + database}
	// A replica that runs no job shows the time before the builds.
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "web", Env: onCopy})
	due := map[string]int{own: http.StatusServiceUnavailable, late: http.StatusServiceUnavailable, behind: http.StatusOK, extra: http.StatusOK, quiet: http.StatusOK}
	for _, repo := range []string{rLocal, rVirtual} {
		if repo == rVirtual {
			due[behind] = http.StatusServiceUnavailable
		}
		for root, want := range due {
			if a := e.get(repo, root+"/repodata/repomd.xml", e.admin); a.Status != want || (want == http.StatusServiceUnavailable) != (a.Header.Get("Retry-After") != "") {
				t.Errorf("before the builds the metadata of %s in %s answer %d (Retry-After %q), want %d\n%s", root, repo, a.Status, a.Header.Get("Retry-After"), want, out)
			}
			if missing := gone(repo, root); len(missing) > 0 {
				t.Errorf("before the builds the metadata of %s in %s list %d packages that are not served: %s", root, repo, len(missing), strings.Join(missing, ", "))
			}
		}
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-restored", Role: "worker", Env: onCopy})
	lists(source)
	for _, repo := range []string{rLocal, rVirtual} {
		for _, root := range slices.Sorted(slices.Values([]string{own, extra, quiet, late, behind})) {
			if missing := gone(repo, root); len(missing) > 0 {
				t.Errorf("after the builds the metadata of %s in %s list packages that are not served: %s", root, repo, strings.Join(missing, ", "))
			}
		}
	}
}
