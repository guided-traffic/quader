//go:build integration

package ollamalocal

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/formatdata/layersweep"
	ollamadata "github.com/guided-traffic/quader/internal/formatdata/ollama"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// sweepEnv is the sweep's view of the area's shared installation: the steps of the restore test (replay_test.go) and a sweeper over the
// replica's item store whose clock runs a day and an hour ahead, so everything stored so far is older than the grace.
type sweepEnv struct {
	restoreEnv
	db    *postgres.DB
	store *ollamadata.Store
	grace time.Duration
	log   *slog.Logger
	// record writes a lost row again; nil leaves it.
	record layersweep.Record
}

func newSweepEnv(t *testing.T) *sweepEnv {
	t.Helper()
	shared := newEnv(t)
	e := &sweepEnv{restoreEnv: restoreEnv{t: t, st: shared.st.For(t), r: shared.rep, admin: shared.admin, other: public}, grace: 24 * time.Hour}
	var err error
	if e.db, err = postgres.Open(t.Context(), e.st.DatabaseConfig(), "ollamalocal-sweep", meta.RoleWeb, testenv.Quiet()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.db.Close)
	if e.store, err = ollamadata.New(ollamadata.Options{DB: e.db, Recorder: audit.Nop{}}); err != nil {
		t.Fatal(err)
	}
	e.sweep(0, false, nil) // what the area's other tests left
	return e
}

// at is the env as the subtest t sees it.
func (e *sweepEnv) at(t *testing.T) *sweepEnv {
	c := *e
	c.t, c.st = t, e.st.For(t)
	return &c
}

