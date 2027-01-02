//go:build integration

package backup

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/journal"
)

const acmeUI = "@acme/ui"

// TestR_NPM_047_AnUnpublishWithoutItsFilesIsServedOnNoRoute: an entry of npm.unpublish whose files no entry of the platform names (a
// hand-written one, a journal that lost an object) takes the number and the tags, deletes nothing, and no route serves the version. An
// administrator who wants it back deletes its tarball and restores it from the trash can. One replica, two tarballs of a few hundred
// bytes.
func TestR_NPM_047_AnUnpublishWithoutItsFilesIsServedOnNoRoute(t *testing.T) {
	e := newFormatsEnv(t)
	r := e.replica("web-1")
	e.publish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.3.0"})
	integrity := e.publish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.4.0"})
	tarball := acmeUI + "/-/ui-1.4.0.tgz"

	// Before: both versions are served on every route.
	if vs, tags := e.npmDoc(r, repoNPMLocal, acmeUI); len(vs) != 2 || tags["latest"] != "1.4.0" {
		t.Fatalf("before: versions %v, tags %v", vs, tags)
	}
	for _, c := range []struct{ repo, path string }{{repoNPMLocal, tarball}, {repoNPMAll, tarball}} {
		if a := e.npmGet(r, c.repo, c.path); a.Status != 200 {
			t.Fatalf("before: GET %s/%s = %d", c.repo, c.path, a.Status)
		}
	}
	filesPath := "/files/" + project + "/" + repoNPMLocal + "/" + tarball
	if a := e.st.Do(r, "GET", filesPath, e.tokReader, nil); a.Status != 200 {
		t.Fatalf("before: GET %s = %d", filesPath, a.Status)
	}
	revBefore := e.revSeq(repoNPMLocal, acmeUI)
	usageBefore := e.st.Number(`SELECT COALESCE(sum(logical_bytes), 0) FROM repository_usage`)

	at := time.Now()
	res := e.replay(audit.EventNPMUnpublish, e.unpublishEntry(repoNPMLocal, acmeUI, "1.4.0", integrity), at)
	if res.Outcome != journal.Applied {
		t.Fatalf("outcome %q, want applied: %+v", res.Outcome, res)
	}
	if !strings.Contains(string(res.Detail), "1.4.0") || !strings.Contains(res.Line(), "applied") {
		t.Errorf("the replay output does not name the version: %s / %s", res.Detail, res.Line())
	}

	t.Run("R-NPM-047 the tombstone is the unpublish's, with its source and its integrity", func(t *testing.T) {
		e := e.at(t)
		if source, got := e.tombstone(repoNPMLocal, acmeUI, "1.4.0"); source != "unpublish" || got != integrity {
			t.Errorf("tombstone = %q %q, want unpublish %q", source, got, integrity)
		}
	})
	t.Run("R-NPM-047 nothing is deleted: the version row and its items stay stored", func(t *testing.T) {
		e := e.at(t)
		if n := e.storedVersions(repoNPMLocal, acmeUI); n != 2 {
			t.Errorf("%d version rows, want 2", n)
		}
		if n := e.items(repoNPMLocal, tarball); n != 1 {
			t.Errorf("%d tarball items of 1.4.0, want 1", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'npm.unpublish'`); n != 0 {
			t.Errorf("the replay wrote %d npm.unpublish events", n)
		}
		if usage := e.st.Number(`SELECT COALESCE(sum(logical_bytes), 0) FROM repository_usage`); usage != usageBefore {
			t.Errorf("storage usage %d -> %d: the version counts toward the repository like a live one", usageBefore, usage)
		}
	})
	t.Run("R-NPM-047 the document omits the version, latest moved and rev_seq grew", func(t *testing.T) {
		e := e.at(t)
		vs, tags := e.npmDoc(r, repoNPMLocal, acmeUI)
		if len(vs) != 1 || vs[0] != "1.3.0" || tags["latest"] != "1.3.0" {
			t.Errorf("versions %v, tags %v", vs, tags)
		}
		if got := e.revSeq(repoNPMLocal, acmeUI); got != revBefore+1 {
			t.Errorf("rev_seq %d -> %d, want +1", revBefore, got)
		}
		if a := e.npmGet(r, repoNPMLocal, acmeUI+"/1.4.0"); a.Status != 404 {
			t.Errorf("the version document answers %d, want 404", a.Status)
		}
	})
	t.Run("R-NPM-047 the tarball answers 404 on the npm route, through the virtual repository and on /files", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct{ repo, path string }{{repoNPMLocal, tarball}, {repoNPMAll, tarball}} {
			if a := e.npmGet(r, c.repo, c.path); a.Status != 404 {
				t.Errorf("GET %s/%s = %d %.200s, want 404", c.repo, c.path, a.Status, a.Body)
			}
		}
		if a := e.st.Do(r, "GET", filesPath, e.tokReader, nil); a.Status != 404 {
			t.Errorf("GET %s = %d, want 404", filesPath, a.Status)
		}
		// The lower version is not affected.
		if a := e.npmGet(r, repoNPMAll, acmeUI+"/-/ui-1.3.0.tgz"); a.Status != 200 {
			t.Errorf("1.3.0 through npm-all = %d", a.Status)
		}
	})
	t.Run("R-NPM-047 the virtual repository takes no version from the member", func(t *testing.T) {
		e := e.at(t)
		vs, tags := e.npmDoc(r, repoNPMAll, acmeUI)
		if len(vs) != 1 || vs[0] != "1.3.0" || tags["latest"] != "1.3.0" {
			t.Errorf("npm-all lists %v, tags %v", vs, tags)
		}
	})
	t.Run("R-NPM-047 R-NPM-008 publishing the number again answers 409 npm_version_unpublished", func(t *testing.T) {
		e := e.at(t)
		a, _ := e.tryPublish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.4.0"})
		var b struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(a.Body, &b)
		if a.Status != http.StatusConflict || b.Code != "npm_version_unpublished" {
			t.Errorf("republish = %d %s", a.Status, a.Body)
		}
	})
	t.Run("R-NPM-047 a second replay of the entry is already in effect", func(t *testing.T) {
		e := e.at(t)
		rev := e.revSeq(repoNPMLocal, acmeUI)
		again := e.replay(audit.EventNPMUnpublish, e.unpublishEntry(repoNPMLocal, acmeUI, "1.4.0", integrity), at)
		if again.Outcome != journal.AlreadyInEffect || e.revSeq(repoNPMLocal, acmeUI) != rev {
			t.Errorf("second replay = %q, rev_seq %d -> %d", again.Outcome, rev, e.revSeq(repoNPMLocal, acmeUI))
		}
	})
	t.Run("R-NPM-047 R-NPM-008 deleting the tarball and restoring it from the trash can brings the version back", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(r, "DELETE", filesPath, e.tokAdmin, nil); a.Status != 204 {
			t.Fatalf("delete: %d %s", a.Status, a.Body)
		}
		op := e.st.Text(`SELECT trash_operation::text FROM items WHERE path = $1 AND trashed_at IS NOT NULL`, tarball)
		if a := e.st.Do(r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op}); a.Status != 200 {
			t.Fatalf("restore: %d %s", a.Status, a.Body)
		}
		if vs, _ := e.npmDoc(r, repoNPMLocal, acmeUI); len(vs) != 2 {
			t.Errorf("versions %v", vs)
		}
		if a := e.npmGet(r, repoNPMAll, tarball); a.Status != 200 || integrityOf(a.Body) != integrity {
			t.Errorf("tarball through npm-all %d, integrity %s, want 200 and %s", a.Status, integrityOf(a.Body), integrity)
		}
	})
}

// TestR_STOR_047_AReplayedUnpublishLeavesTheUsageExact: the recount of a restore runs before the journal's replay, and the replay of an
// unpublish moves the version's tarball to the trash can, whose trigger appends a delta. No worker runs yet to fold it, so the exact
// figures of every repository, trashed bytes included, are the folded rows plus the deltas, and the physical totals need none. The
// replay is the platform's artifact.deleted of the tarball; one web replica, which folds nothing, and two tarballs of a few hundred bytes.
func TestR_STOR_047_AReplayedUnpublishLeavesTheUsageExact(t *testing.T) {
	e := newFormatsEnv(t)
	r := e.replica("web-1")
	e.publish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.3.0"})
	e.publish(r, repoNPMLocal, npmPkg{Name: acmeUI, Version: "1.4.0"})
	tarball := acmeUI + "/-/ui-1.4.0.tgz"
	size := e.st.Number(`SELECT size FROM items WHERE path = $1`, tarball)
	digest := e.st.Text(`SELECT encode(blob_sha256, 'hex') FROM items WHERE path = $1`, tarball)

	e.st.Exec(`SELECT storage_usage_recount()`)
	entry, err := json.Marshal(items.FilesEntry{Repository: e.repoID(repoNPMLocal), Files: []items.EntryFile{{Path: tarball, SHA256: digest}}})
	if err != nil {
		t.Fatal(err)
	}
	if res := e.st.Replay(audit.EventArtifactDeleted, string(entry)); res.Outcome != journal.Applied {
		t.Fatalf("outcome %q, want applied: %+v", res.Outcome, res)
	}
	// The event npm's hook records names the restore, as the replay's own do (R-HA-054).
	if by := e.st.Text(`SELECT string_agg(actor_type || ':' || coalesce(actor_name, ''), ', ') FROM audit_event WHERE action = 'npm.unpublish'`); by != "system:restore" {
		t.Errorf("the replay's npm.unpublish names %q, want system:restore", by)
	}

	const usage = `SELECT coalesce(string_agg(u.repo_id || ': ' || u.logical || ' bytes, ' || u.files || ' files, ' || u.folders || ' folders, ' ||
		u.trashed || ' trashed', '; ' ORDER BY u.repo_id), '') || ' | ' || (SELECT physical_bytes || ' bytes, ' || blobs || ' blobs' FROM storage_usage_totals)
		FROM (SELECT repo_id, sum(logical_bytes) AS logical, sum(files) AS files, sum(folders) AS folders, sum(trashed_bytes) AS trashed
			FROM (SELECT repo_id, logical_bytes, files, folders, trashed_bytes FROM repository_usage
				UNION ALL SELECT repo_id, logical_bytes, files, folders, trashed_bytes FROM storage_usage_deltas WHERE repo_id IS NOT NULL) f
			GROUP BY repo_id) u`
	deltas := e.st.Text(`SELECT coalesce(string_agg(repo_id || ' ' || logical_bytes || ' ' || files || ' ' || trashed_bytes, '; '), '') FROM storage_usage_deltas`)
	if want := fmt.Sprintf("%d %d -1 %d", e.repoID(repoNPMLocal), -size, size); deltas != want {
		t.Errorf("the replay left the deltas %q, want %q: the tarball's move to the trash can and no physical delta", deltas, want)
	}
	got := e.st.Text(usage)
	e.st.Exec(`SELECT storage_usage_recount()`)
	if want := e.st.Text(usage); got != want {
		t.Errorf("the folded rows and the deltas say\n%s\na fresh recount\n%s", got, want)
	}
}
