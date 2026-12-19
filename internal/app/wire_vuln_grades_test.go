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

// fakeTimers is the clock and the timer of a gradeWaker in a test: the time moves only when the test says, and an owed enqueue runs when
// the test runs the timers.
type fakeTimers struct {
	now  time.Time
	owed []owedWake
}

type owedWake struct {
	at time.Time
	fn func()
}

func (f *fakeTimers) install(w *gradeWaker) {
	f.now = time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	w.now = func() time.Time { return f.now }
	w.after = func(d time.Duration, fn func()) { f.owed = append(f.owed, owedWake{at: f.now.Add(d), fn: fn}) }
}

// run runs the timers at their time.
func (f *fakeTimers) run() {
	owed := f.owed
	f.owed = nil
	for _, o := range owed {
		f.now = o.at
		o.fn()
	}
}

// TestR_UI_094_AWriteWakesTheGradeJobOncePerCommitAndReplica: what the sort by grade reads is written by vuln-grade, which a write wakes
// through poke (Q-UI-373). A transaction that pokes twice, as a copy's OnItemsCopied and a commit hook do, registers one wake-up; nothing
// is enqueued before the commit nor after a rollback; a second commit within gradeWakeDelay enqueues nothing at once; a failed enqueue
// lets the next write try again; a replica without a job queue (a nil waker) and a call without a transaction do nothing. Milliseconds, no
// database.
func TestR_UI_094_AWriteWakesTheGradeJobOncePerCommitAndReplica(t *testing.T) {
	db := &wakeRunner{}
	w := &gradeWaker{db: db, log: slog.New(slog.DiscardHandler)}
	clock := &fakeTimers{}
	clock.install(w)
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

	clock.now = clock.now.Add(gradeWakeDelay)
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

// TestR_UI_094_ACommitWithinTheDelayIsOwedAWakeAtItsEnd: the replica enqueued vuln-grade at T, but the job that waited had been enqueued
// earlier (by another replica, or by the job for the pairs left) and ran at once, reading the due pairs; a commit at T+1 s writes its pair
// after that read. Its wake-up within gradeWakeDelay is owed, not dropped: one enqueue at T+5 s runs the job at once, and a third commit in
// the same delay adds no enqueue. A wake-up that waited for no job read here left the pair to the next write (Q-ARCH-1391). Milliseconds,
// no database.
func TestR_UI_094_ACommitWithinTheDelayIsOwedAWakeAtItsEnd(t *testing.T) {
	db := &wakeRunner{}
	w := &gradeWaker{db: db, log: slog.New(slog.DiscardHandler)}
	clock := &fakeTimers{}
	clock.install(w)
	commit := func() {
		tx := &afterTx{}
		w.poke(tx)
		tx.RunAfter()
	}
	commit()
	clock.now = clock.now.Add(time.Second)
	commit()
	clock.now = clock.now.Add(time.Second)
	commit()
	start := clock.now.Add(-2 * time.Second)
	if db.calls != 1 || len(clock.owed) != 1 || !clock.owed[0].at.Equal(start.Add(gradeWakeDelay)) {
		t.Fatalf("three commits within %s: %d enqueues, owed %+v; want 1 enqueue and one owed at the delay's end", gradeWakeDelay, db.calls, clock.owed)
	}
	clock.run()
	if db.calls != 2 {
		t.Fatalf("at the delay's end: %d enqueues, want 2", db.calls)
	}
	clock.now = clock.now.Add(time.Second)
	commit()
	if db.calls != 2 || len(clock.owed) != 1 {
		t.Errorf("a commit within the delay of the owed enqueue: %d enqueues, %d owed; want 2 and 1", db.calls, len(clock.owed))
	}
}