// sweep runs the sweep with the clock behind the real one by late; during, if set, runs in the transaction of a removal before the files go.
func (e *sweepEnv) sweep(late time.Duration, dry bool, during func()) ollamadata.SweepResult {
	e.t.Helper()
	sw, err := ollamadata.NewSweeper(ollamadata.SweepOptions{
		Store: e.store, DB: e.db, Log: e.log, Record: e.record, Grace: e.grace, Batch: 2, Now: func() time.Time { return time.Now().Add(25*time.Hour - late) },
		Items: func() layersweep.Remover { return duringRemoval{Remover: e.r.App.Items(), during: during} },
	})
	if err != nil {
		e.t.Fatal(err)
	}
	res, err := sw.Sweep(e.t.Context(), ollamadata.SweepArgs{DryRun: dry})
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

// duringRemoval calls during between the sweep's last look at the references and the removal of the files.
type duringRemoval struct {
	layersweep.Remover
	during func()
}

func (d duringRemoval) RemoveIn(ctx context.Context, tx meta.Tx, spec items.RemoveSpec) error {
	if d.during != nil {
		d.during()
	}
	return d.Remover.RemoveIn(ctx, tx, spec)
}

// expect fails the test unless the sweep removed and kept as many files as it should.
func (e *sweepEnv) expect(what string, res ollamadata.SweepResult, removed, kept int) {
	e.t.Helper()
	if res.Removed != removed || res.Kept != kept || res.Paused {
		e.t.Fatalf("%s: %+v, want %d removed and %d kept", what, res, removed, kept)
	}
}

// serves fails the test unless a client sees of the model name what want says (restoreEnv.shown).
func (e *sweepEnv) serves(name, want string) {
	e.t.Helper()
	if got := e.shown([]history{{name: name}})[0]; got != strings.TrimSpace(name+": "+want) {
		e.t.Fatalf("a client sees %q, want %q", got, want)
	}
}

// upload stores the files of a manifest of the name as blobs, without the manifest.
func (e *sweepEnv) upload(name, letter string) {
	e.t.Helper()
	for _, f := range storedOf("m/" + name)[letter].files {
		if a := e.v2(http.MethodPost, "m/"+name, "blobs/uploads/?digest="+sha(f), f, "application/octet-stream"); a.Status != http.StatusCreated {
			e.t.Fatalf("upload a file of %s: %d %s", name, a.Status, a.Body)
		}
	}
}

// push sends the manifest alone, as a client does that heard of every file that it is there.
func (e *sweepEnv) push(name, tag, letter string) testenv.Answer {
	m := storedOf("m/" + name)[letter]
	return e.v2(http.MethodPut, "m/"+name, "manifests/"+tag, m.body, m.mediaType)
}

// lose deletes the row of a manifest of the name and with it what the manifest names, as a fault of Quader's would.
func (e *sweepEnv) lose(name, letter string) {
	e.st.Exec(`DELETE FROM ollama_manifests m USING repositories r WHERE r.id = m.repo_id AND r.key = $1 AND m.name = $2 AND m.digest = decode($3, 'hex')`,
		private, "m/"+name, strings.TrimPrefix(sha(storedOf("m/" + name)[letter].body), "sha256:"))
}

// left are the live items of the name in the private repository.
func (e *sweepEnv) left(name string) int64 {
	return e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id
		WHERE r.key = $1 AND i.path LIKE $2 AND i.kind = 'file' AND i.trashed_at IS NULL`, private, "m/"+name+"/%")
}

// TestR_OLL_020_ALayerOnlyDeletedModelsSharedLeavesWithTheSweep: the last deletion of two models that share a layer leaves the layer, and
// ollama-sweep takes it once no manifest of the name names it, one in the trash can included (Q-OLL-80): not before the last
// deletion is purged, not while deletions are paused, not before the grace, and never a file a live model names. What it takes is in the
// audit log with the reason, in the revocation journal, and out of the usage figures. The SQL that says which files no manifest names and
// the locks of a push are PostgreSQL's, so the test runs against it; the frame's paging and OCI's statement are the area ocilocal's.
//
// Integration, area ollamalocal, on its shared installation: models of four files of a few hundred bytes.
func TestR_OLL_020_ALayerOnlyDeletedModelsSharedLeavesWithTheSweep(t *testing.T) {
	e := newSweepEnv(t)

	t.Run("the shared layer stays while a deletion that names it can be restored", func(t *testing.T) {
		e := e.at(t)
		const name = "shared"
		e.steps(name, "pA:1 pB:2 d1 d2")
		if got := e.shared(name); got != http.StatusOK {
			t.Fatalf("the shared layer after both deletions: %d; the test needs the layer both named", got)
		}
		e.expect("both deletions in the trash can", e.sweep(0, false, nil), 0, 0)
		e.steps(name, "U")
		e.expect("the first deletion still in the trash can", e.sweep(0, false, nil), 0, 0)
		e.steps(name, "R")
		e.serves(name, "1=A A")
		e.steps(name, "d1 R")
		e.serves(name, "1=A A")
	})

	t.Run("the sweep takes it after the last purge, with its trace", func(t *testing.T) {
		e := e.at(t)
		const name = "gone"
		layer := "m/" + name + "/_blobs/" + sha(storedOf("m/" + name)["A"].files[3])
		e.steps(name, "pA:1 pB:2 d1 d2 U U")
		if n := e.left(name); n != 1 {
			t.Fatalf("%d files left by both purges, want the shared layer", n)
		}
		e.expect("before the grace", e.sweep(2*time.Hour, false, nil), 0, 0)
		if res := e.sweep(0, true, nil); res.Removed != 1 || !res.DryRun || e.left(name) != 1 {
			t.Errorf("a dry run: %+v", res)
		}
		e.st.Exec(`INSERT INTO system_state (key, value) VALUES ('deletions_paused_at', '"2026-12-22T00:00:00Z"')
			ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
		res := e.sweep(0, false, nil)
		e.st.Exec(`DELETE FROM system_state WHERE key = 'deletions_paused_at'`)
		if !res.Paused || res.Removed != 0 || e.left(name) != 1 {
			t.Errorf("while deletions are paused: %+v", res)
		}
		e.expect("after the last purge", e.sweep(0, false, nil), 1, 0)
		if n := e.left(name); n != 0 || e.shared(name) != http.StatusNotFound {
			t.Errorf("%d files left, the layer answers %d", n, e.shared(name))
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'artifact.deleted' AND details->>'path' = $1
			AND details->>'reason' = 'unreferenced' AND actor_type = 'system' AND actor_name = 'removal'`, layer); n != 1 {
			t.Errorf("%d events artifact.deleted name the layer with the reason, want 1", n)
		}
		if !slices.ContainsFunc(e.st.Journal(t, "artifact.deleted"), func(j testenv.JournalEntry) bool { return strings.Contains(string(j.Raw), layer) }) {
			t.Error("the revocation journal does not name the layer")
		}
		if off := e.st.Text(`SELECT concat_ws(' ', sum(u.logical_bytes) - (SELECT COALESCE(sum(size), 0) FROM items i WHERE i.repo_id = r.id AND i.kind = 'file' AND i.trashed_at IS NULL),
			sum(u.files) - (SELECT count(*) FROM items i WHERE i.repo_id = r.id AND i.kind = 'file' AND i.trashed_at IS NULL),
			sum(u.trashed_bytes) - (SELECT COALESCE(sum(size), 0) FROM items i WHERE i.repo_id = r.id AND i.kind = 'file' AND i.trashed_at IS NOT NULL))
			FROM repositories r JOIN (SELECT repo_id, logical_bytes, files, trashed_bytes FROM repository_usage
				UNION ALL SELECT repo_id, logical_bytes, files, trashed_bytes FROM storage_usage_deltas) u ON u.repo_id = r.id
			WHERE r.key = $1 GROUP BY r.id`, private); off != "0 0 0" {
			t.Errorf("the usage figures differ from the stored files by %s (bytes, files, bytes in the trash can)", off)
		}
	})

	t.Run("a list's child goes with its files, and leaves those of its own model in the trash can", func(t *testing.T) {
		e := e.at(t)
		e.steps("child", "pL:1 pK:3 d1 d3 U U")
		if n := e.left("child"); n != 5 {
			t.Fatalf("%d files left by both purges, want the child both lists named and its four files", n)
		}
		e.expect("the child both lists named", e.sweep(0, false, nil), 1, 0)
		if n := e.left("child"); n != 0 {
			t.Errorf("%d files left of the child", n)
		}
		// The child's own tag went first; its manifest shares its rows with the blob the lists named.
		e.steps("tagged", "pL:1 pK:3 pA:2 d2")
		first := e.st.Text(`SELECT id::text FROM trash_operations WHERE path = 'm/tagged/_tags/2'`)
		e.steps("tagged", "d1 d3 U U")
		e.expect("the copy the lists named, while the model's own deletion lies in the trash can", e.sweep(0, false, nil), 1, 0)
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": first}); a.Status/100 != 2 {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		e.expect("the restored model", e.sweep(0, false, nil), 0, 0)
		if n := e.left("tagged"); n != 6 {
			t.Errorf("%d files of the model, want its tag, its manifest and four files", n)
		}
		e.serves("tagged", "2=A A")
	})

	t.Run("a model deleted twice outlives the purge of one of its deletions", func(t *testing.T) {
		e := e.at(t)
		const name = "twice"
		e.steps(name, "pA:1 d1 pA:1 d1 U R")
		e.expect("the restored model", e.sweep(0, false, nil), 0, 0)
		e.serves(name, "1=A A")
	})

	t.Run("a push that commits while the sweep runs keeps its files", func(t *testing.T) {
		e := e.at(t)
		const name = "first"
		e.upload(name, "A")
		var once sync.Once
		res := e.sweep(0, false, func() {
			once.Do(func() {
				if a := e.push(name, "1", "A"); a.Status != http.StatusCreated {
					t.Errorf("the push: %d %s", a.Status, a.Body)
				}
			})
		})
		e.expect("the push committed first", res, 0, 2) // the two files of the first statement; the second lists none any more
		e.serves(name, "1=A A")
	})

	t.Run("a push the sweep overtakes is refused and stores nothing", func(t *testing.T) {
		e := e.at(t)
		const name = "last"
		e.steps(name, "pB:2")
		e.upload(name, "A")
		answer := make(chan testenv.Answer, 1)
		var once sync.Once
		res := e.sweep(0, false, func() {
			once.Do(func() {
				go func() { answer <- e.push(name, "1", "A") }()
				deadline := time.Now().Add(30 * time.Second)
				for e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE wait_event_type = 'Lock' AND datname = current_database()`) == 0 {
					if time.Now().After(deadline) {
						t.Error("the push never waited for the sweep")
						return
					}
					time.Sleep(20 * time.Millisecond)
				}
			})
		})
		if res.Removed == 0 {
			t.Fatalf("the sweep: %+v", res)
		}
		if a := <-answer; a.Status/100 != 4 || !strings.Contains(string(a.Body), "MANIFEST_BLOB_UNKNOWN") {
			t.Fatalf("the push: %d %s", a.Status, a.Body)
		}
		e.serves(name, "2=B B")
		e.steps(name, "pA:1")
		e.serves(name, "1=A 2=B A B")
	})

	t.Run("an open upload keeps its file, a broken-off push's go", func(t *testing.T) {
		e := e.at(t)
		const name = "broken-off"
		e.upload(name, "A")
		e.st.Exec(`INSERT INTO upload_sessions (id, repo_id, addressed_repo_id, binding, received, hash_state, part_size, s3_upload_id, digest, state, connection_id)
			SELECT gen_random_uuid(), id, id, $2, 0, '\x00', 5242880, 'x', decode($3, 'hex'), 'completing', 'default' FROM repositories WHERE key = $1`,
			private, "m/"+name, strings.TrimPrefix(sha(storedOf("m/" + name)["A"].files[3]), "sha256:"))
		e.expect("the file of the open upload stays", e.sweep(0, false, nil), 3, 0)
		e.st.Exec(`DELETE FROM upload_sessions WHERE binding = $1`, "m/"+name)
		e.expect("the upload ended", e.sweep(0, false, nil), 1, 0)
	})

	t.Run("a moved model keeps the files it shared", func(t *testing.T) {
		e := e.at(t)
		const name = "moved"
		e.steps(name, "pA:1 pB:2 d2 M")
		if n := e.left(name); n != 1 {
			t.Fatalf("%d files stay in the source, want the layer the deleted model names", n)
		}
		e.steps(name, "U")
		e.expect("the source's copy of the layer", e.sweep(0, false, nil), 1, 0)
		e.steps(name, "N")
		e.serves(name, "1=A A")
	})

	t.Run("a model without its row keeps every file of its name, and the run writes the row again", func(t *testing.T) {
		e := e.at(t)
		var log bytes.Buffer
		e.log = slog.New(slog.NewJSONHandler(&log, nil))
		e.steps("rowless", "pA:1")
		e.steps("rowless-child", "pL:1")
		e.steps("rowless-trash", "pA:1 pB:2 d1 d2") // the layer both named is live
		e.upload("rowless-not", "A")
		e.lose("rowless", "A")
		e.lose("rowless-child", "A")
		e.lose("rowless-trash", "B")
		e.lose("rowless-trash", "A")
		if res := e.sweep(0, true, nil); res.Removed != 4 || res.Kept != 8 || len(res.Held) != 1 {
			t.Errorf("a dry run: %+v, want the neighbour's four files to go and the eight files of the three names to stay", res)
		}
		log.Reset()
		res := e.sweep(0, false, nil)
		e.expect("three names with a model without its row", res, 4, 8)
		if n := e.left("rowless-not"); n != 0 {
			t.Errorf("%d files left of the neighbour name", n)
		}
		if len(res.Held) != 1 || !strings.HasSuffix(res.Held[0].Repository, private) || !strings.Contains(res.Held[0].Reason, "3 names") {
			t.Errorf("held %+v, want the repository with its three names", res.Held)
		}
		for name, manifests := range map[string]string{"rowless": "1", "rowless-child": "1", "rowless-trash": "2"} {
			line := `"name":"m/` + name + `","manifests":` + manifests + `}`
			if strings.Count(log.String(), line) != 1 || !strings.Contains(log.String(), `"level":"WARN"`) {
				t.Errorf("the log does not name %s once with its %s manifests:\n%s", name, manifests, log.String())
			}
		}

		e.serves("rowless", "1=A A") // still whole
		e.steps("rowless-trash", "R U")
		e.upload("rowless", "B")
		e.record = e.r.App.RecordStored(e.db)
		if res := e.sweep(0, false, nil); res.Removed != 0 || len(res.Held) != 1 || !strings.Contains(res.Held[0].Reason, "Its row is written again") {
			t.Errorf("the run that reads the models again: %+v", res)
		}
		e.expect("the run after it", e.sweep(0, false, nil), 3, 0)
		e.serves("rowless", "1=A A")
		e.serves("rowless-child", "1=L A B L")
		e.serves("rowless-trash", "2=B B")
	})
}
