//go:build integration

package ocilocal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	ocidata "github.com/guided-traffic/quader/internal/formatdata/oci"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/remotecache"
	"github.com/guided-traffic/quader/internal/remotecuration/retention"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The untagged-manifest retention of oci-sweep (R-OCI-018), the discard of what an examination alone fetched (Q-CUR-140) and the task
// remote-cache-cleanup (R-STOR-045), against PostgreSQL and the item store of a running replica. Bytes of data; the clock is the
// sweeper's, and ages are set by SQL. About 3 s in all.

const days = 24 * time.Hour

// untaggedSweeper is a sweeper with the manifest phase and a 90-day installation value; now is its clock.
func (e *env) untaggedSweeper(now func() time.Time) *ocidata.Sweeper {
	return e.untaggedSweeperPast(now, "")
}

// untaggedSweeperPast is untaggedSweeper whose removals of a manifest of the name broken fail, as a fault in a format's hook does; "" is none.
func (e *env) untaggedSweeperPast(now func() time.Time, broken string) *ocidata.Sweeper {
	e.t.Helper()
	sw, err := ocidata.NewSweeper(ocidata.SweepOptions{
		Store: e.store, DB: e.db, Grace: 24 * time.Hour, Now: now,
		Items: func() layersweep.Remover { return brokenName{Remover: e.r.App.Items(), name: broken} },
		Retention: func(context.Context) (ocidata.UntaggedRetention, error) {
			return ocidata.UntaggedRetention{Days: 90}, nil
		},
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return sw
}

type brokenName struct {
	layersweep.Remover
	name string
}

func (b brokenName) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if b.name != "" && strings.HasPrefix(spec.Paths[0], b.name+"/_manifests/") {
		return errors.New("the format's rows are broken")
	}
	return b.Remover.RemoveIn(ctx, tx, spec)
}

// markedLongAgo sets the mark of the manifests back by d, as a sweep that ran then would have left it.
func (e *env) markedLongAgo(repo string, d time.Duration, ims ...image) {
	e.t.Helper()
	for _, im := range ims {
		e.st.Exec(`UPDATE oci_manifests SET unreachable_since = now() - make_interval(secs => $4) WHERE repo_id = $1 AND name = $2 AND digest = $3`,
			e.repoID(repo), im.name, im.digest[:], d.Seconds())
	}
}

// pulled records a pull by digest of the manifest d ago.
func (e *env) pulled(repo string, d time.Duration, path string) {
	e.t.Helper()
	e.st.Exec(`INSERT INTO item_download_stats (item_id, downloads, last_download_at)
		SELECT id, 1, now() - make_interval(secs => $3) FROM items WHERE repo_id = $1 AND path = $2
		ON CONFLICT (item_id) DO UPDATE SET downloads = item_download_stats.downloads + 1, last_download_at = EXCLUDED.last_download_at`,
		e.repoID(repo), path, d.Seconds())
}

func (e *env) marked(repo string, im image) bool {
	return e.st.Number(`SELECT count(*) FROM oci_manifests WHERE repo_id = $1 AND name = $2 AND digest = $3 AND unreachable_since IS NOT NULL`,
		e.repoID(repo), im.name, im.digest[:]) == 1
}

// TestR_OCI_018_AnUntaggedImageGoesAfterTheWindowUnlessPulledByDigest: a manifest no tag reaches is marked by the first sweep and
// removed by a sweep once its mark and its last pull by digest are both older than the window, through the item store with the event
// oci.manifest.deleted, and its layer goes in the blob phase of the same run; a manifest pulled by digest within the window stays, a
// tagged one is never marked, a tag pushed again clears the mark, a dry run changes nothing, a repository's own value wins, and the
// installation's value is an administrator's setting.
func TestR_OCI_018_AnUntaggedImageGoesAfterTheWindowUnlessPulledByDigest(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	image3 := func(repo, name, tag, body, layer string) image {
		lp := blobPath(name, layer)
		e.put(repo, lp, layer, "application/octet-stream")
		im := e.manifestOf(repo, name, body, manifest, nil, "", ref{sha256Of(layer), "blob"})
		// The package row a push of a manifest makes (its commit hook locks it first, R-OCI-007); the sweep removes under its lock.
		e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, e.repoID(repo), name)
		if tag != "" {
			e.tag(repo, name, tag, body)
		}
		e.age(repo, 100*days, lp, im.path())
		return im
	}
	tagged := image3(repoLocal, "app", "1.0", `{"build":1}`, "layer of the tagged build")
	dropped := image3(repoLocal, "app", "", `{"build":2}`, "layer of the dropped build")
	inUse := image3(repoLocal, "app", "", `{"build":3}`, "layer of a build a node pulls by digest")
	ownValue := image3(repoRelease, "app", "", `{"build":4}`, "layer of a release build")
	e.pulled(repoLocal, 10*days, inUse.path())

	first, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{})
	must(t, err)
	if first.ManifestsMarked != 3 || first.ManifestsRemoved != 0 || e.marked(repoLocal, tagged) {
		t.Fatalf("first run %+v: want the three untagged manifests marked, nothing removed, the tagged one unmarked", first)
	}

	e.markedLongAgo(repoLocal, 100*days, dropped, inUse)
	e.markedLongAgo(repoRelease, 100*days, ownValue)
	dry, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{DryRun: true})
	must(t, err)
	if !dry.DryRun || dry.ManifestsRemoved != 1 || dry.ManifestsKept != 1 || e.itemCount(repoLocal, dropped.path()) != 1 {
		t.Fatalf("dry run %+v: want one to remove, one kept, nothing changed", dry)
	}

	res, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{})
	must(t, err)
	if res.ManifestsRemoved != 1 || res.ManifestsKept != 1 {
		t.Fatalf("%+v: want the dropped build removed, the pulled one kept", res)
	}
	for _, c := range []struct {
		repo, path string
		want       int64
	}{
		{repoLocal, dropped.path(), 0},
		{repoLocal, blobPath("app", "layer of the dropped build"), 0}, // the blob phase of the same run
		{repoLocal, inUse.path(), 1},
		{repoLocal, tagged.path(), 1},
		{repoLocal, blobPath("app", "layer of the tagged build"), 1},
		{repoRelease, ownValue.path(), 1}, // 200 days of its own
	} {
		if got := e.itemCount(c.repo, c.path); got != c.want {
			t.Errorf("%s/%s: %d items, want %d", c.repo, c.path, got, c.want)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'oci.manifest.deleted' AND actor_type = 'system' AND actor_name = 'removal'`); n != 1 {
		t.Errorf("%d oci.manifest.deleted by the system, want 1", n)
	}

	t.Run("a tag pushed again clears the mark", func(t *testing.T) {
		e := e.at(t)
		e.tag(repoLocal, "app", "hotfix", `{"build":3}`)
		_, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{})
		must(t, err)
		if e.marked(repoLocal, inUse) {
			t.Error("the mark of a manifest a tag names again stayed")
		}
	})
	t.Run("the repository's own value counts", func(t *testing.T) {
		e := e.at(t)
		later := func() time.Time { return time.Now().Add(101 * days) }
		res, err := e.untaggedSweeper(later).Sweep(ctx, ocidata.SweepArgs{})
		must(t, err)
		if res.ManifestsRemoved != 1 || e.itemCount(repoRelease, ownValue.path()) != 0 {
			t.Fatalf("%+v: 201 days after its mark the release build is past its repository's 200 days", res)
		}
	})
	t.Run("the installation's value is an administrator's setting", func(t *testing.T) {
		e := e.at(t)
		// GET and PUT /api/v1/settings/oci read and write it, 90 days until changed, 1 to 3650 days, audited when it changes; the
		// sweep reads what is stored.
		get := e.st.Do(e.r, "GET", "/api/v1/settings/oci", e.tokAdmin, nil)
		if get.Status != 200 || !strings.Contains(string(get.Body), `"untaggedManifestRetentionDays":90`) || !strings.Contains(string(get.Body), `"declared":false`) {
			t.Fatalf("GET: %d %s", get.Status, get.Body)
		}
		for _, days := range []int{0, 3651} {
			if a := e.st.Do(e.r, "PUT", "/api/v1/settings/oci", e.tokAdmin, map[string]any{"untaggedManifestRetentionDays": days}); a.Status != 422 {
				t.Errorf("PUT %d: %d %s", days, a.Status, a.Body)
			}
		}
		put := e.st.Do(e.r, "PUT", "/api/v1/settings/oci", e.tokAdmin, map[string]any{"untaggedManifestRetentionDays": 14})
		if put.Status != 200 || !strings.Contains(string(put.Body), `"untaggedManifestRetentionDays":14`) {
			t.Fatalf("PUT: %d %s", put.Status, put.Body)
		}
		got, err := e.store.UntaggedRetention(context.Background())
		if err != nil || got.Days != 14 || got.Declared {
			t.Fatalf("the sweep reads %+v (%v)", got, err)
		}
		details := e.st.Text(`SELECT details::text FROM audit_event WHERE action = 'oci.settings.changed'`)
		var d struct {
			U struct{ From, To int } `json:"untaggedManifestRetentionDays"`
		}
		if err := json.Unmarshal([]byte(details), &d); err != nil || d.U.From != 90 || d.U.To != 14 {
			t.Errorf("oci.settings.changed %s", details)
		}
	})
	t.Run("a changed retention holds for the next removal", func(t *testing.T) {
		e := e.at(t)
		aChangedRetentionHoldsForTheNextRemoval(t, e)
	})
}

// aChangedRetentionHoldsForTheNextRemoval: a save of the repository's own retention, and one of the installation's where the
// repository sets none, made while a run removes an untagged image waits for that removal and holds for the next one: the run, which removes
// one root per transaction here, removes nothing more in the repository, neither of the same name nor of the next, and names it under
// held. The installation's is the first save there is. Six manifests of a few bytes.
func aChangedRetentionHoldsForTheNextRemoval(t *testing.T, e *env) {
	installation := func(t *testing.T, e *env, days int) {
		t.Helper()
		if a := e.st.Do(e.r, "PUT", "/api/v1/settings/oci", e.tokAdmin, map[string]any{"untaggedManifestRetentionDays": days}); a.Status != 200 {
			t.Fatalf("an installation's retention of %d days: %d %s", days, a.Status, a.Body)
		}
	}
	sweep := func(args ocidata.SweepArgs, open func() error) (ocidata.SweepResult, error) {
		sw, err := ocidata.NewSweeper(ocidata.SweepOptions{
			Store: e.store, DB: e.db, Grace: 24 * time.Hour, Retention: e.store.UntaggedRetention, Roots: 1,
			Items: func() layersweep.Remover { return openRemoval{Remover: e.r.App.Items(), open: open} },
		})
		if err != nil {
			return ocidata.SweepResult{}, err
		}
		return sw.Sweep(context.Background(), args)
	}
	run := func(open func() error) (ocidata.SweepResult, error) { return sweep(ocidata.SweepArgs{}, open) }
	// Nothing saved yet: the default's 90 days count. A dry run stores nothing.
	const saved = `SELECT count(*) FROM system_state WHERE key = 'oci_untagged_manifest_retention'`
	e.st.Exec(`DELETE FROM system_state WHERE key = 'oci_untagged_manifest_retention'`)
	if _, err := sweep(ocidata.SweepArgs{DryRun: true}, func() error { return errors.New("a dry run removes nothing") }); err != nil || e.st.Number(saved) != 0 {
		t.Fatalf("a dry run: %v, %d stored values, want none", err, e.st.Number(saved))
	}
	for _, c := range []struct {
		name, repo string
		waiting    func() (int64, error)
		save       func(t *testing.T, e *env)
	}{
		{"the repository's own", repoLocal, testenv.SettingsSaves(e.st, testenv.DefaultProject, repoLocal), func(t *testing.T, e *env) {
			if a := e.st.Do(e.r, "PATCH", "/api/v1/projects/"+project+"/repositories/"+repoLocal, e.tokAdmin,
				map[string]any{"oci": map[string]any{"untaggedManifestRetentionDays": 200}},
				"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != 200 {
				t.Fatalf("PATCH: %d %s", a.Status, a.Body)
			}
		}},
		{"the installation's", repoOther, func() (int64, error) {
			return e.st.TryNumber(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
				AND query LIKE '%SystemStateLock%'`)
		}, func(t *testing.T, e *env) { installation(t, e, 200) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			var ims []image
			for _, name := range []string{"kept-1", "kept-1", "kept-2"} {
				im := e.manifestOf(c.repo, name, fmt.Sprintf(`{"build":%d}`, len(ims)), manifest, nil, "")
				e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, e.repoID(c.repo), name)
				e.age(c.repo, 100*days, im.path())
				ims = append(ims, im)
			}
			e.markedLongAgo(c.repo, 100*days, ims...)
			res, err := testenv.SaveDuring(t, c.waiting, func() { c.save(t, e) }, run)
			must(t, err)
			left := 0
			for _, im := range ims {
				left += int(e.itemCount(c.repo, im.path()))
			}
			if res.ManifestsRemoved != 1 || left != 2 {
				t.Errorf("%+v, %d images left: want the one removed whose removal the save waited for", res, left)
			}
			if len(res.Held) != 1 || res.Held[0] != (layersweep.HeldRepository{Repository: project + "/" + c.repo, Reason: jobs.RetentionChanged}) {
				t.Errorf("held %+v: want the repository with its changed retention", res.Held)
			}
		})
	}
	t.Run("a save that waits too long says for what", func(t *testing.T) {
		e := e.at(t)
		testenv.HoldLocks(t, e.st.Database(), `SELECT 1 FROM quader.system_state WHERE key = 'oci_untagged_manifest_retention' FOR SHARE`)
		_, err := e.store.SetUntaggedRetention(meta.WithStatementTimeout(context.Background(), 200*time.Millisecond), audit.Actor{Kind: "system", Name: "it"}, audit.Source{}, 30)
		var answer *errs.Error
		if !errors.As(err, &answer) || answer.Kind != errs.Unavailable || answer.Code != errs.CodeChangeInProgress || answer.Extensions["waitedFor"] != "oci_settings" {
			t.Errorf("%v: want change_in_progress for the setting", err)
		}
		if got, err := e.store.UntaggedRetention(context.Background()); err != nil || got.Days != 200 {
			t.Errorf("the refused save left %+v, %v: want the 200 days saved before", got, err)
		}
	})
}

