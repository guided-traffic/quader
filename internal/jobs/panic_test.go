package jobs

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// panicWorker is a worker with one slot in the queue "short", whose jobs of kind "k" run h against db, with what it logs.
func panicWorker(t *testing.T, db q.DBTX, h Handler) (*Worker, *bytes.Buffer) {
	t.Helper()
	m, err := newMetrics(prometheus.NewRegistry())
	if err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry()
	reg.RegisterKind("k", KindSpec{Handler: h})
	logged := &bytes.Buffer{}
	return &Worker{
		o: WorkerOptions{Main: db, UID: "w", Registry: reg}, m: m, root: t.Context(), log: slog.New(slog.NewTextHandler(logged, nil)),
		running: map[string]*runningJob{}, perQueue: map[string]int{}, slots: map[string]int{"short": 1}, queues: []string{"short"},
		wake: make(chan struct{}, 1),
	}, logged
}

// runOne starts one job as a claim does and waits for its end.
func runOne(t *testing.T, w *Worker) {
	t.Helper()
	w.start(Job{ID: "j", Kind: "k", Queue: "short", Attempt: 1}, time.Now())
	select {
	case <-w.runs.idleCh():
	case <-time.After(5 * time.Second):
		t.Fatal("the run did not end")
	}
}

// R-ARCH-028: a handler's panic fails the attempt, and the log carries its stack. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_AHandlersPanicIsLoggedWithItsStack(t *testing.T) {
	db := &keepingDB{}
	w, logged := panicWorker(t, db, func(context.Context, *Run) error { panic("a defect of the handler") })
	runOne(t, w)
	if len(db.docs) != 1 || !strings.Contains(db.docs[0], "handler panicked: a defect of the handler") {
		t.Fatalf("the job's end is %q, want the panic as the attempt's failure", db.docs)
	}
	if !strings.Contains(logged.String(), "stack=") || !strings.Contains(logged.String(), "TestR_ARCH_028_AHandlersPanicIsLoggedWithItsStack") {
		t.Fatal("the log does not carry the stack of the panic")
	}
}

// R-ARCH-028, R-ARCH-016: a panic while a job's end is written does not end the worker: the slot is free again and the worker no longer
// renews the job's lease, so the reaper returns it. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInAJobsEndGivesTheSlotBack(t *testing.T) {
	w, _ := panicWorker(t, &panickingRows{}, func(context.Context, *Run) error { return context.Canceled })
	runOne(t, w)
	if queues, _ := w.freeSlots(); len(queues) != 1 || w.runningCount() != 0 {
		t.Fatalf("free queues %v, %d running; want the slot given back", queues, w.runningCount())
	}
	var running dto.Metric
	if err := w.m.running.WithLabelValues("k").Write(&running); err != nil || running.GetGauge().GetValue() != 0 {
		t.Fatalf("quader_jobs_running = %v (%v), want 0", running.GetGauge().GetValue(), err)
	}
	select {
	case <-w.wake:
	default:
		t.Fatal("the claim loop is not woken for the free slot")
	}
}

// panickingRows panics where the failure of a job is written.
type panickingRows struct{ keepingDB }

func (*panickingRows) Query(context.Context, string, ...any) (pgx.Rows, error) {
	panic("a defect of the write")
}
