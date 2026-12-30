//go:build integration

package cleanup

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/cleanup"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// heldJobs queues a run's job an hour ahead, so that no worker takes it and a run stays running until the test ends it.
type heldJobs struct{ queue *jobs.Queue }

func (h heldJobs) Enqueue(ctx context.Context, tx meta.Tx, e jobs.EnqueueSpec) (jobs.Result, error) {
	e.Delay = time.Hour
	return h.queue.Enqueue(ctx, tx, e)
}

// turnsEnv is the engine over the env's database with settings of its own, and the projects qa and qb with an empty repository each.
type turnsEnv struct {
	*env
	svc      *cleanup.Service
	settings *config.Cleanup
}

func (e *env) turns(t *testing.T) *turnsEnv {
	t.Helper()
	e = e.at(t)
	loaded, err := config.Load(config.Options{Environ: e.st.Environ(), Command: config.CommandAdmin})
	if err != nil {
		t.Fatal(err)
	}
	db, err := postgres.Open(t.Context(), loaded.Config.Database, "cleanup-turns", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	te := &turnsEnv{env: e, settings: &loaded.Config.Cleanup}
	te.svc, err = cleanup.New(cleanup.Options{
		Runner: db, Recorder: audit.Nop{}, Repos: e.r.App.Repositories(), Formats: noFormats{}, Log: testenv.Quiet(),
		Jobs: func() cleanup.Enqueuer { return heldJobs{e.r.App.Queue()} }, Settings: func() config.Cleanup { return *te.settings },
		DispatchRules: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	return te
}

// in is the env as the subtest t sees it.
func (e *turnsEnv) in(t *testing.T) *turnsEnv {
	c := *e
	c.env = e.at(t)
	return &c
}

// noFormats knows every format and gives none a part of its own.
type noFormats struct{}

func (noFormats) Known(string) bool         { return true }
func (noFormats) Versioned(string) bool     { return true }
func (noFormats) For(string) cleanup.Format { return cleanup.NoFormat{} }

// rule stores an enabled rule of the project's repository, or an instance-wide one for project "".
func (e *turnsEnv) rule(project, key string) cleanup.Rule {
	e.t.Helper()
	e.st.Exec(`INSERT INTO cleanup_rules (id, repo_id, key, lifetime, schedule, action, execute_mode, spec)
		VALUES (gen_random_uuid(), (SELECT r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $1), $2, 'permanent',
		        '0 3 * * *', 'delete', 'button', '{"conditions": {"olderThanDays": 30}}')`, project, key)
	r, found, err := e.svc.RuleByID(e.t.Context(), e.st.Text(`SELECT id::text FROM cleanup_rules WHERE key = $1`, key))
	if err != nil || !found {
		e.t.Fatalf("the rule %s: %v", key, err)
	}
	return r
}

// preview triggers a preview of the rule, which must be in the status.
func (e *turnsEnv) preview(r cleanup.Rule, status string) cleanup.Run {
	e.t.Helper()
	run, err := e.svc.Trigger(e.t.Context(), r, cleanup.Caller{Actor: cleanup.SystemActor}, cleanup.KindPreview)
	if err != nil || run.Status != status {
		e.t.Fatalf("the preview of %s: %q, %v; want %s", r.Key, run.Status, err, status)
	}
	return run
}

// refused triggers a preview of the rule, which a full queue must refuse with a sentence that names whose places are taken.
func (e *turnsEnv) refused(r cleanup.Rule, whose string) {
	e.t.Helper()
	_, err := e.svc.Trigger(e.t.Context(), r, cleanup.Caller{Actor: cleanup.SystemActor}, cleanup.KindPreview)
	if p, ok := errs.As(err); !ok || p.Code != errs.CodeCleanupQueueFull || !strings.Contains(err.Error(), whose) {
		e.t.Fatalf("the preview of %s: %v; want cleanup_queue_full of %s", r.Key, err, whose)
	}
}

// end lets a running run's job run to its end, which starts the next waiting run.
func (e *turnsEnv) end(run cleanup.Run) {
	e.t.Helper()
	jr := &jobs.Run{Job: jobs.Job{Args: json.RawMessage(`{"run":"` + run.ID + `"}`)}}
	if err := e.svc.RunJob(e.t.Context(), jr); err != nil {
		e.t.Fatal(err)
	}
}

// open are the rules of the runs in the status, by key.
func (e *turnsEnv) open(status string) string {
	e.t.Helper()
	return e.st.Text(`SELECT COALESCE(string_agg(rule_key, ' ' ORDER BY rule_key), '') FROM cleanup_runs WHERE status = $1`, status)
}

func (e *turnsEnv) dispatch() cleanup.DispatchResult {
	e.t.Helper()
	res, err := e.svc.Dispatch(e.t.Context())
	if err != nil {
		e.t.Fatal(err)
	}
	return res
}

// fill takes every place of the project qa: one running run and two waiting ones. It returns the running one.
func (e *turnsEnv) fill() cleanup.Run {
	e.t.Helper()
	e.settings.MaxConcurrentRuns, e.settings.QueueSize = 1, 2
	running := e.preview(e.rule("qa", "a-1"), cleanup.StatusRunning)
	e.preview(e.rule("qa", "a-2"), cleanup.StatusQueued)
	e.preview(e.rule("qa", "a-3"), cleanup.StatusQueued)
	return running
}

// clear removes the runs and the rules a subtest left.
func (e *turnsEnv) clear() {
	e.st.Exec(`DELETE FROM cleanup_runs WHERE status IN ('queued', 'running', 'stopping')`)
	e.st.Exec(`DELETE FROM cleanup_rules WHERE key ~ '^(a|b|c|d|all)-[0-9]$'`)
}

// projectTurns: one project's cleanup runs keep no other project's from their turn (Q-STOR-869): the waiting places, the slot of a run
// that ends, and the rules one dispatch takes, here two. Part of TestR_STOR_040_DeleteRulesTimesAndTheGate, whose replica it uses;
// about 1 s, four empty repositories and two files of a byte.
func (e *env) projectTurns(t *testing.T) {
	te := e.turns(t)
	for _, project := range []string{"qa", "qb", "qc", "qd"} {
		te.st.RepositoryIn(project, "npm", "local", "npm", "")
	}

	t.Run("a project's waiting places are its own, and so are the instance-wide rules'", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		a1 := te.fill()
		te.refused(te.rule("qa", "a-4"), "of the project qa wait")
		te.preview(te.rule("qb", "b-1"), cleanup.StatusQueued)
		te.preview(te.rule("", "all-1"), cleanup.StatusQueued)
		te.preview(te.rule("", "all-2"), cleanup.StatusQueued)
		te.refused(te.rule("", "all-3"), "of the instance-wide rules wait")
		te.end(a1)
		if got := te.open("running"); got != "b-1" {
			t.Fatalf("the free slot went to %q, want b-1", got)
		}
	})

	// Every other way a run ends gives its slot to the other project first, though a-2 waits longer.
	for name, end := range map[string]func(te *turnsEnv, run cleanup.Run){
		cleanup.StatusStopped: func(te *turnsEnv, run cleanup.Run) {
			if _, err := te.svc.Stop(te.t.Context(), run.ID, cleanup.Caller{Actor: cleanup.SystemActor}); err != nil {
				te.t.Fatal(err)
			}
			te.end(run)
		},
		cleanup.StatusFailed: func(te *turnsEnv, run cleanup.Run) {
			te.st.Exec(`UPDATE cleanup_runs SET rule_snapshot = '7' WHERE id = $1::uuid`, run.ID)
			te.end(run)
		},
		"lost": func(te *turnsEnv, run cleanup.Run) {
			te.st.Exec(`DELETE FROM job WHERE target_key = $1`, run.ID)
			te.dispatch()
		},
	} {
		t.Run("the slot of a run that ends goes to the other project first: "+name, func(t *testing.T) {
			te := te.in(t)
			defer te.clear()
			a1 := te.fill()
			te.preview(te.rule("qb", "b-1"), cleanup.StatusQueued)
			end(te, a1)
			want := name
			if name == "lost" {
				want = cleanup.StatusFailed
			}
			if run, err := te.svc.GetRun(t.Context(), a1.ID); err != nil || run.Status != want {
				t.Fatalf("a-1 ended %q, %v; want %s", run.Status, err, want)
			}
			if got := te.open("running"); got != "b-1" {
				t.Fatalf("the free slot went to %q, want b-1", got)
			}
		})
	}

	t.Run("with every slot held by another project, the slot of a run that ends goes to the project without one", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		te.settings.MaxConcurrentRuns, te.settings.QueueSize = 3, 2
		a1 := te.preview(te.rule("qa", "a-1"), cleanup.StatusRunning)
		te.preview(te.rule("qb", "b-1"), cleanup.StatusRunning)
		te.preview(te.rule("qc", "c-1"), cleanup.StatusRunning)
		te.preview(te.rule("qa", "a-2"), cleanup.StatusQueued)
		te.preview(te.rule("qd", "d-1"), cleanup.StatusQueued)
		te.end(a1)
		if got := te.open("running"); got != "b-1 c-1 d-1" {
			t.Fatalf("running %q, want b-1 c-1 d-1", got)
		}
	})

	t.Run("where no other project waits, the project's next run starts, the oldest", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		a1 := te.fill()
		te.end(a1)
		if run, err := te.svc.GetRun(t.Context(), a1.ID); err != nil || run.Status != cleanup.StatusCompleted {
			t.Fatalf("a-1 ended %q, %v; want completed", run.Status, err)
		}
		if running, queued := te.open("running"), te.open("queued"); running != "a-2" || queued != "a-3" {
			t.Fatalf("running %q, waiting %q; want a-2 and a-3", running, queued)
		}
	})

	// The order of the locks is what is asserted: a deadlock with a trigger, which waits for the run's row with the gate held, is retried
	// by InTx and shows as time only.
	t.Run("a run's end locks the gate before the run's row", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		te.settings.MaxConcurrentRuns, te.settings.QueueSize = 1, 2
		a1 := te.preview(te.rule("qa", "a-1"), cleanup.StatusRunning)
		release := testenv.HoldLocks(t, te.st.Database(), `SELECT 1 FROM quader.cleanup_run_gate WHERE id = 1 FOR UPDATE`)
		ended := make(chan error, 1)
		go func() {
			ended <- te.svc.RunJob(t.Context(), &jobs.Run{Job: jobs.Job{Args: json.RawMessage(`{"run":"` + a1.ID + `"}`)}})
		}()
		for end := time.Now().Add(10 * time.Second); te.st.Number(`SELECT count(*) FROM pg_locks l JOIN pg_stat_activity a USING (pid)
			WHERE NOT l.granted AND a.datname = current_database() AND a.query LIKE '%CleanupGateLock%'`) == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("the run's end never waited for the gate")
			}
		}
		free := te.st.Number(`SELECT count(*) FROM (SELECT 1 FROM cleanup_runs WHERE id = $1::uuid FOR UPDATE SKIP LOCKED) r`, a1.ID)
		release()
		if err := <-ended; err != nil {
			t.Fatal(err)
		}
		if free != 1 {
			t.Fatal("the run's end holds the run's row while it waits for the gate")
		}
		if run, err := te.svc.GetRun(t.Context(), a1.ID); err != nil || run.Status != cleanup.StatusCompleted {
			t.Fatalf("a-1 ended %q, %v; want completed", run.Status, err)
		}
	})

	// The run that ends was queued after the one that waits, as the turns of the projects allow. Its end holds its row and wants that of the
	// waiting run, which it starts; the disable-all wants both rows. Two sessions that wait for each other are what is asserted: InTx retries
	// the one PostgreSQL ends, so nobody gets an error.
	t.Run("a run's end and the disable-all take the runs' rows without waiting for each other", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		te.settings.MaxConcurrentRuns, te.settings.QueueSize = 1, 2
		b1 := te.preview(te.rule("qb", "b-1"), cleanup.StatusRunning)
		a1 := te.preview(te.rule("qa", "a-1"), cleanup.StatusQueued)
		te.st.Exec(`UPDATE cleanup_runs SET queued_at = queued_at - interval '1 hour' WHERE id = $1::uuid`, a1.ID)
		waiting := func(want int64) {
			t.Helper()
			for end := time.Now().Add(10 * time.Second); te.st.Number(`SELECT count(DISTINCT l.pid) FROM pg_locks l JOIN pg_stat_activity a USING (pid)
				WHERE NOT l.granted AND a.datname = current_database()`) != want; time.Sleep(5 * time.Millisecond) {
				if time.Now().After(end) {
					t.Fatalf("no moment with %d sessions that wait for a lock", want)
				}
			}
		}
		gate := testenv.HoldLocks(t, te.st.Database(), `SELECT 1 FROM quader.cleanup_run_gate WHERE id = 1 FOR UPDATE`)
		done := make(chan error, 2)
		go func() {
			done <- te.svc.RunJob(t.Context(), &jobs.Run{Job: jobs.Job{Args: json.RawMessage(`{"run":"` + b1.ID + `"}`)}})
		}()
		waiting(1) // the end of b-1, for the gate
		row := testenv.HoldLocks(t, te.st.Database(), `SELECT 1 FROM quader.cleanup_runs WHERE id = $1::uuid FOR UPDATE`, b1.ID)
		gate()
		for te.st.Number(`SELECT count(*) FROM (SELECT 1 FROM cleanup_run_gate WHERE id = 1 FOR UPDATE SKIP LOCKED) g`) == 1 {
			time.Sleep(time.Millisecond) // until the end of b-1 has the gate
		}
		waiting(1) // the end of b-1, for its row
		go func() {
			_, err := te.svc.DisableAll(t.Context(), cleanup.Caller{Actor: cleanup.SystemActor})
			done <- err
		}()
		waiting(2)
		row()
		crossed := false
		for ended := 0; ended < 2; {
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
				ended++
			case <-time.After(5 * time.Millisecond):
				crossed = crossed || te.st.Number(`SELECT count(*) FROM pg_stat_activity a, unnest(pg_blocking_pids(a.pid)) b
					WHERE a.datname = current_database() AND a.pid = ANY (pg_blocking_pids(b))`) > 0
			}
		}
		if crossed {
			t.Error("the run's end and the disable-all waited for each other")
		}
		if got := te.open("queued") + te.open("running"); got != "" {
			t.Fatalf("%q still wait or run after the disable-all", got)
		}
	})

	t.Run("a dispatch takes the due rules in turns over the projects", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		te.fill()
		for _, key := range []string{"a-4", "a-5", "a-6"} {
			te.rule("qa", key)
		}
		te.rule("qb", "b-1")
		te.st.Exec(`UPDATE cleanup_rules SET next_run_at = now() - interval '1 hour' WHERE key IN ('a-4', 'a-5', 'a-6')`)
		te.st.Exec(`UPDATE cleanup_rules SET next_run_at = now() - interval '1 minute' WHERE key = 'b-1'`)
		if res := te.dispatch(); res.Scheduled != 1 || res.Postponed != 1 || te.open("queued") != "a-2 a-3 b-1" {
			t.Fatalf("%+v, waiting %q; want the run of b-1 and one rule of qa put off", res, te.open("queued"))
		}
		te.rule("", "all-1")
		te.st.Exec(`UPDATE cleanup_rules SET next_run_at = now() - interval '1 second' WHERE key = 'all-1'`)
		if res := te.dispatch(); res.Scheduled != 1 || res.Postponed != 1 || te.open("queued") != "a-2 a-3 all-1 b-1" {
			t.Fatalf("%+v, waiting %q; want the run of all-1 and one rule of qa put off", res, te.open("queued"))
		}
		if n := te.st.Number(`SELECT count(*) FROM cleanup_rules WHERE key IN ('a-4', 'a-5', 'a-6') AND next_run_at < now() - interval '59 minutes'`); n != 3 {
			t.Fatalf("%d of qa's three rules are still due", n)
		}
	})

	t.Run("a dispatch takes the rules with due marks in turns over the projects", func(t *testing.T) {
		te := te.in(t)
		defer te.clear()
		te.fill()
		for _, key := range []string{"a-4", "a-5", "a-6"} {
			te.rule("qa", key)
		}
		te.rule("qb", "b-1")
		te.st.Exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
			VALUES (sha256('x'), substr(sha256('x'), 1, 20), substr(sha256('x'), 1, 16), sha512('x'), 1) ON CONFLICT DO NOTHING`)
		te.st.Exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
			SELECT r.id, 'f', '', 'file', sha256('x'), 1 FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key IN ('qa', 'qb')`)
		te.st.Exec(`INSERT INTO cleanup_marks (id, rule_id, repo_id, item_id, marked_at, execute_at)
			SELECT gen_random_uuid(), c.id, c.repo_id, i.id, now(), now() - CASE c.key WHEN 'b-1' THEN interval '1 minute' ELSE interval '1 hour' END
			  FROM cleanup_rules c JOIN items i ON i.repo_id = c.repo_id WHERE c.key IN ('a-4', 'a-5', 'a-6', 'b-1')`)
		if res := te.dispatch(); res.Executions != 1 || res.Postponed != 1 || te.open("queued") != "a-2 a-3 b-1" {
			t.Fatalf("%+v, waiting %q; want the execution of b-1's marks and one rule of qa put off", res, te.open("queued"))
		}
	})
}
