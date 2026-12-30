package create

import (
	"context"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/backup"
	"github.com/guided-traffic/quader/internal/backup/format"
	"github.com/guided-traffic/quader/internal/backup/target"
)

// R-ARCH-028, R-BAK-009: a panic in a worker of a backup fails that run as an error of the worker does: the run is recorded failed, no
// manifest is written and the snapshot is closed. Unit tier, 0.1 s, two blobs of five bytes.
func TestR_ARCH_028_APanicInAWorkerFailsTheBackup(t *testing.T) {
	for name, build := range map[string]func(e *env) Deps{
		"the copy of a blob": func(e *env) Deps {
			d := e.deps
			d.Source = panickingSource{e.src}
			return d
		},
		"the export of a table": func(e *env) Deps {
			d := e.deps
			d.Snapshot = panickingSnapshots{e.snap}
			return d
		},
	} {
		t.Run(name, func(t *testing.T) {
			e := newEnv(t)
			e.addBlob("alpha")
			e.addBlob("gamma")
			e.build()
			p, err := New(build(e))
			if err != nil {
				t.Fatal(err)
			}
			_, err = p.Create(t.Context(), backup.CreateOptions{})
			if err == nil || !strings.Contains(err.Error(), "panic in ") {
				t.Fatalf("err = %v, want the contained panic", err)
			}
			exitOf(t, err, backup.ExitFailed, "")
			if e.runs.finished != backup.StateFailed || e.hasManifest() || !e.snap.closed {
				t.Fatalf("run %s, manifest %v, snapshot closed %v; want a failed run without a manifest", e.runs.finished, e.hasManifest(), e.snap.closed)
			}
		})
	}
}

// panickingSource panics where a copy is looked at.
type panickingSource struct{ *fakeSource }

func (panickingSource) Stat(context.Context, backup.SourceCopy) (backup.SourceObject, error) {
	panic("a defect of the copy")
}

func (panickingSource) Open(context.Context, backup.SourceCopy, int64, int64) (io.ReadCloser, backup.SourceObject, error) {
	panic("a defect of the copy")
}

func (panickingSource) Ref(backup.SourceCopy) target.ObjectRef { panic("a defect of the copy") }

// panickingSnapshots opens a snapshot whose export panics.
type panickingSnapshots struct{ *fakeSnap }

func (s panickingSnapshots) Open(ctx context.Context, o backup.SnapshotOptions, onLocked func(context.Context) error) (backup.Snapshot, error) {
	if _, err := s.fakeSnap.Open(ctx, o, onLocked); err != nil {
		return nil, err
	}
	return panickingExport(s), nil
}

type panickingExport struct{ *fakeSnap }

func (panickingExport) ExportTable(context.Context, backup.TableInfo, io.Writer) (int64, error) {
	panic("a defect of the export")
}

// R-ARCH-028: a panic in the periodic record of confirmed pool objects is the error the copy phase ends with. Unit tier, 0.01 s, 500
// entries in memory.
func TestR_ARCH_028_APanicInTheRecordOfTheCopiesFailsTheCopy(t *testing.T) {
	c := &copier{r: &runState{d: Deps{Log: slog.New(slog.DiscardHandler), Store: panickingPins{}}}, done: make([]format.BlobEntry, poolBatch)}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	g, gctx := newGroup(ctx, c.r.d.Log)
	stop := c.recording(gctx, time.Millisecond, g.fail)
	<-gctx.Done()
	if err := stop(); err == nil {
		t.Fatal("the record's end does not carry its panic")
	}
	if err := g.Wait(); err == nil || !strings.Contains(err.Error(), "panic in ") {
		t.Fatalf("err = %v, want the contained panic", err)
	}
}

type panickingPins struct{ backup.RunStore }

func (panickingPins) SetPinPools(context.Context, string, []format.BlobEntry) error {
	panic("a defect of the record")
}

// R-ARCH-028: a panic in the abort of one open upload does not keep the others open, nor the run's end. Unit tier, under 0.01 s, no data.
func TestR_ARCH_028_APanicInOneAbortLeavesTheOthersAborted(t *testing.T) {
	var aborted atomic.Int32
	r := &runState{d: Deps{Log: slog.New(slog.DiscardHandler), AbortTimeout: time.Second}}
	r.writers = []target.ObjectWriter{abortWriter{func() { panic("a defect of the abort") }}, abortWriter{func() { aborted.Add(1) }}}
	r.cleanup(t.Context())
	if aborted.Load() != 1 {
		t.Fatalf("%d uploads aborted, want the second one", aborted.Load())
	}
}

type abortWriter struct{ f func() }

func (abortWriter) Write(p []byte) (int, error)                  { return len(p), nil }
func (abortWriter) Close(context.Context) (target.Object, error) { return target.Object{}, nil }
func (w abortWriter) Abort(context.Context) error                { w.f(); return nil }
