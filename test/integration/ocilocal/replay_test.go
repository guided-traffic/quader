//go:build integration

package ocilocal

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const actor = "5b2a0c0e-0000-4000-8000-000000000001"

// replay applies one entry to the restored database the way the replayer does: in a transaction of its own, through the handler the
// domain registered, with the replica's change log as the notifier (a post-restore's replay beside a running installation).
func (e *env) replay(entry any) journal.Result {
	e.t.Helper()
	return e.replayEvent(audit.EventOCIManifestDeleted, entry)
}

// replayEvent is replay for an entry of the given event.
func (e *env) replayEvent(event string, entry any) journal.Result {
	e.t.Helper()
	h, ok := journal.HandlerFor(event)
	if !ok {
		e.t.Fatal("no replay handler for " + event)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		e.t.Fatal(err)
	}
	h32 := testenv.RandHex(16)
	id := h32[:8] + "-" + h32[8:12] + "-4" + h32[13:16] + "-8" + h32[17:20] + "-" + h32[20:]
	at := time.Now().Add(-time.Minute)
	o := journal.Object{V: journal.Version, ID: id, At: at.UTC(), Event: event, Entry: raw}
	if _, err := o.Encode(); err != nil {
		e.t.Fatalf("object: %v", err)
	}
	var res journal.Result
	err = e.db.InTx(context.Background(), func(tx meta.Tx) error {
		var err error
		res, err = h.Apply(context.Background(), tx, journal.Env{Now: time.Now(), RestoredTo: at.Add(-time.Hour), Notifier: e.r.App.Changes()}, o)
		return err
	})
	if err != nil {
		e.t.Fatalf("replay: %v", err)
	}
	return res
}

func (e *env) deletedEntry(repo string, im image) map[string]any {
	return map[string]any{"repository": e.repoID(repo), "name": im.name, "digest": dg(im.digest), "actorId": actor}
}

func (e *env) tombstones(repo string) int64 {
	return e.st.Number(`SELECT count(*) FROM oci_tombstones WHERE repo_id = $1`, e.repoID(repo))
}

func (e *env) files(path string) int {
	return e.st.Do(e.r, "GET", "/files/"+project+"/"+repoLocal+"/"+path, e.tokAdmin, nil).Status
}