// openRemoval calls open in the transaction of each removal, before it.
type openRemoval struct {
	layersweep.Remover
	open func() error
}

func (o openRemoval) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if err := o.open(); err != nil {
		return err
	}
	return o.Remover.RemoveIn(ctx, tx, spec)
}

// TestR_OCI_018_ANameThatFailsKeepsNoOtherFromTheSweep: two names each hold an untagged image past its window and a layer no manifest names.
// The first name's image cannot be removed: the run removes the second's and, in its second phase, both layers; it fails and names the
// first. A repository whose row, written around the service, holds a window that is no plain integer keeps none from the sweep either: the
// installation's window counts for it. Bytes of data.
func TestR_OCI_018_ANameThatFailsKeepsNoOtherFromTheSweep(t *testing.T) {
	e := newEnv(t)
	e.st.Repository("oci-odd-window", "local", "oci", `{"oci":{"untaggedManifestRetentionDays":7.0}}`)
	push := func(name string) image {
		im := e.manifestOf(repoLocal, name, `{"of":"`+name+`"}`, manifest, nil, "")
		e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, e.repoID(repoLocal), name)
		e.age(repoLocal, 100*days, im.path())
		return im
	}
	first, second := push("fails-1"), push("fails-2")
	_, err := e.untaggedSweeper(nil).Sweep(t.Context(), ocidata.SweepArgs{})
	must(t, err)
	e.markedLongAgo(repoLocal, 100*days, first, second)
	for _, name := range []string{"fails-1", "fails-2"} {
		e.put(repoLocal, blobPath(name, "a layer of "+name), "a layer of "+name, "application/octet-stream")
		e.age(repoLocal, 100*days, blobPath(name, "a layer of "+name))
	}
	res, err := e.untaggedSweeperPast(nil, "fails-1").Sweep(t.Context(), ocidata.SweepArgs{})
	if err == nil || !strings.Contains(err.Error(), "fails-1: ") || strings.Contains(err.Error(), "fails-2") {
		t.Errorf("the run's error: %v", err)
	}
	if e.itemCount(repoLocal, first.path()) != 1 || e.itemCount(repoLocal, second.path()) != 0 ||
		e.itemCount(repoLocal, blobPath("fails-1", "a layer of fails-1"))+e.itemCount(repoLocal, blobPath("fails-2", "a layer of fails-2")) != 0 {
		t.Errorf("%+v: want the first image left alone", res)
	}
}

