package jobs

import (
	"bytes"
	"context"
	"log/slog"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// R-ARCH-016: the reaper tells the kind of a job it ended failed, with the job's row; a job that is retried or was cancelled, and a kind
// without the hook, are passed over, and a hook that panics keeps the others from nothing.
func TestR_ARCH_016_TheReaperTellsTheKindOfAJobItEndedFailed(t *testing.T) {
	var told []string
	var logs bytes.Buffer
	reg := NewRegistry()
	handler := func(context.Context, *Run) error { return nil }
	reg.RegisterKind("told", KindSpec{Handler: handler, Reaped: func(_ context.Context, j Job) {
		told = append(told, j.Kind+" "+string(j.Checkpoint))
		if string(j.Checkpoint) == "1" {
			panic("a fault of the hook")
		}
	}})
	reg.RegisterKind("silent", KindSpec{Handler: handler})
	w := &Worker{o: WorkerOptions{Registry: reg}, log: slog.New(slog.NewTextHandler(&logs, nil))}
	w.tellReaped(context.Background(), []q.Job{
		{Kind: "told", State: StateFailed, Checkpoint: []byte("1")},
		{Kind: "told", State: StateQueued, Checkpoint: []byte("2")},
		{Kind: "told", State: StateCancelled, Checkpoint: []byte("3")},
		{Kind: "silent", State: StateFailed},
		{Kind: "unknown", State: StateFailed},
		{Kind: "told", State: StateFailed, Checkpoint: []byte("4")},
	})
	if !slices.Equal(told, []string{"told 1", "told 4"}) {
		t.Errorf("told %v", told)
	}
	if !strings.Contains(logs.String(), "a fault of the hook") {
		t.Errorf("log %s", logs.String())
	}
}
