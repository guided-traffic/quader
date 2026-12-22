//go:build integration

package apkvirtual

import (
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The directories of the restore test: own loses a package in the replay, extra gains one and loses none, quiet is in no entry of the
// journal, late lost one just before the restore point and no build ran since. The stub's remote has none of them.
const (
	own   = "v9.0/own/x86_64"
	extra = "v9.0/extra/x86_64"
	quiet = "v9.0/quiet/x86_64"
	late  = "v9.0/late/x86_64"
)

// TestR_APK_009_AfterARestoreNoIndexNamesAFileThatIsNotServed: `quader admin post-restore` replays the deletion of a package, a restore
// from the trash and a package that moved from one directory to another into the database of a restore point. Until a build has published
// the directory a package left, both its indexes answer 503 with Retry-After in the local repository, and so does their merge in the
// virtual one above it; the directories no package left are served (Q-ARCH-1534). The same holds for a package deleted before the restore
// point whose build was still outstanding there (Q-ARCH-1535). The replay also withholds the local repository's signing
// key, which was replaced after the restore point (H-622): the build fails, the indexes stay refused, and the answer and the index state
// name the missing key. With a new key both repositories list what the source lists, and every package they list is served. The restore
// point is a copy of the installation's database, the command the binary, the view a replica's on the copy. One installation, nine
// packages of about 600 bytes, four keys of 2048 bits.
func TestR_APK_009_AfterARestoreNoIndexNamesAFileThatIsNotServed(t *testing.T) {
	e := newEnv(t, "QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_APK_INDEX_DELAY=1s")
	at := func(dir, name string) string { return dir + "/" + name + "-1.0-r0.apk" }
	remove := func(path string) {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+local+"/"+path, e.admin, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the deletion of %s: %d %s", path, a.Status, a.Body)
		}
	}
	restore := func(path string) {
		t.Helper()
		op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = $1 AND trashed_at IS NOT NULL`, path)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": op}); a.Status != http.StatusOK {
			t.Fatalf("the restoration of %s: %d %s", path, a.Status, a.Body)
		}
	}
	for _, p := range [][2]string{{own, "stays"}, {own, "gone"}, {own, "back"}, {own, "moved"}, {extra, "stays"}, {extra, "moved"}, {quiet, "stays"}, {late, "stays"}, {late, "gone"}} {
		if a := e.put(local, at(p[0], p[1]), apktest.Package(p[1], "1.0-r0", "x86_64")); a.Status != http.StatusCreated {
			t.Fatalf("PUT %s of %s = %d %s", p[1], p[0], a.Status, a.Body)
		}
	}
	remove(at(own, "back"))
	remove(at(extra, "moved"))
	// lists waits until both indexes of both repositories list the packages in each directory.
	lists := func(want map[string][]string) {
		t.Helper()
		for dir, names := range want {
			for _, repo := range []string{local, virtual} {
				testenv.WaitFor(t, dir+" of "+repo+" to list "+strings.Join(names, ", "), 30*time.Second, func() bool {
					for _, file := range []string{"/APKINDEX.tar.gz", "/Packages.adb"} {
						if e.get(repo, dir+file).Status != http.StatusOK {
							return false
						}
					}
					v2, v3 := e.indexes(repo, dir)
					return slices.Equal(listed(v2.Packages), names) && slices.Equal(listed(v3.Packages), names)
				})
			}
		}
	}
	lists(map[string][]string{own: {"gone-1.0-r0", "moved-1.0-r0", "stays-1.0-r0"}, extra: {"stays-1.0-r0"}, quiet: {"stays-1.0-r0"}, late: {"gone-1.0-r0", "stays-1.0-r0"}})
	release := e.st.HoldBuilds(local)
	remove(at(late, "gone"))
	database, point := e.st.RestorePoint(t)
	release()
	remove(at(own, "gone"))
	restore(at(own, "back"))
	remove(at(own, "moved"))
	restore(at(extra, "moved"))
	e.importKey(local) // retires the key the backup holds
	source := map[string][]string{own: {"back-1.0-r0", "stays-1.0-r0"}, extra: {"moved-1.0-r0", "stays-1.0-r0"}, quiet: {"stays-1.0-r0"}, late: {"stays-1.0-r0"}}
	lists(source)
	out := e.st.PostRestore(t, database, point)
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}

	// gone are the packages a directory's index lists and the repository does not serve.
	gone := func(repo, dir string) []string {
		if e.get(repo, dir+"/APKINDEX.tar.gz").Status != http.StatusOK {
			return nil
		}
		v2, _ := e.indexes(repo, dir)
		var missing []string
		for _, p := range listed(v2.Packages) {
			if a := e.get(repo, dir+"/"+p+".apk"); a.Status != http.StatusOK {
				missing = append(missing, p)
			}
		}
		return missing
	}
	onCopy := []string{"QUADER_DATABASE_NAME=" + database}
	// A replica that runs no job shows the time before the builds.
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "web", Env: onCopy})
	for _, repo := range []string{local, virtual} {
		for dir, want := range map[string]int{own: http.StatusServiceUnavailable, late: http.StatusServiceUnavailable, extra: http.StatusOK, quiet: http.StatusOK} {
			for _, file := range []string{"/APKINDEX.tar.gz", "/Packages.adb"} {
				if a := e.get(repo, dir+file); a.Status != want || (want == http.StatusServiceUnavailable) != (a.Header.Get("Retry-After") != "") {
					t.Errorf("before the builds %s of %s in %s answers %d (Retry-After %q), want %d\n%s", file, dir, repo, a.Status, a.Header.Get("Retry-After"), want, out)
				}
			}
			if missing := gone(repo, dir); len(missing) > 0 {
				t.Errorf("before the builds the index of %s in %s lists %d packages that are not served: %s", dir, repo, len(missing), strings.Join(missing, ", "))
			}
		}
	}
	e.st.Start(t, testenv.ReplicaOptions{Name: "worker-restored", Role: "worker", Env: onCopy})
	for _, repo := range []string{local, virtual} {
		var a testenv.Answer
		testenv.WaitFor(t, "the refusal of "+repo+" to name the missing key", 30*time.Second, func() bool {
			a = e.get(repo, own+"/APKINDEX.tar.gz")
			return a.Status != http.StatusServiceUnavailable || strings.Contains(string(a.Body), "no usable signing key")
		})
		if a.Status != http.StatusServiceUnavailable || a.Header.Get("Retry-After") != "60" {
			t.Errorf("without a signing key the index of %s in %s answers %d (Retry-After %q): %s", own, repo, a.Status, a.Header.Get("Retry-After"), a.Body)
		}
	}
	state := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+local+"/index", e.admin, nil)
	if body := string(state.Body); state.Status != http.StatusOK || !strings.Contains(body, `"failed"`) || !strings.Contains(body, `"no_signing_key"`) {
		t.Errorf("the index state of the repository without a key: %d %s", state.Status, body)
	}
	e.importKey(local)
	lists(source)
	for _, repo := range []string{local, virtual} {
		for _, dir := range []string{own, extra, quiet, late} {
			if missing := gone(repo, dir); len(missing) > 0 {
				t.Errorf("after the builds the index of %s in %s lists packages that are not served: %s", dir, repo, strings.Join(missing, ", "))
			}
		}
	}
}
