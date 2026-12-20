//go:build integration

package npm

import (
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub/corpus"
)

// Downloads kept in sync (remote-curation.md R-CUR-027) against the integration stack and the counting npm upstream: a sync of the
// newest two versions of a package runs at once, runs again when it is due and queues only what is new and delivered, a run without
// news reads the package's document once and fetches nothing, and who may set one up and how many. The test makes the sync due by
// moving its next_run_at and runs the task remote-downloads-dispatch through the system tasks' API instead of waiting for the interval.
// Data: three tarballs of the stub's corpus and one the stub publishes, a few hundred bytes each.

const syncsPath = downloadsPath + "/download-syncs"

// syncRun waits until the sync's newest run is another than not and has ended with every row done, running the dispatch meanwhile;
// it answers that run.
func syncRun(t *testing.T, r *renv, rep *testenv.Replica, syncID, not string) map[string]any {
	t.Helper()
	var run map[string]any
	testenv.WaitFor(t, "the sync's run ended", 60*time.Second, func() bool {
		page := r.st.Do(rep, http.MethodGet, syncsPath, r.tokL, nil).JSON(t)
		items, _ := page["items"].([]any)
		for _, it := range items {
			sy := it.(map[string]any)
			if sy["id"] != syncID {
				continue
			}
			run, _ = sy["lastBulk"].(map[string]any)
		}
		if run == nil || run["id"] == not {
			r.runDispatch(rep)
			return false
		}
		rows, _ := run["rows"].(map[string]any)
		active := rows["waiting"] != nil || rows["running"] != nil
		if run["state"] == "expanding" || run["state"] == "queued" || active {
			r.runDispatch(rep)
			return false
		}
		return true
	})
	return run
}