// TestR_OCI_018_WhatTheTrashHoldsIsReachable: a tag in the trash still reaches its manifest, and a manifest in the trash is neither marked
// nor removed by the sweep, nor is a layer it alone names: the trash keeps the rows, and the restore must find the image whole until its
// entry leaves the trash (storage.md Q-STOR-744). While deletions are paused neither phase removes anything (R-HA-025). The trash is set by
// SQL, as the trash of a removal leaves the items. Bytes of data.
func TestR_OCI_018_WhatTheTrashHoldsIsReachable(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const name = "trashed"
	trash := func(path string) {
		e.st.Exec(`UPDATE items SET trashed_at = now() WHERE repo_id = $1 AND path = $2 AND trashed_at IS NULL`, e.repoID(repoLocal), path)
	}
	push := func(body string, refs ...ref) image {
		im := e.manifestOf(repoLocal, name, body, manifest, nil, "", refs...)
		e.st.Exec(`INSERT INTO packages (repo_id, name, display_name) VALUES ($1, $2, $2) ON CONFLICT DO NOTHING`, e.repoID(repoLocal), name)
		e.age(repoLocal, 100*days, im.path())
		return im
	}
	viaTrashedTag := push(`{"build":"a trashed tag names it"}`)
	e.tag(repoLocal, name, "1.0", `{"build":"a trashed tag names it"}`)
	trash(name + "/_tags/1.0")
	held, loose := "a layer the trashed image names", "a layer no image names"
	for _, l := range []string{held, loose} {
		e.put(repoLocal, blobPath(name, l), l, "application/octet-stream")
		e.age(repoLocal, 100*days, blobPath(name, l))
	}
	inTrash := push(`{"build":"in the trash"}`, ref{sha256Of(held), "blob"})
	trash(inTrash.path())
	untagged := push(`{"build":"untagged"}`)

	first, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{})
	must(t, err)
	if first.ManifestsMarked != 1 || !e.marked(repoLocal, untagged) || e.marked(repoLocal, viaTrashedTag) || e.marked(repoLocal, inTrash) {
		t.Fatalf("first run %+v: want the untagged live manifest marked and neither manifest the trash holds", first)
	}
	if first.Removed != 1 || e.itemCount(repoLocal, blobPath(name, held)) != 1 || e.itemCount(repoLocal, blobPath(name, loose)) != 0 {
		t.Errorf("first run %+v: want the layer no image names removed and the trashed image's kept", first)
	}
	// A mark from before the trash took the items is cleared, not acted on.
	e.markedLongAgo(repoLocal, 100*days, viaTrashedTag, inTrash, untagged)
	e.st.Exec(`INSERT INTO system_state (key, value) VALUES ('deletions_paused_at', '"2026-12-22T00:00:00Z"') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	paused, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{})
	e.st.Exec(`DELETE FROM system_state WHERE key = 'deletions_paused_at'`)
	must(t, err)
	if !paused.Paused || paused.ManifestsRemoved != 0 || e.itemCount(repoLocal, untagged.path()) != 1 {
		t.Errorf("while deletions are paused %+v: want nothing removed", paused)
	}
	res, err := e.untaggedSweeper(nil).Sweep(ctx, ocidata.SweepArgs{})
	must(t, err)
	if res.ManifestsRemoved != 1 || e.itemCount(repoLocal, untagged.path()) != 0 {
		t.Errorf("%+v: want the untagged live manifest removed", res)
	}
	if e.marked(repoLocal, viaTrashedTag) || e.marked(repoLocal, inTrash) {
		t.Error("the mark of a manifest the trash holds stayed")
	}
	if n := e.st.Number(`SELECT count(*) FROM oci_manifests WHERE repo_id = $1 AND name = $2 AND digest = ANY($3)`,
		e.repoID(repoLocal), name, [][]byte{viaTrashedTag.digest[:], inTrash.digest[:]}); n != 2 {
		t.Errorf("%d rows of the manifests the trash holds, want 2", n)
	}
}

// TestH_1842_ADiscardTakesWhatOnlyTheExaminationFetched: the discard of an examined OCI tag removes the manifest and the layer only its
// examination fetched, and keeps a layer another stored tag's image shares and a layer a client downloaded (Q-CUR-140, R-CUR-016).
func TestH_1842_ADiscardTakesWhatOnlyTheExaminationFetched(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	id := e.repoID(repoExam)
	own, shared, used := "layer only the examined image has", "layer two images share", "layer a client pulled"
	for _, l := range []string{own, shared, used} {
		e.put(repoExam, blobPath("app", l), l, "application/octet-stream")
	}
	bad := e.manifestOf(repoExam, "app", `{"examined":1}`, manifest, nil, "", ref{sha256Of(own), "blob"}, ref{sha256Of(shared), "blob"}, ref{sha256Of(used), "blob"})
	kept := e.manifestOf(repoExam, "app", `{"stable":1}`, manifest, nil, "", ref{sha256Of(shared), "blob"})
	for tag, im := range map[string]image{"bad": bad, "stable": kept} {
		e.st.Exec(`INSERT INTO remote_cache_entries (repo_id, path, kind, blob_sha256, upstream_url, fetched_at, validated_at, expires_at, last_used_at)
			VALUES ($1, $2, 'metadata', $3, 'https://registry.example/', now(), now(), now() + interval '1 hour', now())`,
			id, "app/_tags/"+tag, im.digest[:])
	}
	e.pulled(repoExam, time.Hour, blobPath("app", used))
	files := []string{bad.path(), blobPath("app", own), blobPath("app", shared), blobPath("app", used)}
	e.st.Exec(`INSERT INTO remote_examinations (repo_id, name, version, files) VALUES ($1, 'app', 'bad', $2)`, id, files)

	repo, err := e.r.App.Repositories().ByName(ctx, qname.Repo{Project: project, Key: repoExam})
	must(t, err)
	f := oci.New()
	svc, err := retention.New(retention.Options{
		Runner: e.db, Recorder: e.events, Remover: e.r.App.Items(), Repos: e.r.App.Repositories(),
		Classify: func(_ repository.Repository, path string) (string, string, bool) {
			info := f.Classify(formats.Path{Path: path})
			return info.Package, info.Version, info.VersionInRow
		},
		Leftovers: func(ctx context.Context, tx meta.Tx, repo repository.Repository, name string, versions, paths []string) ([]string, error) {
			return e.store.ExaminationLeftovers(ctx, tx, repo.NumericID(), name, versions, paths)
		},
	})
	must(t, err)
	out, err := svc.Discard(ctx, repo, retention.Caller{Actor: audit.Actor{Kind: "system", Name: "test"}}, retention.Subject{Name: "app", Version: "bad"}, retention.CausePerson)
	must(t, err)
	if out.Files != 2 {
		t.Errorf("discarded %+v, want the examined manifest and its own layer", out)
	}
	for path, want := range map[string]int64{
		bad.path(): 0, blobPath("app", own): 0, blobPath("app", shared): 1, blobPath("app", used): 1, kept.path(): 1,
	} {
		if got := e.itemCount(repoExam, path); got != want {
			t.Errorf("%s: %d items, want %d", path, got, want)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM oci_manifests WHERE repo_id = $1 AND digest = $2`, id, bad.digest[:]); n != 0 {
		t.Error("the examined manifest's row stayed")
	}
}

