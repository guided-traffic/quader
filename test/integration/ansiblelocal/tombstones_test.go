//go:build integration

package ansiblelocal

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const mgmt = "/api/v1/projects/" + project + "/repositories/" + repo + "/ansible/"

func archivePath(version string) string {
	return "collections/acme/tools/acme-tools-" + version + ".tar.gz"
}

// deleteVersion deletes the archive of a version through /files/ with alice's token.
func (e *env) deleteVersion(version string) {
	e.t.Helper()
	a := e.st.Do(e.r, "DELETE", "/files/"+project+"/"+repo+"/"+archivePath(version), e.tokA, nil)
	if a.Status/100 != 2 {
		e.t.Fatalf("delete %s: %d %s", version, a.Status, a.Body)
	}
}

// TestR_ANS_012_ADeletedVersionLeavesATombstoneUntilItIsCleared: the deletion removes the version from the documents, a publish of its
// number is 409 version_tombstoned whatever the bytes, the management API lists and clears the tombstone, and the clearing is audited.
func TestR_ANS_012_ADeletedVersionLeavesATombstoneUntilItIsCleared(t *testing.T) {
	e := newEnv(t)
	e.mustPublish("1.0.0")
	e.mustPublish("1.1.0")
	e.deleteVersion("1.0.0")

	list := e.get(e.tokC, "v3/collections/acme/tools/versions/")
	var doc struct{ Data []struct{ Version string } }
	if err := json.Unmarshal(list.Body, &doc); err != nil || len(doc.Data) != 1 || doc.Data[0].Version != "1.1.0" {
		t.Fatalf("the list after the deletion: %s", list.Body)
	}
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/1.0.0/"); a.Status != 404 {
		t.Errorf("the deleted version's document: %d", a.Status)
	}
	if a := e.get(e.tokC, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"); a.Status != 404 {
		t.Errorf("the deleted version's archive: %d", a.Status)
	}
	for _, v := range []string{"1.0.0", "1.0.0+rebuilt"} {
		s := spec(v)
		s.Files["README.md"] = "other bytes " + v
		if a := e.publish(e.tokA, specBytes(s), true); a.Status != 409 || code(t, a) != "version_tombstoned" {
			t.Errorf("publish %s: %d %s", v, a.Status, a.Body)
		}
	}
	if got := e.eventCount("ansible.version.deleted"); got != 1 {
		t.Errorf("ansible.version.deleted events = %d", got)
	}

	tombs := e.st.Do(e.r, "GET", mgmt+"tombstones", e.tokAdmin, nil)
	items, _ := tombs.JSON(t)["items"].([]any)
	if tombs.Status != 200 || len(items) != 1 || items[0].(map[string]any)["name"] != "acme.tools" || items[0].(map[string]any)["version"] != "1.0.0" {
		t.Errorf("tombstones: %d %s", tombs.Status, tombs.Body)
	}
	if a := e.st.Do(e.r, "DELETE", mgmt+"tombstones/acme.tools/1.0.0+rebuilt", e.tokC, nil); a.Status != 403 {
		t.Errorf("a reader clears a tombstone: %d", a.Status)
	}
	if a := e.st.Do(e.r, "DELETE", mgmt+"tombstones/acme.tools/1.0.0+rebuilt", e.tokAdmin, nil); a.Status != 204 {
		t.Errorf("clear (by the number): %d %s", a.Status, a.Body)
	}
	if a := e.st.Do(e.r, "DELETE", mgmt+"tombstones/acme.tools/1.0.0", e.tokAdmin, nil); a.Status != 404 {
		t.Errorf("clear twice: %d", a.Status)
	}
	if got := e.eventCount("ansible.tombstone.cleared"); got != 1 {
		t.Errorf("ansible.tombstone.cleared events = %d", got)
	}
	other := spec("1.0.0")
	other.Files["README.md"] = "other bytes after the clearing"
	if a := e.publish(e.tokA, specBytes(other), true); a.Status != 202 || e.task(e.tokA, a)["state"] != "completed" {
		t.Errorf("publish after the clearing: %d %s", a.Status, a.Body)
	}
}

// number is one version of the restore test: the steps before and after the restore point, and what the source shows at the end. P
// publishes the archive, O one of other bytes, D deletes what is stored, C clears the tombstone, R restores the first deletion from the
// trash can.
type number struct {
	version, before, after string
	served, tombstone      bool
}

