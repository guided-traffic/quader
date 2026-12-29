//go:build integration

package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/jobs"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

func (e *stackEnv) addItems(repoKey string, folders, files int) {
	e.t.Helper()
	e.exec(`INSERT INTO blobs (sha256, sha1, md5, sha512, size)
	        SELECT decode(lpad(to_hex(i), 64, '0'), 'hex'), decode(lpad(to_hex(i), 40, '0'), 'hex'),
	               decode(lpad(to_hex(i), 32, '0'), 'hex'), decode(lpad(to_hex(i), 128, '0'), 'hex'), 10 * i
	          FROM generate_series(1, $1::int) AS i`, files)
	e.exec(`INSERT INTO items (repo_id, path, parent_path, kind, explicit_folder)
	        SELECT r.id, 'dir' || i, '', 'folder', true
	          FROM repositories r, generate_series(1, $2::int) AS i WHERE r.key = $1`, repoKey, folders)
	e.exec(`INSERT INTO items (repo_id, path, parent_path, kind, blob_sha256, size)
	        SELECT r.id, 'dir1/file' || i, 'dir1', 'file', decode(lpad(to_hex(i), 64, '0'), 'hex'), 10 * i
	          FROM repositories r, generate_series(1, $2::int) AS i WHERE r.key = $1`, repoKey, files)
}

func (e *stackEnv) waitJob(q *jobs.Queue, id string) jobs.Job {
	e.t.Helper()
	return waitJob(e.t, q, id)
}

// phase is the phase member of a deletion event ("started" or "completed").
func phase(t *testing.T, ev event) string {
	t.Helper()
	var d struct {
		Phase string `json:"phase"`
	}
	if err := json.Unmarshal([]byte(ev.Details), &d); err != nil {
		t.Fatal(err)
	}
	return d.Phase
}