func TestR_CUR_027_ASyncRunsAgainAndStoresWhatIsNewAndDelivered(t *testing.T) {
	r, rep := downloadsEnv(t)
	p := upstreamPackage(t, 3)
	key := testenv.DefaultProject + "/" + rRemote
	tarball := func(v string) string { return p.Name + "/-/" + corpus.TarballFile(p.Name, v) }

	a := r.st.Do(rep, http.MethodPost, syncsPath, r.tokL, map[string]any{"level": "package", "name": p.Name, "maxVersions": 2})
	if a.Status != http.StatusCreated {
		t.Fatalf("lead's sync: %d %s", a.Status, a.Body)
	}
	created := a.JSON(t)
	sy := created["sync"].(map[string]any)
	first := created["bulk"].(map[string]any)
	syncID := sy["id"].(string)
	if first["origin"] != "sync" || first["sync"] != syncID || sy["state"] != "active" || sy["nextRunAt"] == nil {
		t.Fatalf("the sync and its first run: %s", a.Body)
	}

	t.Run("the first run stores the newest two", func(t *testing.T) {
		r := r.at(t)
		run := syncRun(t, r, rep, syncID, "")
		if run["id"] != first["id"] || run["versionsQueued"] != float64(2) {
			t.Fatalf("the first run: %v", run)
		}
		for _, v := range newestReleases(p, 2) {
			if n := r.itemCount(rRemote, tarball(v)); n != 1 {
				t.Errorf("%s is stored %d times, want once", v, n)
			}
		}
		if n := r.st.Number(`SELECT count(*) FROM remote_download WHERE origin = 'sync' AND bulk_id = $1::uuid`, run["id"]); n != 2 {
			t.Errorf("%d rows of the origin sync, want 2", n)
		}
	})

	t.Run("the next run queues only the new version the rules deliver", func(t *testing.T) {
		r := r.at(t)
		for _, v := range []string{"99.0.0", "99.1.0"} {
			if err := r.stub.Publish(p.Name, v, nil); err != nil {
				t.Fatal(err)
			}
		}
		r.st.MustPutDeliveryRule(rep, r.tokL, key, testenv.VersionRule(p.Name, "99.1.0", "block"))
		r.st.WaitDelivered(t, rep, r.tokL, key, p.Name, "99.1.0", false)
		blocked := r.stub.Counts().Tarball(p.Name, corpus.TarballFile(p.Name, "99.1.0"))
		r.st.Exec(`UPDATE remote_download_syncs SET next_run_at = now()`)
		run := syncRun(t, r, rep, syncID, first["id"].(string))
		if run["versionsFound"] != float64(2) || run["versionsQueued"] != float64(1) || run["versionsRefused"] != float64(1) || run["startedBy"] != nil {
			t.Fatalf("the second run: %v, want two found, the new one queued, the blocked one refused, started by the system", run)
		}
		if n := r.itemCount(rRemote, tarball("99.0.0")); n != 1 {
			t.Errorf("the new version is stored %d times", n)
		}
		if n := r.stub.Counts().Tarball(p.Name, corpus.TarballFile(p.Name, "99.1.0")); n != blocked {
			t.Errorf("the blocked version's tarball was asked %d times", n-blocked)
		}
		if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'remote.download.started' AND actor_type = 'system' AND actor_name = 'download-sync'`); n != 1 {
			t.Errorf("%d events of the dispatch's run, want one with the actor system:download-sync", n)
		}
	})

	// The cost of a run that finds nothing new (R-CUR-027, Q-CUR-244): one read of the package's document for the expansion, no
	// version's document and no tarball.
	t.Run("a run without news reads the package's document once and fetches nothing", func(t *testing.T) {
		r := r.at(t)
		before := r.stub.Counts()
		docs, tarballs := before.Documents(p.Name), before.Tarballs(p.Name)
		prev := r.st.Do(rep, http.MethodGet, syncsPath, r.tokL, nil).JSON(t)["items"].([]any)[0].(map[string]any)["lastBulk"].(map[string]any)
		r.st.Exec(`UPDATE remote_download_syncs SET next_run_at = now()`)
		run := syncRun(t, r, rep, syncID, prev["id"].(string))
		after := r.stub.Counts()
		if run["versionsQueued"] != float64(0) || after.Documents(p.Name)-docs != 1 || after.Tarballs(p.Name) != tarballs {
			t.Fatalf("a run without news: %v; %d document reads, %d tarballs; want none queued, one read, no tarball",
				run, after.Documents(p.Name)-docs, after.Tarballs(p.Name)-tarballs)
		}
		t.Logf("a run without news asked the upstream: %d document request(s) of %s, %d of them conditional, %d tarball(s), %d request(s) in all",
			after.Documents(p.Name)-docs, p.Name, after.ConditionalDocuments(p.Name)-before.ConditionalDocuments(p.Name),
			after.Tarballs(p.Name)-tarballs, after.Total()-before.Total())
	})

	// A lowered interval applies at once: the settings write moves the next run of a sync whose next run lies further ahead than the new
	// interval after its last run, in its own transaction; a raised one moves nothing (R-CUR-027).
	t.Run("a lowered interval moves the next run forward at once", func(t *testing.T) {
		r := r.at(t)
		r.st.Exec(`UPDATE remote_download_syncs SET last_run_at = now(), next_run_at = now() + interval '1 day' WHERE id = $1`, syncID)
		patch := func(seconds int) {
			t.Helper()
			a := r.st.Do(rep, http.MethodPatch, downloadsPath, r.opsPAT, map[string]any{"remote": map[string]any{"syncs": map[string]any{"intervalSeconds": seconds}}},
				"If-Match", "*", "Content-Type", "application/merge-patch+json")
			if a.Status != http.StatusOK {
				t.Fatalf("PATCH intervalSeconds %d: %d %s", seconds, a.Status, a.Body)
			}
		}
		patch(600)
		if n := r.st.Number(`SELECT count(*) FROM remote_download_syncs WHERE id = $1 AND next_run_at <= last_run_at + interval '600 seconds'`, syncID); n != 1 {
			t.Fatal("the next run stays a day ahead after the interval was lowered to ten minutes")
		}
		patch(7200)
		if n := r.st.Number(`SELECT count(*) FROM remote_download_syncs WHERE id = $1 AND next_run_at <= last_run_at + interval '600 seconds'`, syncID); n != 1 {
			t.Fatal("a raised interval moved the next run")
		}
	})

	// A change of the bounds (Q-CUR-303): who makes it and against which revision, the refusals of the set-up, one run with the new
	// bounds and one event with the old and the new ones; the preview beside it does not name the sync as one that stands in the way.
	t.Run("the bounds are changed and a run with them starts at once", func(t *testing.T) {
		r := r.at(t)
		page := r.st.Do(rep, http.MethodGet, syncsPath, r.tokL, nil).JSON(t)
		cur := page["items"].([]any)[0].(map[string]any)
		tag := fmt.Sprintf(`"%.0f"`, cur["revision"])
		put := func(tok, id, match string, body map[string]any) testenv.Answer {
			t.Helper()
			var h []string
			if match != "" {
				h = []string{"If-Match", match}
			}
			return r.st.Do(rep, http.MethodPut, syncsPath+"/"+id, tok, body, h...)
		}
		bounds := cur["bounds"].(map[string]any)
		next := maps.Clone(bounds)
		next["fromVersion"], next["maxVersions"] = "99.0.0", 5
		next["toVersion"], next["toInclusive"] = "100.0.0", false
		over := maps.Clone(bounds)
		over["maxVersions"] = page["limits"].(map[string]any)["maxVersions"].(float64) + 1
		empty := maps.Clone(bounds)
		empty["fromVersion"], empty["toVersion"] = "2.0.0", "1.0.0"
		gone := "01234567-89ab-7def-8123-456789abcdef"
		for _, c := range []struct {
			name, tok, id, match string
			body                 map[string]any
			status               int
			pointer              string
		}{
			{"a reader", r.tokA, syncID, tag, next, http.StatusForbidden, ""},
			{"no revision named", r.tokL, syncID, "", next, http.StatusPreconditionRequired, ""},
			{"a stale revision", r.tokL, syncID, `"99"`, next, http.StatusPreconditionFailed, ""},
			{"a sync that is gone", r.tokL, gone, tag, next, http.StatusNotFound, ""},
			{"more versions than the installation allows", r.tokL, syncID, tag, over, http.StatusUnprocessableEntity, "/maxVersions"},
			{"a range that holds no version", r.tokL, syncID, tag, empty, http.StatusUnprocessableEntity, "/toVersion"},
			{"a bound left out", r.tokL, syncID, tag, map[string]any{"maxVersions": 1, "maxBytes": 1}, http.StatusUnprocessableEntity, "/includePrereleases"},
		} {
			a := put(c.tok, c.id, c.match, c.body)
			if a.Status != c.status || (c.pointer != "" && !strings.Contains(string(a.Body), `"`+c.pointer+`"`)) {
				t.Errorf("%s: %d %s, want %d at %q", c.name, a.Status, a.Body, c.status, c.pointer)
			}
		}
		preview := map[string]any{"level": "package", "name": p.Name, "fromVersion": "99.0.0", "maxVersions": 5, "sync": syncID}
		a := r.st.Do(rep, http.MethodPost, downloadsPath+"/downloads/preview", r.tokL, preview)
		if out := a.JSON(t); a.Status != http.StatusOK || out["versions"] != float64(2) || out["sync"].(map[string]any)["existing"] != nil {
			t.Errorf("the preview of the change: %d %s, want two versions and no sync in the way", a.Status, a.Body)
		}
		preview["sync"] = gone
		if a := r.st.Do(rep, http.MethodPost, downloadsPath+"/downloads/preview", r.tokL, preview); a.Status != http.StatusNotFound {
			t.Errorf("the preview of a change of a sync that is gone: %d %s, want 404", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, downloadsPath+"/downloads", r.tokL, preview); a.Status != http.StatusUnprocessableEntity {
			t.Errorf("a start that names a sync: %d %s, want 422", a.Status, a.Body)
		}

		events := func() int64 {
			return r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'remote.sync.updated'`)
		}
		if a := put(r.tokL, syncID, tag, bounds); a.Status != http.StatusOK || a.JSON(t)["bulk"] != nil || events() != 0 {
			t.Errorf("the sync's own bounds: %d %s, %d events, want no run and no event", a.Status, a.Body, events())
		}
		a = put(r.tokL, syncID, tag, next)
		if a.Status != http.StatusOK {
			t.Fatalf("the change: %d %s", a.Status, a.Body)
		}
		out := a.JSON(t)
		changed, bulk := out["sync"].(map[string]any), out["bulk"].(map[string]any)
		if changed["id"] != syncID || changed["createdAt"] != cur["createdAt"] || a.Header.Get("ETag") != fmt.Sprintf(`"%.0f"`, changed["revision"]) ||
			a.Header.Get("ETag") == tag || !reflect.DeepEqual(bulk["bounds"], changed["bounds"]) || bulk["startedBy"] == nil {
			t.Fatalf("the change: %s, want the same sync with a new revision and a run of the person with the new bounds", a.Body)
		}
		if b := changed["bounds"].(map[string]any); b["fromVersion"] != "99.0.0" || b["toVersion"] != "100.0.0" || b["toInclusive"] != false {
			t.Errorf("the bounds after the change: %v, want from 99.0.0, below 100.0.0", b)
		}
		if run := syncRun(t, r, rep, syncID, cur["lastBulk"].(map[string]any)["id"].(string)); run["id"] != bulk["id"] || run["versionsFound"] != float64(2) {
			t.Fatalf("the run of the change: %v, want the two versions from 99.0.0", run)
		}
		if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'remote.sync.updated' AND details->'before'->>'fromVersion' IS NULL
			AND details->'after'->>'fromVersion' = '99.0.0' AND details->'after'->>'maxVersions' = '5'`); n != 1 {
			t.Errorf("%d events with the old and the new bounds, want one", n)
		}
	})

	// Who and how many (R-CUR-005, Q-CUR-241, Q-CUR-248): a reader is refused, one sync per subject, at most
	// proxy.downloads.max_syncs_per_repository (2 in this environment).
	t.Run("who sets up a sync and how many", func(t *testing.T) {
		r := r.at(t)
		body := map[string]any{"level": "package", "name": p.Name}
		if a := r.st.Do(rep, http.MethodPost, syncsPath, r.tokA, body); a.Status != http.StatusForbidden {
			t.Errorf("a reader's sync: %d %s, want 403", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, syncsPath, r.tokL, body); a.Status != http.StatusConflict || a.JSON(t)["sync"] != syncID {
			t.Errorf("a second sync of the subject: %d %s, want 409 naming the first", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, syncsPath, r.tokL, map[string]any{"level": "version", "name": p.Name, "version": "99.0.0"}); a.Status != http.StatusUnprocessableEntity {
			t.Errorf("a sync of one version: %d %s, want 422 at /level", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, syncsPath, r.tokL, map[string]any{"level": "package", "name": "acme-other"}); a.Status != http.StatusCreated {
			t.Fatalf("the second sync: %d %s", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, syncsPath, r.tokL, map[string]any{"level": "package", "name": "acme-third"}); a.Status != http.StatusUnprocessableEntity ||
			a.JSON(t)["code"] != "too_many_syncs" {
			t.Errorf("the third sync of max 2: %d %s, want 422 too_many_syncs", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, syncsPath+"/"+syncID+"/pause", r.tokA, nil); a.Status != http.StatusForbidden {
			t.Errorf("a reader's pause: %d %s", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodPost, syncsPath+"/"+syncID+"/pause", r.tokL, nil); a.Status != http.StatusOK || a.JSON(t)["state"] != "paused" {
			t.Errorf("lead's pause: %d %s", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodDelete, syncsPath+"/"+syncID, r.tokL, nil); a.Status != http.StatusNoContent {
			t.Errorf("lead's removal: %d %s", a.Status, a.Body)
		}
		if n := r.st.Number(`SELECT count(*) FROM remote_download_bulks WHERE origin = 'sync' AND sync_id IS NULL`); n != 4 {
			t.Errorf("%d runs of the removed sync stay as bulks, want 4", n)
		}
	})
}
