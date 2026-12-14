//go:build integration

package npm

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	_ "github.com/guided-traffic/quader/internal/formatdata/npm" // the replay handlers of npm's journaled events
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_STOR_023_ARestoredNpmVersionIsListedAgain: a version deleted into the trash can and restored by its deletion's id is listed by
// the package document again, its tarball is served, and the tombstone its deletion wrote is lifted (R-NPM-008), over HTTP against the
// whole application, without the npm client. Integration, area npm, one publish of a few hundred bytes; about one second beside the
// replica's start.
func TestR_STOR_023_ARestoredNpmVersionIsListedAgain(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.4.0"})
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "widget", Version: "1.5.0"})
	listed := func() map[string]any {
		t.Helper()
		doc := e.get(a, "npm-local", "widget", e.tokA)
		var body struct {
			Versions map[string]any `json:"versions"`
		}
		if doc.Status != 200 || json.Unmarshal(doc.Body, &body) != nil {
			t.Fatalf("the package document: %d %s", doc.Status, doc.Body)
		}
		return body.Versions
	}

	if ans := e.st.Do(a, "DELETE", "/files/it/npm-local/widget/-/widget-1.4.0.tgz", e.tokA, nil); ans.Status != 204 {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	if _, ok := listed()["1.4.0"]; ok || e.tombstones("npm-local", "widget") != 1 {
		t.Fatalf("after the delete: listed %v, %d tombstones", listed(), e.tombstones("npm-local", "widget"))
	}
	ans := e.st.Do(a, "GET", "/api/v1/trash-can/operations?repository=it/npm-local", e.tokA, nil)
	var ops struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	if ans.Status != 200 || json.Unmarshal(ans.Body, &ops) != nil || len(ops.Items) != 1 {
		t.Fatalf("the trash can's deletions: %d %s", ans.Status, ans.Body)
	}
	if ans := e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokC, map[string]any{"operationId": ops.Items[0].ID}); ans.Status != 403 {
		t.Errorf("a reader's restore answered %d %s", ans.Status, ans.Body)
	}
	ans = e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": ops.Items[0].ID})
	var res struct {
		Restored, Skipped int
	}
	if ans.Status != 200 || json.Unmarshal(ans.Body, &res) != nil || res.Restored == 0 || res.Skipped != 0 {
		t.Fatalf("restore: %d %s", ans.Status, ans.Body)
	}
	if _, ok := listed()["1.4.0"]; !ok {
		t.Errorf("the package document lists %v after the restore", listed())
	}
	if n := e.tombstones("npm-local", "widget"); n != 0 {
		t.Errorf("%d tombstones after the restore", n)
	}
	if got := e.get(a, "npm-local", "widget/-/widget-1.4.0.tgz", e.tokA); got.Status != 200 {
		t.Errorf("the restored tarball answers %d", got.Status)
	}
	if n := e.versions("npm-local", "widget"); n != 2 {
		t.Errorf("%d live versions, want 2", n)
	}
}

// TestR_STOR_023_ARestoredNpmVersionStaysServedAfterABackupsReplay: a version deleted into the trash can and restored from it journals
// both (Q-STOR-777); a backup restore from before the deletion replays the deletion, which withholds the version by a journal tombstone,
// and then the restore, which lifts it for the same integrity, so the version is listed and served as it was.
// Integration, area npm, one publish of a few hundred bytes; about one second beside the replica's start.
func TestR_STOR_023_ARestoredNpmVersionStaysServedAfterABackupsReplay(t *testing.T) {
	e := newEnv(t)
	a := e.replica("web-a")
	e.mustPublish(a, "npm-local", e.tokA, pkg{Name: "gadget", Version: "1.0.0"})
	if ans := e.st.Do(a, "DELETE", "/files/it/npm-local/gadget/-/gadget-1.0.0.tgz", e.tokA, nil); ans.Status != 204 {
		t.Fatalf("delete: %d %s", ans.Status, ans.Body)
	}
	op := e.st.Text(`SELECT t.id::text FROM trash_operations t JOIN repositories r ON r.id = t.repo_id WHERE r.key = 'npm-local'`)
	if ans := e.st.Do(a, "POST", "/api/v1/trash-can/restorations", e.tokA, map[string]any{"operationId": op}); ans.Status != 200 {
		t.Fatalf("restore: %d %s", ans.Status, ans.Body)
	}
	entry := func(event string) string {
		t.Helper()
		if n := e.st.Number(`SELECT count(*) FROM revocation_outbox WHERE event = $1`, event); n != 1 {
			t.Fatalf("%d journal entries of %s, want one", n, event)
		}
		return e.st.Text(`SELECT entry::text FROM revocation_outbox WHERE event = $1`, event)
	}
	unpublished, restored := entry(audit.EventNPMUnpublish), entry(audit.EventNPMVersionRestored)
	// The backup from before the deletion holds the version as it is live now: the replay runs both entries in their order.
	for _, step := range []struct {
		event, entry string
		tombstones   int64
		served       int
	}{{audit.EventNPMUnpublish, unpublished, 1, 404}, {audit.EventNPMVersionRestored, restored, 0, 200}} {
		if res := e.st.Replay(step.event, step.entry); res.Outcome != journal.Applied {
			t.Fatalf("%s: outcome %q: %s", step.event, res.Outcome, res.Detail)
		}
		if n, got := e.tombstones("npm-local", "gadget"), e.get(a, "npm-local", "gadget/-/gadget-1.0.0.tgz", e.tokA).Status; n != step.tombstones || got != step.served {
			t.Errorf("after the replay of %s: %d tombstones, the tarball answers %d; want %d and %d", step.event, n, got, step.tombstones, step.served)
		}
	}
	var doc struct {
		DistTags map[string]string `json:"dist-tags"`
	}
	if ans := e.get(a, "npm-local", "gadget", e.tokA); ans.Status != 200 || json.Unmarshal(ans.Body, &doc) != nil || doc.DistTags["latest"] != "1.0.0" {
		t.Errorf("the package document after the replay: %d %s", ans.Status, ans.Body)
	}
	if res := e.st.Replay(audit.EventNPMVersionRestored, restored); res.Outcome != journal.AlreadyInEffect {
		t.Errorf("a second replay of the restore: %q", res.Outcome)
	}
}
