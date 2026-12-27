//go:build integration

package conanlocal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/config"
	conandata "github.com/guided-traffic/quader/internal/formatdata/conan"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// unfinishedUploads is the sweep of R-CONAN-014 over PostgreSQL's rows and the item store: under a clock past the period an upload without
// its manifest goes to the trash can as one deletion that names its cause, and the revision's upload completes afterwards; an upload whose
// files the client sends again, the same bytes, stays, and so does a complete revision. The dry run counts the same and changes nothing, the
// task takes it through the API, and the deletion pause holds. Two recipes of a few hundred bytes, about 15 requests.
func (e *env) unfinishedUploads() {
	e.base = "/api/conan/" + project + "/" + swept + "/"
	stopped, resumed := conantest.Recipe("acme-stopped/1.0.0", "one"), conantest.Recipe("acme-resumed/1.0.0", "one")
	e.upload(resumed)
	e.upload(stopped.Without("conanmanifest.txt"))
	files := len(stopped.Files) - 1
	now := time.Now()

	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/conan-sweep/run", e.admin, map[string]any{"dryRun": true}); a.Status != http.StatusAccepted {
		e.t.Fatalf("POST …/tasks/conan-sweep/run: %d %s", a.Status, a.Body)
	}
	if res := e.sweepAt(now, false); res.Unfinished != 1 || res.UploadsRemoved != 0 {
		e.t.Fatalf("a run within the period %+v: want the upload found and kept", res)
	}
	later := now.Add(conandata.UnfinishedKeep + time.Hour)
	if res := e.sweepAt(later, true); !res.DryRun || res.UploadsRemoved != 1 || res.FilesRemoved != files {
		e.t.Fatalf("the dry run %+v: want the one upload with %d files", res, files)
	}
	e.st.Exec(`INSERT INTO system_state (key, value) VALUES ('deletions_paused_at', '"2026-12-27T00:00:00Z"') ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	paused := e.sweepAt(later, false)
	e.st.Exec(`DELETE FROM system_state WHERE key = 'deletions_paused_at'`)
	if !paused.Paused || paused.FilesRemoved != 0 {
		e.t.Fatalf("the run while deletions are paused %+v: want nothing removed", paused)
	}

	// The upload goes on between the run's read of the revisions and its removal: the file the repository holds already is sent again.
	e.st.Exec(`UPDATE conan_revisions SET last_file_at = now() - interval '30 days' WHERE name = 'acme-stopped'`)
	sent := 0
	if res := e.sweepWith(now, false, func() {
		sent++
		if a := e.put(e.alice, stopped, stopped.Files[0]); a.Status != http.StatusCreated {
			e.t.Fatalf("the repeated file: %d %s", a.Status, a.Body)
		}
	}); sent != 1 || res.Unfinished != 1 || res.UploadsRemoved != 0 {
		e.t.Fatalf("a run during a repeated file %+v (%d sent): want the upload kept", res, sent)
	}

	if res := e.sweepAt(later, false); res.UploadsRemoved != 1 || res.FilesRemoved != files || res.Bounded {
		e.t.Fatalf("the run %+v: want the upload's %d files moved to the trash can", res, files)
	}
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/trash-can/operations?repository="+url.QueryEscape(project+"/"+swept), e.admin, nil)
	var list struct {
		Items []struct {
			Cause, Package, Version string
			TrashedBy               *string
			Items                   int
		}
	}
	if err := json.Unmarshal(a.Body, &list); err != nil || a.Status != http.StatusOK || len(list.Items) != 1 {
		e.t.Fatalf("the trash can: %d %s (%v), want one deletion", a.Status, a.Body, err)
	}
	if op := list.Items[0]; op.Cause != "unfinished" || op.TrashedBy != nil || op.Items != files {
		e.t.Fatalf("the deletion: %+v", op)
	}
	if a := e.get(e.carol, resumed.Path("conanfile.py")); a.Status != http.StatusOK {
		e.t.Fatalf("a complete revision after the sweep: %d", a.Status)
	}
	if res := e.sweepAt(later, false); res.Unfinished != 0 {
		e.t.Fatalf("the next run %+v: want nothing left", res)
	}
	e.upload(stopped)
	if a := e.get(e.carol, stopped.Path("conanfile.py")); a.Status != http.StatusOK {
		e.t.Fatalf("the revision uploaded again: %d", a.Status)
	}
}

// sweepAt runs the sweep of unfinished uploads as the task does, under the test's clock.
func (e *env) sweepAt(now time.Time, dry bool) conandata.SweepResult {
	e.t.Helper()
	return e.sweepWith(now, dry, func() {})
}

// runner runs before each transaction of a removal what another client does meanwhile.
type runner struct {
	meta.Runner
	meanwhile func()
}

func (r runner) InTx(ctx context.Context, fn func(meta.Tx) error) error {
	r.meanwhile()
	return r.Runner.InTx(ctx, fn)
}

func (e *env) sweepWith(now time.Time, dry bool, meanwhile func()) conandata.SweepResult {
	e.t.Helper()
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		e.t.Fatal(err)
	}
	db, err := postgres.Open(context.Background(), loaded.Config.Database, "conan-sweep", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	st, err := conandata.New(conandata.Options{DB: db})
	if err != nil {
		e.t.Fatal(err)
	}
	sw, err := conandata.NewSweeper(conandata.SweepOptions{
		Store: st, DB: runner{db, meanwhile}, Now: func() time.Time { return now }, Items: func() conandata.Remover { return e.r.App.Items() }, Batch: 2,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	res, err := sw.Sweep(context.Background(), conandata.SweepArgs{DryRun: dry})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}
