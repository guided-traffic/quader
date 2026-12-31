//go:build integration

package mavenlocal

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	mavendata "github.com/guided-traffic/quader/internal/formatdata/maven"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// sweepAt runs the sweep of superseded snapshot builds as the task does, under the test's clock; e.counted adds what the run reports to
// the counter quader_maven_sweep_builds_removed_total.
func (e *env) sweepAt(t *testing.T, now time.Time, dry bool) mavendata.SweepResult {
	t.Helper()
	res, err := e.sweepPast(t, now, dry, "")
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// sweepPast is sweepAt whose removals below the folder broken fail, as a fault in a format's hook does; "" is none.
func (e *env) sweepPast(t *testing.T, now time.Time, dry bool, broken string) (mavendata.SweepResult, error) {
	t.Helper()
	sw, err := mavendata.NewSweeper(mavendata.SweepOptions{
		Store: e.store, DB: e.db, Now: func() time.Time { return now },
		Items:   func() mavendata.Remover { return brokenBelow{Remover: e.r.App.Items(), dir: broken} },
		Removed: func(n int) { e.counted += n },
	})
	if err != nil {
		t.Fatal(err)
	}
	return sw.Sweep(context.Background(), mavendata.SweepArgs{DryRun: dry})
}

type brokenBelow struct {
	mavendata.Remover
	dir string
}

func (b brokenBelow) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if b.dir != "" && strings.HasPrefix(spec.Paths[0], b.dir) {
		return errors.New("the format's rows are broken")
	}
	return b.Remover.RemoveIn(ctx, tx, spec)
}