// TestR_ANS_029_APostRestoreShowsEveryVersionAsTheSourceDid: `quader admin post-restore` replays the journal into the database of a
// restore point, and every version is listed, served and withheld there as at the source: one published or restored again after an
// administrator cleared its tombstone, one restored from the trash where the backup held it, one deleted and restored after the backup,
// one restored below the tombstone of a later deletion and listed by its clearing. A deleted number stays taken, also one the backup never
// held, and a cleared one is free (R-ANS-012, R-HA-054, Q-ANS-172, Q-ARCH-1522, Q-ARCH-1523). The restore point is a copy of the
// installation's database, the command the binary, the view a replica's on the copy. One installation, ten archives of about a
// kilobyte; 11.7 s at a load of 45, most of it the two replica starts and the command.
func TestR_ANS_029_APostRestoreShowsEveryVersionAsTheSourceDid(t *testing.T) {
	e := newEnvOpts(t, envOpts{env: []string{"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms"}})
	numbers := []number{
		{"1.0.0", "P", "D C P", true, false},
		{"1.1.0", "P", "D C R", true, false},
		{"1.2.0", "P D", "R", true, false},
		{"1.3.0+b1", "P", "D R", true, false},
		{"1.4.0", "P", "D C O D R C", true, false},
		{"1.5.0", "P D C P", "", true, false},
		{"1.6.0", "P", "D", false, true},
		{"1.7.0", "", "P D", false, true},
		{"1.8.0", "P", "D C", false, false},
	}
	for _, n := range numbers {
		e.steps(n, n.before)
	}
	database, at := e.st.RestorePoint(t)
	for _, n := range numbers {
		e.steps(n, n.after)
	}
	forged := `{"repository": 999999, "name": "acme.tools", "version": "1.0.0", "sha256": "` + strings.Repeat("0f", 32) + `"}`
	if res := e.st.Replay("ansible.version.deleted", forged); res.Outcome != journal.SubjectUnknown {
		t.Errorf("an entry about another repository = %+v", res)
	}
	want := make([]string, len(numbers))
	for i, n := range numbers {
		want[i] = fmt.Sprintf("%s listed=%t document=%t archive=%t tombstone=%t", n.version, n.served, n.served, n.served, n.tombstone)
	}
	e.waitView(numbers, want, "the source")
	waitFor(t, "the shipping of the journal", 30*time.Second, func() bool { return e.st.Number(`SELECT count(*) FROM revocation_outbox`) == 0 })
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--restored-to", at.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(e.st.Environ(), "QUADER_DATABASE_NAME="+database, "QUADER_POD_NAME=post-restore")...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("quader admin post-restore: %v\n%s", err, out)
	}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "all", Env: []string{"QUADER_DATABASE_NAME=" + database, "QUADER_JOBS_POLL_INTERVAL=200ms"}})
	e.waitView(numbers, want, "the restored installation")
}

// steps runs the steps of one version against the replica.
func (e *env) steps(n number, steps string) {
	e.t.Helper()
	for _, s := range strings.Fields(steps) {
		var a testenv.Answer
		switch s {
		case "P", "O":
			sp := spec(n.version)
			if s == "O" {
				sp.Files["README.md"] = "other bytes"
			}
			a = e.publish(e.tokA, specBytes(sp), true)
			if a.Status == 202 && e.task(e.tokA, a)["state"] != "completed" {
				e.t.Fatalf("%s: %s: %v", n.version, s, e.task(e.tokA, a))
			}
		case "D":
			e.deleteVersion(n.version)
			continue
		case "C":
			a = e.st.Do(e.r, "DELETE", mgmt+"tombstones/acme.tools/"+n.version, e.tokAdmin, nil)
		case "R":
			op := e.st.Text(`SELECT trash_operation::text FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NOT NULL ORDER BY trashed_at, id LIMIT 1`,
				e.repoID(), archivePath(n.version))
			a = e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op})
		}
		if a.Status/100 != 2 {
			e.t.Fatalf("%s: %s of %q: %d %s", n.version, s, steps, a.Status, a.Body)
		}
	}
}

// waitView waits until a client of the replica sees each version as want says: in the list, its document, its archive with the bytes P
// published, and its tombstone in the management API. A reindex a clearing or a restore queued may still run.
func (e *env) waitView(numbers []number, want []string, where string) {
	e.t.Helper()
	view := func() []string {
		var list struct{ Data []struct{ Version string } }
		var tombs struct{ Items []struct{ Version string } }
		if err := json.Unmarshal(e.get(e.tokC, "v3/collections/acme/tools/versions/?limit=100").Body, &list); err != nil {
			e.t.Fatal(err)
		}
		if err := json.Unmarshal(e.st.Do(e.r, "GET", mgmt+"tombstones", e.tokAdmin, nil).Body, &tombs); err != nil {
			e.t.Fatal(err)
		}
		out := make([]string, len(numbers))
		for i, n := range numbers {
			archive := e.get(e.tokC, "v3/artifacts/collections/acme-tools-"+n.version+".tar.gz")
			out[i] = fmt.Sprintf("%s listed=%t document=%t archive=%t tombstone=%t", n.version,
				slices.ContainsFunc(list.Data, func(d struct{ Version string }) bool { return d.Version == n.version }),
				e.get(e.tokC, "v3/collections/acme/tools/versions/"+n.version+"/").Status == 200,
				archive.Status == 200 && bytes.Equal(archive.Body, specBytes(spec(n.version))),
				slices.ContainsFunc(tombs.Items, func(d struct{ Version string }) bool { return d.Version == n.version }))
		}
		return out
	}
	var got []string
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if got = view(); slices.Equal(got, want) {
			return
		}
	}
	for i := range want {
		if got[i] != want[i] {
			e.t.Errorf("%s shows %s, want %s (steps %q, then %q)", where, got[i], want[i], numbers[i].before, numbers[i].after)
		}
	}
}
