package items

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
)

// failingRunner refuses every transaction: PostgreSQL is away.
type failingRunner struct{ calls int }

func (f *failingRunner) InTx(context.Context, func(meta.Tx) error) error {
	f.calls++
	return errors.New("database unavailable")
}

func TestStatsBufferKeepsWhatItCouldNotWrite(t *testing.T) {
	run := &failingRunner{}
	s := NewStats(run, time.Hour, nil)
	t.Run("R-STOR-015 an empty buffer writes nothing", func(t *testing.T) {
		if err := s.Flush(context.Background()); err != nil || run.calls != 0 {
			t.Fatalf("err %v, %d transactions", err, run.calls)
		}
	})
	t.Run("R-STOR-015 counts are aggregated per item in memory", func(t *testing.T) {
		s.Add(7, "user-a")
		s.Add(7, "user-b")
		s.Add(3, "")
		s.mu.Lock()
		defer s.mu.Unlock()
		if e := s.pending[7]; e == nil || e.n != 2 || e.who != "user-b" {
			t.Fatalf("pending[7] = %+v", e)
		}
		if len(s.pending) != 2 {
			t.Fatalf("pending = %v", s.pending)
		}
	})
	t.Run("R-STOR-015 a batch that fails stays in the buffer, merged with what arrived meanwhile", func(t *testing.T) {
		if err := s.Flush(context.Background()); err == nil {
			t.Fatal("the flush did not fail")
		}
		s.Add(7, "user-c")
		if err := s.Flush(context.Background()); err == nil {
			t.Fatal("the flush did not fail")
		}
		s.mu.Lock()
		defer s.mu.Unlock()
		if e := s.pending[7]; e == nil || e.n != 3 || e.who != "user-c" {
			t.Fatalf("pending[7] = %+v: counts were lost", e)
		}
		if e := s.pending[3]; e == nil || e.n != 1 {
			t.Fatalf("pending[3] = %+v", e)
		}
	})
	t.Run("R-STOR-015 a nil buffer counts nothing", func(t *testing.T) {
		var none *Stats
		none.Add(1, "x") // must not panic
	})
}

func TestActivityBufferKeepsWhatItCouldNotWrite(t *testing.T) {
	run := &failingRunner{}
	a := repository.NewActivity(run, time.Hour, nil)
	a.Touch("12")
	a.Touch("12")
	a.Touch("")
	if err := a.Flush(context.Background()); err == nil || run.calls != 1 {
		t.Fatalf("err %v, %d transactions", err, run.calls)
	}
	if err := a.Flush(context.Background()); err == nil || run.calls != 2 {
		t.Fatalf("the activity of repository 12 was dropped by the failed flush: %v, %d transactions", err, run.calls)
	}
	var none *repository.Activity
	none.Touch("1") // must not panic
}

// heldRunner holds each transaction until release is closed or the transaction's context ends: a commit that is on its way.
type heldRunner struct {
	entered          chan struct{}
	release          chan struct{}
	begun, committed atomic.Int64
}

func (h *heldRunner) InTx(ctx context.Context, _ func(meta.Tx) error) error {
	h.begun.Add(1)
	h.entered <- struct{}{}
	select {
	case <-h.release:
		h.committed.Add(1)
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// R-STOR-015, R-REPO-012: a flush of either buffer waits for the batch the buffer's loop is writing, as long as the caller's context
// lives; one whose context ends while it waits says so and takes nothing. The test waits for the loop's transaction and for no clock.
func TestR_STOR_015_R_REPO_012_AFlushWaitsForTheBatchTheLoopWrites(t *testing.T) {
	type buffer interface {
		Start(context.Context)
		Stop()
		Flush(context.Context) error
	}
	for name, open := range map[string]func(meta.Runner) (b buffer, count func()){
		"download statistics": func(r meta.Runner) (buffer, func()) {
			s := NewStats(r, time.Millisecond, nil)
			return s, func() { s.Add(7, "user-a") }
		},
		"repository activity": func(r meta.Runner) (buffer, func()) {
			a := repository.NewActivity(r, time.Millisecond, nil)
			return a, func() { a.Touch("12") }
		},
	} {
		t.Run(name, func(t *testing.T) {
			run := &heldRunner{entered: make(chan struct{}, 4), release: make(chan struct{})}
			b, count := open(run)
			count()
			b.Start(t.Context())
			defer b.Stop()
			<-run.entered // the loop has taken the batch, and nothing is committed
			ended, cancel := context.WithCancel(t.Context())
			cancel()
			if err := b.Flush(ended); !errors.Is(err, context.Canceled) {
				t.Errorf("a flush beside the loop's open transaction answered %v, want its context's error", err)
			}
			count()
			if err := b.Flush(ended); !errors.Is(err, context.Canceled) || run.begun.Load() != 1 {
				t.Errorf("a flush that could not wait answered %v after %d transactions, want its context's error and the loop's one", err, run.begun.Load())
			}
			close(run.release)
			if err := b.Flush(t.Context()); err != nil || run.committed.Load() != 2 {
				t.Errorf("a flush after the release answered %v with %d batches committed, want the loop's and the one counted meanwhile", err, run.committed.Load())
			}
		})
	}
}