// TestR_STOR_045_TheCacheCleanupRemovesWhatNoClientUsedForTheRepositorysPeriod: a cached file of a remote with a 48-hour period that
// was fetched and not downloaded for longer goes, through the item store with the task's actor; one downloaded within the period, a fresh
// one, the layer that is the image scanning's database in use, a file an examination row names (R-CUR-016) and every file of a remote
// without a period stay; an allowing rule created within the period is a use of the repository's files.
func TestR_STOR_045_TheCacheCleanupRemovesWhatNoClientUsedForTheRepositorysPeriod(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	put := func(repo, body string, age time.Duration) string {
		p := blobPath("library/app", body)
		e.put(repo, p, body, "application/octet-stream")
		e.age(repo, age, p)
		return p
	}
	unused := put(repoUnused, "unused for three days", 72*time.Hour)
	downloaded := put(repoUnused, "fetched three days ago, pulled yesterday", 72*time.Hour)
	e.pulled(repoUnused, 24*time.Hour, downloaded)
	fresh := put(repoUnused, "fetched an hour ago", time.Hour)
	database := put(repoUnused, "the scanning's database layer", 72*time.Hour)
	inUse := sha256Of("the scanning's database layer")
	e.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, etag, archive_sha256) VALUES ('trivy', 'OCI', 'complete', $1, $2)
		ON CONFLICT DO NOTHING`, dg(inUse), inUse[:])
	keeps := put(repoCache, "a remote without a period keeps it", 72*time.Hour)
	examined := put(repoUnused, "fetched for examination three days ago", 72*time.Hour)
	e.st.Exec(`INSERT INTO remote_examinations (repo_id, name, version, files) VALUES ($1, 'library/app', '1.0', $2)`, e.repoID(repoUnused), []string{examined})

	c, err := remotecache.New(remotecache.Options{
		DB: e.db, Repos: e.r.App.Repositories(), Items: func() remotecache.Remover { return e.r.App.Items() },
		Documents: e.r.App.DocumentRows,
	})
	must(t, err)
	res, err := c.Clean(ctx, remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
	must(t, err)
	if res.Removed != 1 || res.Repositories != 1 {
		t.Fatalf("%+v: want one file removed in the one remote with a period", res)
	}
	for c, want := range map[[2]string]int64{
		{repoUnused, unused}: 0, {repoUnused, downloaded}: 1, {repoUnused, fresh}: 1, {repoUnused, database}: 1, {repoCache, keeps}: 1,
		{repoUnused, examined}: 1,
	} {
		if got := e.itemCount(c[0], c[1]); got != want {
			t.Errorf("%s/%s: %d items, want %d", c[0], c[1], got, want)
		}
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.deleted' AND actor_type = 'system' AND actor_name = 'remote-cache-cleanup'`); n != 1 {
		t.Errorf("%d deletions by the task's actor, want 1", n)
	}

	t.Run("an allow is a use", func(t *testing.T) {
		e := e.at(t)
		old := put(repoUnused, "fetched three days ago, allowed an hour ago", 72*time.Hour)
		e.st.Exec(`INSERT INTO remote_delivery_rules (id, repo_id, kind, name, effect, created_at)
			VALUES (gen_random_uuid(), $1, 'package', 'library/app', 'allow', now() - interval '1 hour')`, e.repoID(repoUnused))
		res, err := c.Clean(ctx, remotecache.Checkpoint{}, func(remotecache.Checkpoint) error { return nil })
		must(t, err)
		if res.Removed != 0 || e.itemCount(repoUnused, old) != 1 {
			t.Fatalf("%+v: a file of a repository whose rule allowed within the period was removed", res)
		}
	})
}
