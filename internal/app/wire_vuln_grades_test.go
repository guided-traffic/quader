package app

import (
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/meta"
)

// wakeRunner stands in for the database of a gradeWaker: it counts the transactions fire opens to enqueue vuln-grade and runs none.
type wakeRunner struct {
	calls int
	err   error
}

func (r *wakeRunner) InTx(context.Context, func(meta.Tx) error) error {
	r.calls++
	return r.err
}

// afterTx is a transaction attempt that counts its After hooks.
type afterTx struct {
	meta.TxState
	afters int
}

func (tx *afterTx) After(fn func()) {
	tx.afters++
	tx.TxState.After(fn)
}

// TestR_UI_094_AWriteWakesTheGradeJobOncePerCommitAndReplica: what the sort by grade reads is written by vuln-grade, which a write wakes
// through poke (Q-UI-373). A transaction that pokes twice, as a copy's OnItemsCopied and a commit hook do, registers one wake-up; nothing
// is enqueued before the commit nor after a rollback; a second commit within gradeWakeDelay is the waiting job's to grade; a failed enqueue
// lets the next write try again; a replica without a job queue (a nil waker) and a call without a transaction do nothing. Milliseconds, no
// database.
func TestR_UI_094_AWriteWakesTheGradeJobOncePerCommitAndReplica(t *testing.T) {
	db := &wakeRunner{}
	w := &gradeWaker{db: db, log: slog.New(slog.DiscardHandler)}
	h := &gradeHooks{inner: items.NoHooks{}, w: w}

	tx := &afterTx{}
	if err := h.OnItemsCopied(t.Context(), tx, items.CopiedEvent{}); err != nil {
		t.Fatal(err)
	}
	if err := h.OnCommit(t.Context(), tx, items.CommitEvent{}); err != nil {
		t.Fatal(err)
	}
	if tx.afters != 1 || db.calls != 0 {
		t.Fatalf("a copy and a commit in one transaction: %d wake-ups registered, %d enqueued before the commit; want 1 and 0", tx.afters, db.calls)
	}
	tx.RunAfter()
	if db.calls != 1 {
		t.Fatalf("the commit enqueued %d times, want 1", db.calls)
	}

	rolled := &afterTx{}
	w.poke(rolled)
	rolled.RunRollback()
	if db.calls != 1 {
		t.Errorf("a rolled-back transaction enqueued: %d", db.calls)
	}

	again := &afterTx{}
	w.poke(again)
	again.RunAfter()
	if again.afters != 1 || db.calls != 1 {
		t.Errorf("a second commit within %s: %d wake-ups, %d enqueues; want 1 and 1 (the waiting job grades it)", gradeWakeDelay, again.afters, db.calls)
	}

	w.mu.Lock()
	w.next = time.Now().Add(-time.Second)
	w.mu.Unlock()
	db.err = errors.New("the database is gone")
	failed := &afterTx{}
	w.poke(failed)
	failed.RunAfter()
	db.err = nil
	retry := &afterTx{}
	w.poke(retry)
	retry.RunAfter()
	if db.calls != 3 {
		t.Errorf("after the delay and after a failed enqueue: %d enqueues in all, want 3", db.calls)
	}

	var none *gradeWaker
	none.poke(&afterTx{})
	w.poke(nil)
	if db.calls != 3 {
		t.Errorf("a nil waker or a nil transaction enqueued: %d", db.calls)
	}
}