// TestR_OCI_033_ReplayWithholdsADeletedManifestAndDeletesNothing: after a restore, an image that was deleted after the snapshot is stored
// again; the replay writes its mark and raises the revision, the items and their bytes stay, no route serves the manifest or a tag that
// points at it, and the tags list omits the tag (R-OCI-033, R-HA-054).
func TestR_OCI_033_ReplayWithholdsADeletedManifestAndDeletesNothing(t *testing.T) {
	e := newEnv(t)
	im := e.manifestOf(repoLocal, "app", `{"image":"restored"}`, manifest, nil, "")
	e.tag(repoLocal, "app", "1", `{"image":"restored"}`)
	e.manifestOf(repoLocal, "app", `{"image":"kept"}`, manifest, nil, "")
	e.tag(repoLocal, "app", "2", `{"image":"kept"}`)
	e.put(repoLocal, "app/_blobs/"+dg(sha256Of("layer")), "layer", "application/octet-stream")
	repo := e.repoID(repoLocal)
	if e.files(im.path()) != 200 || e.files("app/_tags/1") != 200 {
		t.Fatal("the restored image is not served before the replay")
	}
	rev := e.revSeq(repoLocal, "app")
	usage := e.st.Number(`SELECT COALESCE(sum(logical_bytes), 0) FROM repository_usage`)

	res := e.replay(e.deletedEntry(repoLocal, im))
	if res.Outcome != journal.Applied || !strings.Contains(string(res.Detail), dg(im.digest)) || !strings.Contains(res.Line(), "applied") {
		t.Fatalf("outcome %q: %+v / %s", res.Outcome, res, res.Detail)
	}
	if e.tombstones(repoLocal) != 1 {
		t.Fatalf("%d marks", e.tombstones(repoLocal))
	}
	if by := e.st.Text(`SELECT COALESCE(deleted_by::text, '') FROM oci_tombstones WHERE repo_id = $1`, repo); by != actor {
		t.Errorf("deleted_by %q", by)
	}
	if got := e.revSeq(repoLocal, "app"); got != rev+1 {
		t.Errorf("rev_seq %d -> %d, want +1", rev, got)
	}

	t.Run("nothing is deleted", func(t *testing.T) {
		e := e.at(t)
		if e.itemCount(repoLocal, im.path()) != 1 || e.itemCount(repoLocal, "app/_tags/1") != 1 {
			t.Error("an item was removed")
		}
		if n := e.st.Number(`SELECT count(*) FROM oci_manifests WHERE repo_id = $1 AND digest = $2`, repo, im.digest[:]); n != 1 {
			t.Errorf("%d manifest rows", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'oci.manifest.deleted'`); n != 0 {
			t.Errorf("the replay wrote %d deletion events", n)
		}
		if got := e.st.Number(`SELECT COALESCE(sum(logical_bytes), 0) FROM repository_usage`); got != usage {
			t.Errorf("storage usage %d -> %d: a withheld manifest counts like a live one", usage, got)
		}
	})
	t.Run("no route serves the manifest or the tag that points at it", func(t *testing.T) {
		e := e.at(t)
		if s := e.files(im.path()); s != 404 {
			t.Errorf("the manifest answers %d", s)
		}
		if s := e.files("app/_tags/1"); s != 404 {
			t.Errorf("the tag answers %d", s)
		}
		if s := e.files("app/_tags/2"); s != 200 {
			t.Errorf("another tag answers %d", s)
		}
		if s := e.files("app/_blobs/" + dg(sha256Of("layer"))); s != 404 {
			t.Errorf("a blob no kept manifest of the name names answers %d", s)
		}
	})
	t.Run("the tags list omits the tag", func(t *testing.T) {
		page, err := e.store.Tags(context.Background(), repo, "app", "", 10)
		must(t, err)
		if strings.Join(page.Tags, ",") != "2" {
			t.Fatalf("%v", page.Tags)
		}
	})
	t.Run("a second replay of the entry is already in effect", func(t *testing.T) {
		e := e.at(t)
		if res := e.replay(e.deletedEntry(repoLocal, im)); res.Outcome != journal.AlreadyInEffect {
			t.Fatalf("outcome %q", res.Outcome)
		}
		if e.tombstones(repoLocal) != 1 || e.revSeq(repoLocal, "app") != rev+1 {
			t.Error("a repeated replay changed something")
		}
	})
}

// TestR_HA_013_APackageRowAReplayMakesCarriesItsFolds: a replay that finds no package row for the image name makes it, as a writer
// does, with the folds the search reads (Q-HA-511, Q-HA-571); the replays and reinstates of OCI, Ollama and Debian stored them empty
// before, and the search never found such a package.
func TestR_HA_013_APackageRowAReplayMakesCarriesItsFolds(t *testing.T) {
	e := newEnv(t)
	im := e.manifestOf(repoLocal, "team/app", `{"image":"restored"}`, manifest, nil, "")
	repo := e.repoID(repoLocal)
	e.st.Exec(`DELETE FROM packages WHERE repo_id = $1 AND name = 'team/app'`, repo)
	if res := e.replay(e.deletedEntry(repoLocal, im)); res.Outcome != journal.Applied {
		t.Fatalf("outcome %q: %s", res.Outcome, res.Detail)
	}
	got := e.st.Text(`SELECT COALESCE(name_fold, 'NULL') || '|' || COALESCE(display_fold, 'NULL') || '|' || COALESCE(search_words, 'NULL')
		FROM packages WHERE repo_id = $1 AND name = 'team/app'`, repo)
	if got != "team/app|team/app|team app" {
		t.Fatalf("folds %q, want team/app|team/app|team app", got)
	}
}

// TestR_OCI_033_ReinstateLiftsTheMarkOnlyForTheSameBytes: the administrator's command removes the mark while the manifest row and its
// item are stored with the digest, raises the revision and writes oci.reinstate; it refuses a manifest without a mark and one whose
// bytes an administrator deleted to confirm the withdrawal (the mark stays) (R-OCI-033).
func TestR_OCI_033_ReinstateLiftsTheMarkOnlyForTheSameBytes(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	im := e.manifestOf(repoLocal, "app", `{"image":"withheld"}`, manifest, nil, "")
	e.tag(repoLocal, "app", "1", `{"image":"withheld"}`)
	confirmed := e.manifestOf(repoLocal, "app", `{"image":"confirmed"}`, manifest, nil, "")
	e.replay(e.deletedEntry(repoLocal, im))
	e.replay(e.deletedEntry(repoLocal, confirmed))
	in := func(i image) ocidata.ReinstateInput {
		return ocidata.ReinstateInput{Project: project, Repository: repoLocal, Name: i.name, Digest: i.digest, Actor: audit.Actor{Kind: "system", Name: "admin-command"}}
	}
	kind := func(err error) errs.Kind {
		var ee *errs.Error
		if errors.As(err, &ee) {
			return ee.Kind
		}
		return 0
	}

	t.Run("an administrator confirms the withdrawal by deleting the manifest: the mark stays and the digest stays refused", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, "DELETE", "/files/"+project+"/"+repoLocal+"/"+confirmed.path(), e.tokAdmin, nil); a.Status/100 != 2 {
			t.Fatalf("DELETE: %d %s", a.Status, a.Body)
		}
		if e.tombstones(repoLocal) != 2 {
			t.Fatalf("%d marks after the confirming delete, want 2", e.tombstones(repoLocal))
		}
		_, err := e.store.Reinstate(ctx, in(confirmed))
		if kind(err) != errs.Conflict || !strings.Contains(err.Error(), "no longer stored") {
			t.Fatalf("err = %v", err)
		}
		if e.tombstones(repoLocal) != 2 {
			t.Error("a refused reinstate changed the marks")
		}
	})
	t.Run("a manifest without a mark is not withheld", func(t *testing.T) {
		e := e.at(t)
		other := e.manifestOf(repoLocal, "app", `{"image":"live"}`, manifest, nil, "")
		if _, err := e.store.Reinstate(ctx, in(other)); kind(err) != errs.NotFound {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("the repository must be a local OCI repository", func(t *testing.T) {
		for _, c := range []struct {
			repo string
			want errs.Kind
		}{{repoCache, errs.Invalid}, {"nope", errs.NotFound}} {
			i := in(im)
			i.Repository = c.repo
			if _, err := e.store.Reinstate(ctx, i); kind(err) != c.want {
				t.Errorf("%s: err = %v", c.repo, err)
			}
		}
	})
	t.Run("the same bytes come back", func(t *testing.T) {
		e := e.at(t)
		rev := e.revSeq(repoLocal, "app")
		if e.files(im.path()) != 404 {
			t.Fatal("the manifest is served while withheld")
		}
		got, err := e.store.Reinstate(ctx, in(im))
		must(t, err)
		if got.Revision != rev+1 || e.revSeq(repoLocal, "app") != rev+1 {
			t.Errorf("revision %d, stored %d, want %d", got.Revision, e.revSeq(repoLocal, "app"), rev+1)
		}
		if e.files(im.path()) != 200 || e.files("app/_tags/1") != 200 {
			t.Error("the manifest or its tag is still refused")
		}
		page, err := e.store.Tags(ctx, e.repoID(repoLocal), "app", "", 10)
		must(t, err)
		if strings.Join(page.Tags, ",") != "1" {
			t.Errorf("tags %v", page.Tags)
		}
		var reinstated *audit.Event
		for i := range e.events.got {
			if e.events.got[i].Type == audit.EventOCIReinstate {
				reinstated = &e.events.got[i]
			}
		}
		if reinstated == nil || reinstated.Journal != nil || reinstated.Actor.Name != "admin-command" || !strings.Contains(string(reinstated.Details), dg(im.digest)) {
			t.Errorf("event %+v", reinstated)
		}
		if _, err := e.store.Reinstate(ctx, in(im)); kind(err) != errs.NotFound {
			t.Errorf("a second reinstate: %v", err)
		}
	})
}

// TestR_OCI_033_ADeletionReplaysAfterARestore: the whole road. An image is deleted through the item store into the trash, which journals
// the deletion (storage.md Q-STOR-760); the restore of a backup from before the trash brings the snapshot's image back; the replay of the
// journal's entry withholds it (R-OCI-033, Q-OCI-30).
func TestR_OCI_033_ADeletionReplaysAfterARestore(t *testing.T) {
	e := newEnv(t)
	body := `{"image":"deleted after the snapshot"}`
	im := e.manifestOf(repoLocal, "app", body, manifest, nil, "")
	e.tag(repoLocal, "app", "latest", body)
	if a := e.st.Do(e.r, "DELETE", "/files/"+project+"/"+repoLocal+"/"+im.path(), e.tokAdmin, nil); a.Status/100 != 2 {
		t.Fatalf("DELETE: %d %s", a.Status, a.Body)
	}
	entries := e.strings(`SELECT entry::text FROM revocation_outbox WHERE event = 'oci.manifest.deleted'`)
	if len(entries) != 1 {
		t.Fatalf("%d journal entries", len(entries))
	}
	if e.itemCount(repoLocal, im.path()) != 0 || e.files("app/_tags/latest") != 404 {
		t.Fatal("the delete left the image")
	}
	// The restore: the snapshot holds the image, its tag and its rows live again; the trash kept the rows (R-OCI-007).
	repo := e.repoID(repoLocal)
	e.st.Exec(`UPDATE items SET trashed_at = NULL, trashed_by = NULL, trash_operation = NULL WHERE repo_id = $1 AND trashed_at IS NOT NULL`, repo)
	e.st.Exec(`UPDATE package_versions pv SET trashed_at = NULL FROM packages p WHERE p.id = pv.package_id AND p.repo_id = $1`, repo)
	e.st.Exec(`DELETE FROM trash_operations WHERE repo_id = $1`, repo)
	if e.files(im.path()) != 200 {
		t.Fatal("the restored image is not served")
	}
	var entry map[string]any
	must(t, json.Unmarshal([]byte(entries[0]), &entry))
	entry["repository"] = e.repoID(repoLocal)
	if res := e.replay(entry); res.Outcome != journal.Applied {
		t.Fatalf("outcome %q: %s", res.Outcome, res.Detail)
	}
	if e.files(im.path()) != 404 || e.files("app/_tags/latest") != 404 || e.itemCount(repoLocal, im.path()) != 1 {
		t.Error("the replayed deletion does not withhold the image")
	}
}

// TestR_OCI_033_ARestoreFromTheTrashReplaysAfterItsDeletion: an image deleted into the trash and restored from it through the management
// API journals both (storage.md R-STOR-023, Q-OCI-339); a backup restore from before the deletion replays the deletion, which withholds
// the image, and then the restore, which lifts the mark for the same stored bytes, so the image is served as it was before the backup's
// restore. Integration, area ocilocal, one image of a few hundred bytes; about a second beside the replica's start.
func TestR_OCI_033_ARestoreFromTheTrashReplaysAfterItsDeletion(t *testing.T) {
	e := newEnv(t)
	body := `{"image":"restored from the trash"}`
	im := e.manifestOf(repoLocal, "app", body, manifest, nil, "")
	e.tag(repoLocal, "app", "latest", body)
	if a := e.st.Do(e.r, "DELETE", "/files/"+project+"/"+repoLocal+"/"+im.path(), e.tokAdmin, nil); a.Status/100 != 2 {
		t.Fatalf("DELETE: %d %s", a.Status, a.Body)
	}
	op := e.st.Text(`SELECT id::text FROM trash_operations WHERE repo_id = $1`, e.repoID(repoLocal))
	// The deletion named the manifest by its digest; it is listed by its image and the tag it took along (Q-API-540, R-UI-283).
	if name := e.st.Text(`SELECT package || ' ' || version FROM trash_operations WHERE repo_id = $1`, e.repoID(repoLocal)); name != "app latest" {
		t.Errorf("the deletion is named %q, want app latest", name)
	}
	a := e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokAdmin, map[string]any{"operationId": op})
	var res struct{ Restored, Skipped int }
	if a.Status != 200 || json.Unmarshal(a.Body, &res) != nil || res.Restored == 0 || res.Skipped != 0 {
		t.Fatalf("restore: %d %s", a.Status, a.Body)
	}
	if e.files(im.path()) != 200 || e.files("app/_tags/latest") != 200 {
		t.Fatal("the restore does not serve the image and its tag")
	}
	deleted := e.strings(`SELECT entry::text FROM revocation_outbox WHERE event = 'oci.manifest.deleted'`)
	restored := e.strings(`SELECT entry::text FROM revocation_outbox WHERE event = 'oci.manifest.restored'`)
	if len(deleted) != 1 || len(restored) != 1 {
		t.Fatalf("journal entries: %d deleted, %d restored; want one each", len(deleted), len(restored))
	}
	// The backup from before the deletion holds the image as it is live now: the replay runs both entries in their order.
	for _, step := range []struct {
		event, entry string
		served       int
	}{{audit.EventOCIManifestDeleted, deleted[0], 404}, {audit.EventOCIManifestRestored, restored[0], 200}} {
		var entry map[string]any
		must(t, json.Unmarshal([]byte(step.entry), &entry))
		if res := e.replayEvent(step.event, entry); res.Outcome != journal.Applied {
			t.Fatalf("%s: outcome %q: %s", step.event, res.Outcome, res.Detail)
		}
		if got := e.files(im.path()); got != step.served {
			t.Errorf("after the replay of %s the manifest answers %d, want %d", step.event, got, step.served)
		}
	}
	if e.files("app/_tags/latest") != 200 || e.tombstones(repoLocal) != 0 {
		t.Errorf("after the replay: the tag answers %d, %d tombstones", e.files("app/_tags/latest"), e.tombstones(repoLocal))
	}
	var entry map[string]any
	must(t, json.Unmarshal([]byte(restored[0]), &entry))
	if res := e.replayEvent(audit.EventOCIManifestRestored, entry); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("a second replay of the restore: %q", res.Outcome)
	}
}

// blob answers a pull of a blob of the image name by its digest from the repository through /v2/, with the error code of a refusal.
func (e *env) blob(repo, name string, d [32]byte) (int, string) {
	a := e.st.Do(e.r, "GET", "/v2/"+project+"/"+repo+"/"+name+"/blobs/"+dg(d), e.tokAdmin, nil)
	code := ""
	if a.Status != 200 {
		var body struct {
			Errors []struct{ Code string } `json:"errors"`
		}
		if json.Unmarshal(a.Body, &body) == nil && len(body.Errors) > 0 {
			code = body.Errors[0].Code
		}
	}
	return a.Status, code
}

// TestR_OCI_033_TheLayersOfAWithheldImageAreWithheldWithIt: after the replay withholds an image, a layer only it names answers the 404 of a
// missing blob on every route (/v2/, /files/, a virtual repository over the local one) and is not mounted into another name; a layer a
// kept image shares stays served; the reinstate serves the layer again at once (R-OCI-033, Q-OCI-278).
func TestR_OCI_033_TheLayersOfAWithheldImageAreWithheldWithIt(t *testing.T) {
	e := newEnv(t)
	const octets = "application/octet-stream"
	layer := e.put(repoLocal, "app/_blobs/"+dg(sha256Of("a layer only the withheld image names")), "a layer only the withheld image names", octets)
	shared := e.put(repoLocal, "app/_blobs/"+dg(sha256Of("a layer both images name")), "a layer both images name", octets)
	im := e.manifestOf(repoLocal, "app", `{"image":"withheld"}`, manifest, nil, "", ref{layer, "blob"}, ref{shared, "blob"})
	e.manifestOf(repoLocal, "app", `{"image":"kept"}`, manifest, nil, "", ref{shared, "blob"})
	served := func(what string, d [32]byte, want int, wantCode string) {
		t.Helper()
		if s, code := e.blob(repoLocal, "app", d); s != want || code != wantCode {
			t.Errorf("%s through /v2/: %d %q, want %d %q", what, s, code, want, wantCode)
		}
		if s := e.files("app/_blobs/" + dg(d)); s != want {
			t.Errorf("%s through /files/: %d, want %d", what, s, want)
		}
		if s, _ := e.blob(repoVirtual, "app", d); s != want {
			t.Errorf("%s through the virtual repository: %d, want %d", what, s, want)
		}
	}
	served("the layer before the replay", layer, 200, "")

	if res := e.replay(e.deletedEntry(repoLocal, im)); res.Outcome != journal.Applied {
		t.Fatalf("outcome %q: %s", res.Outcome, res.Detail)
	}
	served("the layer of the withheld image", layer, 404, "BLOB_UNKNOWN")
	served("the layer a kept image shares", shared, 200, "")
	t.Run("a mount into another name of the repository uploads instead", func(t *testing.T) {
		e := e.at(t)
		mount := func(d [32]byte) int {
			return e.st.Do(e.r, "POST", "/v2/"+project+"/"+repoLocal+"/copy/blobs/uploads/?mount="+dg(d)+"&from="+project+"/"+repoLocal+"/app", e.tokAdmin, nil).Status
		}
		if s := mount(shared); s != 201 {
			t.Fatalf("the mount of the shared layer: %d", s)
		}
		if s := mount(layer); s != 202 || e.itemCount(repoLocal, "copy/_blobs/"+dg(layer)) != 0 {
			t.Errorf("the mount of the withheld layer: %d, linked %d", s, e.itemCount(repoLocal, "copy/_blobs/"+dg(layer)))
		}
	})

	if _, err := e.store.Reinstate(context.Background(), ocidata.ReinstateInput{
		Project: project, Repository: repoLocal, Name: im.name, Digest: im.digest, Actor: audit.Actor{Kind: "system", Name: "admin-command"},
	}); err != nil {
		t.Fatal(err)
	}
	served("the layer of the reinstated image", layer, 200, "")
}