func TestDelete(t *testing.T) {
	e := newStackEnv(t)
	poll := 300 * time.Millisecond
	// The worker replica runs the job and the web replica asks for it, as in the
	// chart; the batch size of 2 makes the job loop over several transactions.
	w := e.newReplica("del-worker", stackOpts{role: "worker", deleteBatch: 2, poll: poll})
	web := e.newReplica("del-web", stackOpts{deleteBatch: 2, poll: poll})
	ctx := context.Background()

	if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "to-delete"))); err != nil {
		t.Fatal(err)
	}
	if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "keeper"))); err != nil {
		t.Fatal(err)
	}
	e.addItems("to-delete", 3, 5)
	e.addItems("keeper", 1, 0) // other repository's items must survive; blobs 1..5 exist already
	if e.scalar(`SELECT count(*) FROM items`) != 9 {
		t.Fatalf("items = %d", e.scalar(`SELECT count(*) FROM items`))
	}

	var job string
	t.Run("R-REPO-013 the first transaction marks the repository deleting and enqueues the job", func(t *testing.T) {
		e := e.at(t)
		// Stop the worker from racing the assertions below: the job is claimed within
		// a poll interval, so look at the state in the same transaction instead.
		res, err := web.svc.Delete(ctx, caller, qr("to-delete"), false)
		if err != nil {
			t.Fatal(err)
		}
		if res.Done || res.JobID == "" {
			t.Fatalf("result = %+v: a repository with content is deleted by a job", res)
		}
		job = res.JobID
		evs := e.events(web.Name)
		if last := evs[len(evs)-1]; last.Type != repository.EventDeleted || phase(t, last) != "started" {
			t.Fatalf("events = %v", types(evs))
		}
	})

	var finished jobs.Job
	t.Run("R-REPO-013 the job removes the items in batches and the row last", func(t *testing.T) {
		e := e.at(t)
		finished = e.waitJob(w.App.Queue(), job)
		if finished.State != jobs.StateSucceeded {
			t.Fatalf("job = %+v", finished)
		}
		if finished.ProgressDone != 8 || finished.ProgressUnit != "items" {
			t.Fatalf("progress = %d %s, want 8 items", finished.ProgressDone, finished.ProgressUnit)
		}
		if e.scalar(`SELECT count(*) FROM repositories WHERE key = 'to-delete'`) != 0 {
			t.Fatal("the row is still there")
		}
		if e.scalar(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'keeper'`) != 1 {
			t.Fatal("the other repository lost items")
		}
		if e.scalar(`SELECT count(*) FROM items`) != 1 {
			t.Fatal("items of the deleted repository remain")
		}
		if e.scalar(`SELECT count(*) FROM blob_gc_queue`) != 5 {
			t.Fatalf("blob_gc_queue = %d, want the 5 blobs the deleted files referenced", e.scalar(`SELECT count(*) FROM blob_gc_queue`))
		}
	})

	t.Run("R-REPO-013 the completion is audited and announced to every replica", func(t *testing.T) {
		e := e.at(t)
		if evs := e.events(web.Name); len(evs) < 3 { // two creates, the started event
			t.Fatalf("events on the web replica: %v", types(evs))
		}
		waitFor(t, "the worker to record the completion", 5*time.Second, func() bool {
			evs := e.events(w.Name)
			return len(evs) == 1 && phase(t, evs[0]) == "completed"
		})
		waitFor(t, "the web replica to drop the repository", 3*poll, func() bool {
			_, err := web.reader.ByName(ctx, qr("to-delete"))
			return err != nil
		})
		_, err := web.reader.ByName(ctx, qr("to-delete"))
		wantCode(t, err, 404, errs.CodeRepositoryNotFound)
	})

	t.Run("R-REPO-013 the key is free again and the new repository is empty", func(t *testing.T) {
		e := e.at(t)
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "to-delete"))); err != nil {
			t.Fatal(err)
		}
		if e.scalar(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = 'to-delete'`) != 0 {
			t.Fatal("the new repository is not empty")
		}
	})

	t.Run("R-REPO-013 a repository being deleted is not resolvable by clients and its key stays taken", func(t *testing.T) {
		e := e.at(t)
		// A paused world: mark the row by hand-free means by deleting through a replica
		// that has no worker to run the job (the web replica enqueues, the worker
		// would claim it), so use a repository the worker cannot start on yet.
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "held"))); err != nil {
			t.Fatal(err)
		}
		e.exec(`UPDATE repositories SET lifecycle = 'deleting' WHERE key = 'held'`)
		_, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "held")))
		wantCode(t, err, 409, errs.CodeAlreadyExists)
		_, err = web.svc.Patch(ctx, caller, qr("held"), repository.MatchAny(), mergePatch(`{"description":"x"}`))
		wantCode(t, err, 409, errs.CodeConflict)
		got, err := web.svc.Get(ctx, qr("held"))
		if err != nil || got.Repository.Lifecycle != repository.Deleting {
			t.Fatalf("Get = %+v, %v", got.Repository, err)
		}
		list, _ := web.svc.List(ctx, repository.ListFilter{})
		for _, it := range list.Items {
			if it.Repository.Name == qr("held") {
				t.Fatal("a repository being deleted is listed without IncludeDeleting")
			}
		}
		list, _ = web.svc.List(ctx, repository.ListFilter{IncludeDeleting: true})
		found := false
		for _, it := range list.Items {
			found = found || it.Repository.Name == qr("held")
		}
		if !found {
			t.Fatal("IncludeDeleting does not list it")
		}
		// A delete of it joins the job: the worker finishes the deletion.
		res, err := web.svc.Delete(ctx, caller, qr("held"), false)
		if err != nil || res.JobID == "" {
			t.Fatalf("Delete = %+v, %v", res, err)
		}
		if j := e.waitJob(w.App.Queue(), res.JobID); j.State != jobs.StateSucceeded {
			t.Fatalf("job = %+v", j)
		}
		if e.scalar(`SELECT count(*) FROM repositories WHERE key = 'held'`) != 0 {
			t.Fatal("the row is still there")
		}
	})

	t.Run("R-AUTHZ-018 the removal clears the ownership rows after the writes open in the repository have ended", func(t *testing.T) {
		e := e.at(t)
		if _, err := web.svc.Create(ctx, caller, "it", []byte(fmt.Sprintf(genericBody, "owned"))); err != nil {
			t.Fatal(err)
		}
		id := e.scalar(`SELECT id FROM repositories WHERE key = 'owned'`)
		domain := fmt.Sprintf("repo:%d", id)
		const claim = `INSERT INTO quader.package_ownership (domain, format, package_name, state) VALUES ($1, 'generic', $2, 'claimed')`
		e.exec(claim, domain, "first")

		conn, err := pgx.Connect(ctx, testenv.PgDSN(t, e.stack.DatabaseConfig().Name))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = conn.Close(ctx) }()
		write, err := conn.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := write.Exec(ctx, `INSERT INTO quader.packages (repo_id, name, display_name) VALUES ($1, 'second', 'second')`, id); err != nil {
			t.Fatal(err)
		}
		if _, err := write.Exec(ctx, claim, domain, "second"); err != nil {
			t.Fatal(err)
		}
		res, err := web.svc.Delete(ctx, caller, qr("owned"), false)
		if err != nil {
			t.Fatal(err)
		}
		waitFor(t, "the removal of the row to wait for the open write", 10*time.Second, func() bool {
			return e.scalar(`SELECT count(*) FROM pg_locks WHERE NOT granted AND locktype = 'transactionid'
			                    AND $1::int = ANY(pg_blocking_pids(pid))`, conn.PgConn().PID()) == 1
		})
		// The removal holds no ownership row while it waits: a publish locks the row of its name after the repository's.
		if _, err := write.Exec(ctx, `SELECT 1 FROM quader.package_ownership WHERE domain = $1 AND package_name = 'first' FOR UPDATE NOWAIT`, domain); err != nil {
			t.Fatalf("the ownership row of a name while the removal waits: %v", err)
		}
		if err := write.Commit(ctx); err != nil {
			t.Fatal(err)
		}
		if j := e.waitJob(w.App.Queue(), res.JobID); j.State != jobs.StateSucceeded {
			t.Fatalf("job = %+v", j)
		}
		if n := e.scalar(`SELECT count(*) FROM repositories WHERE id = $1`, id); n != 0 {
			t.Fatal("the row is still there")
		}
		if n := e.scalar(`SELECT count(*) FROM package_ownership WHERE domain = $1`, domain); n != 0 {
			t.Fatalf("%d ownership rows of the repository", n)
		}
	})

	t.Run("R-REPO-013 deleting a repository that does not exist is 404", func(t *testing.T) {
		_, err := web.svc.Delete(ctx, caller, qr("never-was"), false)
		wantCode(t, err, 404, errs.CodeRepositoryNotFound)
	})
}
