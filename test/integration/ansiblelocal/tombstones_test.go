//go:build integration

package ansiblelocal

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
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

// outbox returns the oldest journal entry of an event, in the outbox or already shipped: every replica runs the role all, whose
// shipper moves the row to the object store within the ship interval.
func (e *env) outbox(event string) json.RawMessage {
	e.t.Helper()
	var entry json.RawMessage
	waitFor(e.t, "the journal entry of "+event, 5*time.Second, func() bool {
		if js := e.st.Journal(e.t, event); len(js) > 0 {
			entry = js[0].Raw
		}
		return entry != nil
	})
	return entry
}

// replay applies a journal entry as the replay of a restore does.
func (e *env) replay(db *postgres.DB, event string, entry json.RawMessage) journal.Result {
	e.t.Helper()
	h, ok := journal.HandlerFor(event)
	if !ok {
		e.t.Fatalf("no replay handler for %s", event)
	}
	var res journal.Result
	err := db.InTx(context.Background(), func(tx meta.Tx) (err error) {
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now()}, journal.Object{V: journal.Version, ID: "01a1c6c0-0000-7000-8000-000000000001", Event: event, Entry: entry})
		return err
	})
	if err != nil {
		e.t.Fatalf("replay %s: %v", event, err)
	}
	return res
}

