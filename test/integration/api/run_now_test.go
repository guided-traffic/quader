//go:build integration

package api

import "testing"

// TestR_OPS_019_RunNowTakesTheWaitingJob: "Run now" of a task whose job waits for a later time moves that job to now and answers 202 with
// it, whichever mode the kind queues in; a job that is due, that runs, or that does something else than asked for answers 409 and stays
// as it is. No worker is live, so a job stays where the test puts it.
//
// Integration, in process against the stack: one web replica, three job rows, no object.
func TestR_OPS_019_RunNowTakesTheWaitingJob(t *testing.T) {
	e := newEnv(t, false)
	c := e.cluster(e.newNode("web-1", nodeOpts{}))
	admin := e.admin.header()

	run := func(t *testing.T, task string, body any, status int) string {
		t.Helper()
		a := send(t, c, "POST", "/api/v1/system/tasks/"+task+"/run", body, admin...)
		if a.Status != status {
			t.Fatalf("%s with %v: %d %s, want %d", task, body, a.Status, a.Body, status)
		}
		id, _ := a.JSON(t)["job"].(map[string]any)["id"].(string)
		if loc := a.Header.Get("Location"); status == 202 && loc != "http://quader.test/api/v1/system/jobs/"+id {
			t.Fatalf("Location %q of the job %s", loc, id)
		}
		return id
	}
	// wait lets the job wait for the retry after its first attempt; due says whether it runs as soon as a worker takes it.
	wait := func(e *env, id string) {
		e.exec("UPDATE quader.job SET state = 'queued', attempt = 1, run_at = now() + interval '1 hour' WHERE id = $1", id)
	}
	due := func(e *env, id string) bool {
		return e.scalar("SELECT count(*) FROM quader.job WHERE id = $1 AND state = 'queued' AND run_at <= now()", id) == 1
	}
	triggered := func(e *env, task, id string) int64 {
		return e.scalar(`SELECT count(*) FROM quader.audit_event WHERE action = 'system.task_triggered' AND resource_id = $1
			AND details->>'jobId' = $2 AND actor_id = $3`, task, id, e.admin.ID)
	}
	same := func(t *testing.T, got, want string) {
		t.Helper()
		if got != want {
			t.Fatalf("the answer names the job %s, want %s", got, want)
		}
	}

	for _, task := range []string{"status-badges", "gc"} { // a coalescing kind and an exclusive one
		t.Run("R-OPS-019 a waiting job of "+task, func(t *testing.T) {
			e := e.at(t)
			id := run(t, task, nil, 202)
			wait(e, id)
			same(t, run(t, task, nil, 202), id)
			if !due(e, id) || triggered(e, task, id) != 2 {
				t.Fatalf("due %v, %d audit events of the trigger, want 2", due(e, id), triggered(e, task, id))
			}
			if n := e.scalar("SELECT attempt FROM quader.job WHERE id = $1", id); n != 1 {
				t.Fatalf("the moved job has %d attempts behind it, want the one it had", n)
			}
			same(t, run(t, task, nil, 409), id) // it is due now
			if n := triggered(e, task, id); n != 2 {
				t.Fatalf("a refused trigger left %d audit events", n)
			}
		})
	}
	gc := ""
	t.Run("R-OPS-019 a running job", func(t *testing.T) {
		e := e.at(t)
		gc = run(t, "gc", nil, 409)
		e.exec("UPDATE quader.job SET state = 'running', locked_until = now() + interval '1 hour' WHERE id = $1", gc)
		same(t, run(t, "gc", nil, 409), gc)
	})
	t.Run("R-OPS-019 a waiting job that does something else", func(t *testing.T) {
		e := e.at(t)
		wait(e, gc)
		for _, c := range []struct {
			task string
			body any
		}{{"gc", map[string]any{"dryRun": true}}, {"gc-full", nil}} {
			before := triggered(e, c.task, gc)
			same(t, run(t, c.task, c.body, 409), gc)
			if due(e, gc) || triggered(e, c.task, gc) != before {
				t.Fatalf("%s with %v moved the waiting job", c.task, c.body)
			}
		}
		same(t, run(t, "gc", map[string]any{"dryRun": false}, 202), gc) // what the job does anyway
		if !due(e, gc) {
			t.Fatal("the same parameters left the job waiting")
		}
	})
	t.Run("R-OPS-019 a waiting dry run is no answer to a run", func(t *testing.T) {
		e := e.at(t)
		e.exec(`UPDATE quader.job SET args = '{"dryRun": true}' WHERE id = $1`, gc)
		wait(e, gc)
		same(t, run(t, "gc", nil, 409), gc)
		if due(e, gc) {
			t.Fatal("the dry run was moved")
		}
		same(t, run(t, "gc", map[string]any{"dryRun": true}, 202), gc)
	})
}