// earlierBuilds reads the earlier builds of a snapshot version's page as carol, a reader: their stamps, newest first, and their count.
// Each names alice, who deployed it: carol is an internal user (R-API-058).
func (e *env) earlierBuilds(t *testing.T, pkg, version string) ([]string, int) {
	t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+url.PathEscape(view.ID("maven", pkg))+"/versions/"+version, e.tokC, nil)
	var v struct {
		Metadata struct {
			Earlier []struct {
				Build    string `json:"build"`
				Uploader string `json:"uploader"`
			} `json:"earlierBuilds"`
			Count int `json:"earlierBuildCount"`
		} `json:"metadata"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &v) != nil {
		t.Fatalf("%s %s: %d %s", pkg, version, a.Status, a.Body)
	}
	var out []string
	for _, b := range v.Metadata.Earlier {
		if b.Uploader != "alice" {
			t.Errorf("build %s names %q as who deployed it, want alice", b.Build, b.Uploader)
		}
		out = append(out, b.Build)
	}
	return out, v.Metadata.Count
}

// supersededBuildsAreSwept: in a repository with the sweep on and a window of one day, a run under a clock a day and a half ahead
// removes the builds of a snapshot version superseded and unread for longer than the window, through the item store with the system
// actor removal, each file's row a tombstone that takes its own bytes again and no others; it keeps the newest build, a build downloaded
// within the window, a build superseded within the window, a release and every build of a repository with the sweep off. The dry run
// counts the same and changes nothing, the task takes it through the API, and the version's page lists its earlier builds newest first
// before and after, and the counter of removed builds takes the run's and not the dry run's (R-MVN-009). About twenty PUTs of files below 300 bytes.
func supersededBuildsAreSwept(t *testing.T, e *env) {
	const dir = "org/acme/swept/"
	put := func(p string, body []byte) {
		t.Helper()
		status(t, e.send(http.MethodPut, "/api/maven/"+project+"/"+swept+"/"+p, e.tokA, body), http.StatusCreated, "")
	}
	jar := func(b string) []byte { return []byte("PK\x03\x04 the classes of build " + b) }
	stamps := []string{"20261210.090000-1", "20261211.090000-2", "20261212.090000-3", "20261213.090000-4"}
	snap := dir + "1.0-SNAPSHOT/swept-1.0-"
	for _, b := range stamps {
		put(snap+b+".pom", pomOf("swept", "1.0-SNAPSHOT", "jar"))
		put(snap+b+".jar", jar(b))
	}
	put(dir+"1.0/swept-1.0.pom", pomOf("swept", "1.0", "jar"))
	put(dir+"2.0-SNAPSHOT/swept-2.0-20261210.090000-1.pom", pomOf("swept", "2.0-SNAPSHOT", "pom"))
	put(dir+"2.0-SNAPSHOT/swept-2.0-20261211.090000-2.pom", pomOf("swept", "2.0-SNAPSHOT", "pom"))
	now := time.Now()
	// Build 2 of 1.0-SNAPSHOT is downloaded 30 hours from now, and build 2 of 2.0-SNAPSHOT is stored 20 hours from now: both within the
	// day before the clock of the run, 36 hours ahead.
	e.st.Exec(`INSERT INTO item_download_stats (item_id, downloads, last_download_at)
		SELECT i.id, 1, now() + interval '30 hours' FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`,
		swept, snap+stamps[1]+".jar")
	e.st.Exec(`UPDATE maven_files f SET stored_at = now() + interval '20 hours' FROM repositories r
		WHERE r.id = f.repo_id AND r.key = $1 AND f.path = $2`, swept, dir+"2.0-SNAPSHOT/swept-2.0-20261211.090000-2.pom")
	later := now.Add(36 * time.Hour)
	liveElsewhere := e.st.Number(`SELECT count(*) FROM maven_files f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = $1 AND f.removed_at IS NULL AND f.build_number > 0`, repo)

	if got, n := e.earlierBuilds(t, "org.acme:swept", "1.0-SNAPSHOT"); n != 3 || len(got) != 3 || got[0] != stamps[2] || got[2] != stamps[0] {
		t.Fatalf("the earlier builds before the sweep: %v (%d), want builds 3, 2, 1", got, n)
	}
	t.Run("the task takes a dry run", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/maven-sweep/run", e.tokAdmin, map[string]any{"dryRun": true})
		if a.Status != http.StatusAccepted {
			t.Fatalf("POST …/tasks/maven-sweep/run: %d %s", a.Status, a.Body)
		}
	})
	if res := e.sweepAt(t, now, false); res.Repositories != 1 || res.FilesRemoved != 0 {
		t.Fatalf("a run now %+v: want the one repository and nothing due", res)
	}
	dry := e.sweepAt(t, later, true)
	if !dry.DryRun || dry.Superseded != 4 || dry.BuildsRemoved != 2 || dry.FilesRemoved != 4 {
		t.Fatalf("the dry run %+v: want 4 superseded builds, builds 1 and 3 of 1.0-SNAPSHOT with 4 files due", dry)
	}
	if a := e.send(http.MethodGet, "/api/maven/"+project+"/"+swept+"/"+snap+stamps[0]+".jar", e.tokC, nil); a.Status != http.StatusOK {
		t.Fatalf("the dry run removed build 1: %d", a.Status)
	}

	if e.counted != 0 {
		t.Fatalf("the counter took %d builds before a run removed one", e.counted)
	}
	e.st.Exec(`INSERT INTO system_state (key, value) VALUES ('deletions_paused_at', '"2026-12-22T00:00:00Z"') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	paused := e.sweepAt(t, later, false)
	e.st.Exec(`DELETE FROM system_state WHERE key = 'deletions_paused_at'`)
	if !paused.Paused || paused.FilesRemoved != 0 || e.counted != 0 {
		t.Errorf("the run while deletions are paused %+v: want nothing removed", paused)
	}
	res := e.sweepAt(t, later, false)
	if res.BuildsRemoved != 2 || res.FilesRemoved != 4 || res.Bounded {
		t.Fatalf("the run %+v: want builds 1 and 3 of 1.0-SNAPSHOT removed with their 4 files", res)
	}
	if e.counted != 2 {
		t.Errorf("the counter took %d builds, want the run's 2", e.counted)
	}
	for p, want := range map[string]int{
		snap + stamps[0] + ".jar": http.StatusNotFound, snap + stamps[0] + ".pom": http.StatusNotFound,
		snap + stamps[1] + ".jar": http.StatusOK, snap + stamps[2] + ".pom": http.StatusNotFound, snap + stamps[3] + ".jar": http.StatusOK,
		dir + "1.0/swept-1.0.pom": http.StatusOK, dir + "2.0-SNAPSHOT/swept-2.0-20261210.090000-1.pom": http.StatusOK,
	} {
		if a := e.send(http.MethodGet, "/api/maven/"+project+"/"+swept+"/"+p, e.tokC, nil); a.Status != want {
			t.Errorf("GET %s: %d, want %d", p, a.Status, want)
		}
	}
	if got, n := e.earlierBuilds(t, "org.acme:swept", "1.0-SNAPSHOT"); n != 1 || len(got) != 1 || got[0] != stamps[1] {
		t.Errorf("the earlier builds after the sweep: %v (%d), want build 2", got, n)
	}
	if n := e.st.Number(`SELECT count(*) FROM maven_files f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = $1 AND f.removed_at IS NOT NULL`, swept); n != 4 {
		t.Errorf("%d tombstones, want the 4 removed files'", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM maven_builds b JOIN repositories r ON r.id = b.repo_id WHERE r.key = $1 AND b.version = '1.0-SNAPSHOT'`, swept); n != 2 {
		t.Errorf("%d build rows of 1.0-SNAPSHOT, want builds 2 and 4", n)
	}
	if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.deleted' AND actor_type = 'system' AND actor_name = 'removal'`); n == 0 {
		t.Error("no artifact.deleted by the system actor removal")
	}
	if n := e.st.Number(`SELECT count(*) FROM maven_files f JOIN repositories r ON r.id = f.repo_id
		WHERE r.key = $1 AND f.removed_at IS NULL AND f.build_number > 0`, repo); n != liveElsewhere {
		t.Errorf("the repository with the sweep off holds %d live build files, %d before", n, liveElsewhere)
	}
	if again := e.sweepAt(t, later, false); again.FilesRemoved != 0 || again.Superseded != 2 {
		t.Errorf("a second run %+v: want nothing more due and two superseded builds kept", again)
	}
	t.Run("a version whose builds cannot be removed keeps no other from the sweep", func(t *testing.T) {
		e := e.at(t)
		// A row written around the service: its window is no plain integer, so the field's default counts and the statement goes on.
		e.st.Repository("maven-odd-window", "local", "maven", `{"maven":{"snapshotBuildSweep":true,"snapshotBuildRetentionDays":7.0}}`)
		for _, v := range []string{"3.0", "4.0"} {
			for _, b := range stamps[:2] {
				put(dir+v+"-SNAPSHOT/swept-"+v+"-"+b+".pom", pomOf("swept", v+"-SNAPSHOT", "pom"))
			}
		}
		res, err := e.sweepPast(t, later, false, dir+"3.0-SNAPSHOT/")
		if err == nil || !strings.Contains(err.Error(), "org.acme:swept:3.0-SNAPSHOT: ") || res.BuildsRemoved != 1 || res.Repositories != 2 {
			t.Errorf("%+v, %v; want two repositories, the build of 4.0-SNAPSHOT removed and 3.0-SNAPSHOT named", res, err)
		}
	})
	t.Run("a removed build's path takes its own bytes again and no others", func(t *testing.T) {
		e := e.at(t)
		status(t, e.send(http.MethodPut, "/api/maven/"+project+"/"+swept+"/"+snap+stamps[0]+".jar", e.tokA, []byte("PK\x03\x04 other bytes")),
			http.StatusConflict, "maven_file_exists")
		put(snap+stamps[0]+".jar", jar(stamps[0]))
	})
}

// aChangedRetentionHoldsForTheNextRemoval: a save that gives the repository a longer window while a run removes a build waits for that
// removal and holds for the next one: the run, which removes one build per transaction here, removes nothing more in the repository, neither
// of the same version nor of the next, and names it under held. With the first window again a run removes what is left. Six PUTs of a
// POM below 300 bytes.
func aChangedRetentionHoldsForTheNextRemoval(t *testing.T, e *env) {
	const dir = "org/acme/kept/" // before org.acme:swept in the order of the run
	var earlier []string
	for _, p := range []string{
		"1.0-SNAPSHOT/kept-1.0-20261210.090000-1", "1.0-SNAPSHOT/kept-1.0-20261211.090000-2", "1.0-SNAPSHOT/kept-1.0-20261212.090000-3",
		"1.0-SNAPSHOT/kept-1.0-20261213.090000-4", "2.0-SNAPSHOT/kept-2.0-20261210.090000-1", "2.0-SNAPSHOT/kept-2.0-20261211.090000-2",
	} {
		v, _, _ := strings.Cut(p, "/")
		status(t, e.send(http.MethodPut, "/api/maven/"+project+"/"+swept+"/"+dir+p+".pom", e.tokA, pomOf("kept", v, "pom")), http.StatusCreated, "")
		if p != "1.0-SNAPSHOT/kept-1.0-20261213.090000-4" && p != "2.0-SNAPSHOT/kept-2.0-20261211.090000-2" { // the newest of each version
			earlier = append(earlier, dir+p+".pom")
		}
	}
	left := func() (n int) {
		for _, p := range earlier {
			if e.send(http.MethodGet, "/api/maven/"+project+"/"+swept+"/"+p, e.tokC, nil).Status == http.StatusOK {
				n++
			}
		}
		return n
	}
	window := func(days int) {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+swept, e.tokAdmin,
			map[string]any{"maven": map[string]any{"snapshotBuildRetentionDays": days}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
			t.Fatalf("a window of %d days: %d %s", days, a.Status, a.Body)
		}
	}
	later := time.Now().Add(36 * time.Hour)
	run := func(open func() error) (mavendata.SweepResult, error) {
		sw, err := mavendata.NewSweeper(mavendata.SweepOptions{
			Store: e.store, DB: e.db, Now: func() time.Time { return later }, Builds: 1,
			Items: func() mavendata.Remover { return openRemoval{Remover: e.r.App.Items(), open: open} },
		})
		if err != nil {
			return mavendata.SweepResult{}, err
		}
		return sw.Sweep(context.Background(), mavendata.SweepArgs{})
	}

	res, err := testenv.SaveDuring(t, testenv.SettingsSaves(e.st, testenv.DefaultProject, swept), func() { window(30) }, run)
	if err != nil {
		t.Fatal(err)
	}
	if res.BuildsRemoved != 1 || left() != len(earlier)-1 {
		t.Errorf("%+v, %d of %d earlier builds left: want the one build removed whose removal the save waited for", res, left(), len(earlier))
	}
	if len(res.Held) != 1 || res.Held[0] != (mavendata.HeldRepository{Repository: project + "/" + swept, Reason: jobs.RetentionChanged}) {
		t.Errorf("held %+v: want the repository with its changed retention", res.Held)
	}
	window(1)
	res, err = run(func() error { return nil })
	if err != nil || len(res.Held) != 0 || left() != 0 {
		t.Errorf("%+v, %v, %d earlier builds left: want every one removed under the first window", res, err, left())
	}
}

// openRemoval calls open in the transaction of each removal, before it.
type openRemoval struct {
	mavendata.Remover
	open func() error
}

func (o openRemoval) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if err := o.open(); err != nil {
		return err
	}
	return o.Remover.RemoveIn(ctx, tx, spec)
}