func (e *env) openDB() *postgres.DB {
	e.t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		e.t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "ansiblelocal", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	return db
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

// TestR_ANS_029_AReplayWithholdsADeletedVersionAgain: a restore from a backup that predates a deletion brings the version back; the
// replay of the journaled deletion withholds its number again, drops the row, makes the archive unavailable and deletes nothing. The
// replay of the administrator's clearing keeps the tombstone while the deleted bytes are stored live, which the clearing never served,
// until an administrator of the restored installation clears it, and frees the number once they are not (R-ANS-029, R-HA-054,
// Q-ANS-171).
func TestR_ANS_029_AReplayWithholdsADeletedVersionAgain(t *testing.T) {
	e := newEnv(t)
	db := e.openDB()
	archive := specBytes(spec("1.0.0"))
	e.mustPublish("1.0.0")
	e.deleteVersion("1.0.0")
	deleted := e.outbox("ansible.version.deleted")
	if a := e.st.Do(e.r, "DELETE", mgmt+"tombstones/acme.tools/1.0.0", e.tokAdmin, nil); a.Status != 204 {
		t.Fatalf("clear: %d %s", a.Status, a.Body)
	}
	cleared := e.outbox("ansible.tombstone.cleared")
	// The state of the older backup: the version is published and its number is free.
	if a := e.publish(e.tokA, archive, true); a.Status != 202 || e.task(e.tokA, a)["state"] != "completed" {
		t.Fatalf("publish again: %d %s", a.Status, a.Body)
	}
	if a := e.get(e.tokC, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"); a.Status != 200 {
		t.Fatalf("download before the replay: %d", a.Status)
	}

	if res := e.replay(db, "ansible.version.deleted", deleted); res.Outcome != journal.Applied {
		t.Errorf("replay of the deletion = %+v", res)
	}
	if e.versionRows() != 0 {
		t.Errorf("the version row stays: %d", e.versionRows())
	}
	if a := e.get(e.tokC, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"); a.Status != 404 {
		t.Errorf("a withheld archive is served: %d", a.Status)
	}
	if n := e.st.Number(`SELECT count(*) FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(), archivePath("1.0.0")); n != 1 {
		t.Errorf("the replay deleted the archive's item: %d", n)
	}
	if a := e.publish(e.tokA, archive, true); a.Status != 409 || code(t, a) != "version_tombstoned" {
		t.Errorf("publish of a withheld number: %d %s", a.Status, a.Body)
	}
	if res := e.replay(db, "ansible.version.deleted", deleted); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("second replay = %+v", res)
	}
	forged := json.RawMessage(`{"repository": 999999, "name": "acme.tools", "version": "1.0.0", "sha256": "` + sum(archive) + `"}`)
	if res := e.replay(db, "ansible.version.deleted", forged); res.Outcome != journal.SubjectUnknown {
		t.Errorf("an entry about another repository = %+v", res)
	}
	if res := e.replay(db, "ansible.version.deleted", json.RawMessage(`{"name": "x"}`)); res.Outcome != journal.Skipped {
		t.Errorf("an incomplete entry = %+v", res)
	}
	if res := e.replay(db, "ansible.tombstone.cleared", cleared); res.Outcome != journal.Skipped {
		t.Errorf("replay of the clearing while the deleted bytes are live = %+v", res)
	}
	if a := e.get(e.tokC, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"); a.Status != 404 {
		t.Errorf("the replay of the clearing serves the deleted archive: %d", a.Status)
	}
	// The administrator's clearing in the restored installation brings the version back: served, and listed by the narrowed reindex.
	if a := e.st.Do(e.r, "DELETE", mgmt+"tombstones/acme.tools/1.0.0", e.tokAdmin, nil); a.Status != 204 {
		t.Fatalf("clear after the restore: %d %s", a.Status, a.Body)
	}
	waitFor(t, "the clearing's reindex to list the version", 30*time.Second, func() bool { return e.versionRows() == 1 })
	if a := e.get(e.tokC, "v3/artifacts/collections/acme-tools-1.0.0.tar.gz"); a.Status != 200 {
		t.Errorf("the download after the clearing: %d", a.Status)
	}
	// Once the deleted bytes are in the trash can, as at the source when the administrator cleared, the replay frees the number.
	if res := e.replay(db, "ansible.version.deleted", deleted); res.Outcome != journal.Applied {
		t.Errorf("replay of the deletion again = %+v", res)
	}
	e.st.Exec(`UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND path = $2`, e.repoID(), archivePath("1.0.0"))
	if res := e.replay(db, "ansible.tombstone.cleared", cleared); res.Outcome != journal.Applied {
		t.Errorf("replay of the clearing = %+v", res)
	}
	if a := e.st.Do(e.r, "GET", mgmt+"tombstones", e.tokAdmin, nil); len(a.JSON(t)["items"].([]any)) != 0 {
		t.Errorf("tombstones after the clearing: %s", a.Body)
	}
}

// TestR_ANS_029_TheReplayOfARestoresClearingListsTheVersionAgain: a version deleted into the trash can and restored from it is listed and
// served at the source; a restore from a backup that predates the deletion holds it live, the replay of the deletion withholds it, and the
// replay of the restore's clearing lifts that again: the tombstone of the restored bytes goes and the narrowed reindex is queued in the
// entry's transaction, which a replica's worker runs, so the version is in the list and its document, its download answers, and a copy of
// the same bytes onto it is unchanged (Q-ANS-170, Q-ARCH-1515). The version carries build metadata, so the replay finds its archive by
// the number. In process, one replica, one archive of about a kilobyte; 3.3 to 4.3 s.
func TestR_ANS_029_TheReplayOfARestoresClearingListsTheVersionAgain(t *testing.T) {
	e := newEnvOpts(t, envOpts{seed: func(e *env) {
		e.st.Repository(release, "local", "ansible", "{}")
		e.st.Policy("galaxy-release-writers", []string{"read", "deploy", "delete"}, []string{release}, e.alice)
	}})
	db := e.openDB()
	const v = "1.0.0+b1"
	e.mustPublish(v)
	body, ct := form(specBytes(spec(v)), true, "")
	if a := e.st.Do(e.r, "POST", "/api/ansible/"+project+"/"+release+"/v3/artifacts/collections/", e.tokA, body, "Content-Type", ct); a.Status != 202 {
		t.Fatalf("publish to %s: %d %s", release, a.Status, a.Body)
	}
	e.deleteVersion(v)
	op := e.st.Text(`SELECT trash_operation::text FROM items WHERE repo_id = $1 AND path = $2 AND trashed_at IS NOT NULL`, e.repoID(), archivePath(v))
	if a := e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op}); a.Status != 200 {
		t.Fatalf("the restore: %d %s", a.Status, a.Body)
	}
	// The restore's request wrote the row; its queued reindex finds the number withheld or meets the replay's.
	deleted, cleared := e.outbox("ansible.version.deleted"), e.outbox("ansible.tombstone.cleared")

	if res := e.replay(db, "ansible.version.deleted", deleted); res.Outcome != journal.Applied {
		t.Fatalf("replay of the deletion = %+v", res)
	}
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/"+v+"/"); a.Status != 404 {
		t.Fatalf("the withheld version's document: %d", a.Status)
	}
	if res := e.replay(db, "ansible.tombstone.cleared", cleared); res.Outcome != journal.Applied || !strings.Contains(string(res.Detail), `"reindex":"queued"`) {
		t.Fatalf("replay of the restore's clearing = %+v %s", res, res.Detail)
	}
	if res := e.replay(db, "ansible.tombstone.cleared", cleared); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("second replay of the clearing = %+v", res)
	}
	waitFor(t, "the replay's reindex to write the row", 30*time.Second, func() bool { return e.versionRows() == 1 })

	list := e.get(e.tokC, "v3/collections/acme/tools/versions/")
	var doc struct{ Data []struct{ Version string } }
	if err := json.Unmarshal(list.Body, &doc); err != nil || len(doc.Data) != 1 || doc.Data[0].Version != v {
		t.Errorf("the list after the replay: %s", list.Body)
	}
	if a := e.get(e.tokC, "v3/collections/acme/tools/versions/"+v+"/"); a.Status != 200 {
		t.Errorf("the version's document after the replay: %d", a.Status)
	}
	if a := e.get(e.tokC, "v3/artifacts/collections/acme-tools-"+v+".tar.gz"); a.Status != 200 {
		t.Errorf("the version's download after the replay: %d", a.Status)
	}
	route := "/api/v1/projects/" + project + "/repositories/" + release + "/packages/acme.tools/versions/" + v + "/copy"
	if a := e.st.Do(e.r, "POST", route, e.tokA, map[string]any{"target": project + "/" + repo}); a.Status != 200 || !strings.Contains(string(a.Body), `"outcome":"unchanged"`) {
		t.Errorf("a copy of the same bytes onto it: %d %s", a.Status, a.Body)
	}
}
