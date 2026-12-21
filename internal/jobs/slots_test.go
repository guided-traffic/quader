package jobs

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// The slots of the long queues (architecture.md R-ARCH-016, Q-HA-583) and the background share across workers (repositories-and-proxy.md
// R-REPO-055, Q-HA-585). Unit tier, milliseconds, no data.

func slotWorker(t *testing.T) *Worker {
	t.Helper()
	m, err := newMetrics(prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	root, cancel := context.WithCancelCause(context.Background())
	t.Cleanup(func() { cancel(nil) })
	w := &Worker{
		o: WorkerOptions{Config: config.Jobs{Workers: config.JobsWorkers{Default: 4, Downloads: 4, Mirror: 2, Index: 2}}}, m: m,
		root: root, wake: make(chan struct{}, 1), running: map[string]*runningJob{}, perQueue: map[string]int{},
	}
	w.resolveQueues()
	return w
}

// free is freeSlots by queue.
func free(w *Worker) map[string]int {
	out := map[string]int{}
	queues, slots := w.freeSlots()
	for i, name := range queues {
		out[name] = int(slots[i])
	}
	return out
}

func gauge(t *testing.T, v *prometheus.GaugeVec, queue string) float64 {
	t.Helper()
	var d dto.Metric
	if err := v.WithLabelValues(queue).Write(&d); err != nil {
		t.Fatal(err)
	}
	return d.Gauge.GetValue()
}

func woken(w *Worker) bool {
	select {
	case <-w.wake:
		return true
	default:
		return false
	}
}

func TestR_ARCH_016_AWorkerFollowsTheChosenSlotsLive(t *testing.T) {
	w := slotWorker(t)
	if got := free(w); !maps.Equal(got, map[string]int{"default": 4, "downloads": 4, "mirror": 2, "index": 2}) {
		t.Fatalf("without a choice a worker runs its maximum: %v", got)
	}
	// The choice applies to the long queues alone, never above the maximum and never below one.
	if !w.SetSlots(map[string]int{"downloads": 2, "mirror": 9, "index": 0, "default": 1}) || !woken(w) {
		t.Fatal("a change of the slots wakes the claim loop")
	}
	if got := w.Slots(); !maps.Equal(got, map[string]int{"default": 4, "downloads": 2, "mirror": 2, "index": 1}) {
		t.Fatalf("slots in force %v", got)
	}
	if w.SetSlots(map[string]int{"downloads": 2, "mirror": 9, "index": 0}) || woken(w) {
		t.Fatal("the same choice changes nothing")
	}

	// Two downloads run. A lower number starts none and ends none; the queue has a place again when the runs are below it.
	ctxA, a := w.register(Job{ID: "a", Queue: "downloads"}, time.Now())
	ctxB, b := w.register(Job{ID: "b", Queue: "downloads"}, time.Now())
	w.SetSlots(map[string]int{"downloads": 1})
	if n, ok := free(w)["downloads"]; ok {
		t.Fatalf("%d free slots above the chosen number", n)
	}
	if ctxA.Err() != nil || ctxB.Err() != nil {
		t.Fatal("lowering the number ended a run")
	}
	if got, busy := gauge(t, w.m.slots, "downloads"), gauge(t, w.m.busy, "downloads"); got != 1 || busy != 2 {
		t.Fatalf("metrics: %v slots, %v busy", got, busy)
	}
	w.forget(a)
	if _, ok := free(w)["downloads"]; ok {
		t.Fatal("one run is left on one slot: none is free")
	}
	w.forget(b)
	if free(w)["downloads"] != 1 {
		t.Fatal("the slot is free after the last run")
	}
	// No choice any more: the maximum again.
	if !w.SetSlots(nil) || free(w)["downloads"] != 4 || w.Slots()["index"] != 2 {
		t.Fatalf("slots in force %v", w.Slots())
	}
}

func TestR_ARCH_016_ALongQueuesMaximumIsWhatTheReplicaClaims(t *testing.T) {
	c := config.Jobs{Workers: config.JobsWorkers{Default: 4, Downloads: 4, Mirror: 2, Index: 0, Contents: 3}, ExcludeQueues: []string{"mirror"}}
	if got := c.LongSlots(); !maps.Equal(got, map[string]int{"downloads": 4, "contents": 3}) {
		t.Fatalf("%v", got)
	}
	for _, name := range config.LongQueues() {
		if _, ok := c.Workers.Count(name); !ok {
			t.Errorf("%s is no queue", name)
		}
	}
}

func TestR_REPO_055_TheWorkersDivideARemotesBackgroundShare(t *testing.T) {
	now := time.Now()
	reads := 0
	var rows []q.BackgroundRunsRow
	var fail error
	b := &BackgroundRuns{log: slog.New(slog.DiscardHandler), now: func() time.Time { return now }, count: func(context.Context) ([]q.BackgroundRunsRow, error) {
		reads++
		return rows, fail
	}}
	ctx := context.Background()
	share := func(want int, share int) {
		t.Helper()
		if got := b.Share(ctx, 7, share); got != want {
			t.Errorf("share %d of %d, want %d", got, share, want)
		}
	}
	share(4, 4) // no other worker: the whole share
	share(4, 4)
	if reads != 1 {
		t.Fatalf("%d reads within two seconds", reads)
	}
	// This worker runs three of four jobs of the repository, another the fourth: 3 and 1 of 4.
	rows = []q.BackgroundRunsRow{{RepoID: 7, Own: 3, Runs: 4}}
	now = now.Add(backgroundRunsEvery)
	share(3, 4)
	share(1, 1) // a share of 1 is one fetch on each worker
	// A failed read keeps the last count.
	fail = errors.New("away")
	now = now.Add(backgroundRunsEvery)
	share(3, 4)
	// A job claimed after the read counts as this worker's one.
	fail, rows = nil, []q.BackgroundRunsRow{{RepoID: 7, Own: 0, Runs: 3}}
	now = now.Add(backgroundRunsEvery)
	share(1, 4)
	// Whatever the division, h workers together take at most B + h - 1.
	for b4 := 1; b4 <= 16; b4++ {
		for x := 1; x <= 6; x++ {
			for y := 1; y <= 6; y++ {
				if sum := part(b4, x, x+y) + part(b4, y, x+y); sum > b4+1 {
					t.Fatalf("B %d over %d and %d runs: %d", b4, x, y, sum)
				}
			}
		}
	}
}
