//go:build integration

package mirror

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/npmstub"
)

// The slots of the workers' long queues against the real stack (architecture.md R-ARCH-016, Q-HA-583, Q-HA-585, Q-HA-586): two workers that
// claim the download queue with a maximum of four slots, a replica that serves the API, and one npm remote whose stub counts the
// tarballs it sends at once. The rows are single versions of a few hundred bytes. What must run together is held at the stub until the
// test saw it (traffic.hold), never for a time; what runs after it is held 100 ms, so that a download beside it would overlap it.

// workersLoad is GET /api/v1/system/workers as the test reads it.
type workersLoad struct {
	Queues []struct {
		Queue                         string
		Maximum, Slots, Busy, Waiting int
	}
	Workers []struct {
		Name   string
		Queues []struct {
			Queue                string
			Maximum, Slots, Busy int
		}
	}
}

func (r *rig) load(rep *testenv.Replica) workersLoad {
	r.t.Helper()
	a := r.api(rep, http.MethodGet, "/api/v1/system/workers", nil)
	var l workersLoad
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &l) != nil {
		r.t.Fatalf("the workers' load: %d %s", a.Status, a.Body)
	}
	return l
}

func TestR_ARCH_016_AnAdministratorChoosesTheSlotsOfRunningWorkers(t *testing.T) {
	// The background share B is 2; a held tarball is no upstream that stopped answering.
	r := newRig(t, rigOptions{mode: "pull-through", mirror: settings{"concurrency": 4}, remote: map[string]any{
		"limits":        map[string]any{"maxArtifactBytes": nil, "maxMetadataBytes": nil, "maxConcurrentFetches": 8},
		"readTimeoutMs": 2 * holdBound.Milliseconds(),
	}})
	var versions []string
	for i := range 12 {
		versions = append(versions, fmt.Sprintf("1.0.%d", i))
	}
	r.publish("slots-demo", versions...)
	web := r.web("web-1")
	one := []string{`QUADER_JOBS_QUEUES=["downloads"]`, "QUADER_JOBS_WORKERS_DOWNLOADS=4"}
	workers := []*testenv.Replica{r.replica("worker-1", "worker", one...)}
	hold := func(ms int) { r.setStub(npmstub.Mode{DelayMS: map[string]int{"tarball": ms}}) }
	next := 0
	queue := func(t *testing.T, n int) {
		t.Helper()
		for range n {
			a := r.api(web, http.MethodPost, "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+repoKey+"/downloads",
				map[string]any{"level": "version", "name": "slots-demo", "version": versions[next]})
			if a.Status != http.StatusAccepted {
				t.Fatalf("queue %s: %d %s", versions[next], a.Status, a.Body)
			}
			next++
		}
	}
	done := func(t *testing.T) {
		t.Helper()
		testenv.WaitFor(t, "every queued version stored", 30*time.Second, func() bool {
			return r.st.Number(`SELECT count(*) FROM remote_download WHERE state = 'done'`) == int64(next)
		})
	}
	slotsOf := func(rep *testenv.Replica) float64 {
		return testenv.MetricValue(rep.Metrics(t), `quader_jobs_slots{queue="downloads"}`)
	}

	t.Run("two downloads of one remote run at once on one worker", func(t *testing.T) {
		r := r.at(t)
		release := r.traf.hold(t, 0)
		queue(t, 2)
		testenv.WaitFor(t, "two tarballs in flight", 10*time.Second, func() bool { return r.traf.inflight() == 2 })
		l := r.load(web)
		if q := l.Queues[0]; q.Queue != "downloads" || q.Maximum != 4 || q.Slots != 4 || q.Busy != 2 {
			t.Errorf("the queue while two run: %+v", q)
		}
		if len(l.Workers) != 1 || len(l.Workers[0].Queues) != 1 || l.Workers[0].Queues[0].Busy != 2 {
			t.Errorf("the worker while two run: %+v", l.Workers)
		}
		release()
		done(t)
	})

	t.Run("a lower number reaches the running worker and holds its next downloads to one", func(t *testing.T) {
		r := r.at(t)
		put := func(n int) testenv.Answer {
			return r.api(web, http.MethodPut, "/api/v1/system/workers/slots", map[string]any{"slots": map[string]int{"downloads": n}})
		}
		if a := put(5); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("a number above the maximum: %d %s", a.Status, a.Body)
		}
		if a := put(1); a.Status != http.StatusOK {
			t.Fatalf("choose one slot: %d %s", a.Status, a.Body)
		}
		testenv.WaitFor(t, "the worker on one slot", 10*time.Second, func() bool { return slotsOf(workers[0]) == 1 })
		hold(100)
		r.traf.resetPeak()
		queue(t, 3)
		done(t)
		if n := r.traf.peak(); n != 1 {
			t.Errorf("%d tarballs at once on one slot", n)
		}
		if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'system.worker_slots_changed'`); n != 1 {
			t.Errorf("%d events of the change", n)
		}
		if a := put(4); a.Status != http.StatusOK || string(a.Body) != "{\"slots\":{}}\n" && string(a.Body) != `{"slots":{}}` {
			t.Fatalf("the maximum again is no choice: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-REPO-055 the remote's share holds over the slots of two workers", func(t *testing.T) {
		r := r.at(t)
		workers = append(workers, r.replica("worker-2", "worker", one...))
		testenv.WaitFor(t, "both workers on four slots", 10*time.Second, func() bool {
			return slotsOf(workers[0]) == 4 && slotsOf(workers[1]) == 4
		})
		// The first two are held until both are seen; a third over the share would show beside them.
		release := r.traf.hold(t, 0)
		hold(100)
		r.traf.resetPeak()
		queue(t, 7)
		testenv.WaitFor(t, "two tarballs in flight", 10*time.Second, func() bool { return r.traf.inflight() == 2 })
		if n := r.st.Number(`SELECT count(*) FROM remote_download WHERE state = 'running'`); n > 2 {
			t.Errorf("%d rows of the repository run, its share is 2", n)
		}
		release()
		done(t)
		if n := r.traf.peak(); n != 2 {
			t.Errorf("%d tarballs at once over eight slots, the remote's share is 2", n)
		}
	})
}
