package bastionmain

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"
)

// signBook is the store of a watch under test: it keeps what was raised and fails while err is set.
type signBook struct {
	mu     sync.Mutex
	raised []Cases
	quiet  int
	err    error
	called chan struct{}
}

func (b *signBook) Raise(_ context.Context, c Cases) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.called != nil {
		b.called <- struct{}{}
	}
	if b.err != nil {
		return b.err
	}
	b.raised = append(b.raised, c)
	return nil
}

func (b *signBook) CloseQuiet(context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.quiet++
	return nil
}

// testClock is a clock a test moves.
type testClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *testClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }

func (c *testClock) add(d time.Duration) { c.mu.Lock(); defer c.mu.Unlock(); c.at = c.at.Add(d) }

func newTestClock() *testClock { return &testClock{at: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)} }

func aCase(id string) Case {
	return Case{Bastion: "edge", BastionID: id, Rule: SignForbiddenCall, Seen: SignSeen{What: "credential"}}
}

// TestR_BAS_9350_TheWatchWritesARuleOnceAMinute: a flood of cases is one row's count, written at once and then once a minute; a failed
// write loses no count; two registrations are two rows; the stop writes what waits; and the quiet signs are looked at once an hour.
func TestR_BAS_9350_TheWatchWritesARuleOnceAMinute(t *testing.T) {
	ctx, clock, book := context.Background(), newTestClock(), &signBook{}
	w := NewWatch(WatchOptions{Signs: book, Now: clock.now})
	want := func(step string, counts ...int64) {
		t.Helper()
		got := make([]int64, 0, len(counts))
		for _, c := range book.raised {
			got = append(got, c.Count)
		}
		if !slices.Equal(got, counts) {
			t.Fatalf("%s: written %v, want %v", step, got, counts)
		}
	}

	for range 1000 {
		w.Note(aCase("a"))
	}
	clock.add(2 * time.Second)
	w.write(ctx, false)
	want("the first write", 1000)
	if c := book.raised[0]; c.FirstAge != 2*time.Second || c.LastAge != 2*time.Second || c.Seen.What != "credential" {
		t.Fatalf("written %+v", c)
	}
	w.Note(aCase("a"))
	clock.add(30 * time.Second)
	w.write(ctx, false)
	want("half a minute later", 1000)

	book.err = errors.New("no database")
	clock.add(30 * time.Second)
	w.Note(aCase("a"))
	w.write(ctx, false)
	want("a failed write", 1000)
	book.err = nil
	w.Note(aCase("a"))
	clock.add(watchFlush)
	w.write(ctx, false)
	want("the write after it", 1000, 3)
	if c := book.raised[1]; c.FirstAge != 70*time.Second || c.LastAge != watchFlush {
		t.Fatalf("the ages after a failed write: %v and %v", c.FirstAge, c.LastAge)
	}

	w.Note(aCase("b"))
	w.write(ctx, false)
	want("another registration", 1000, 3, 1)
	w.Note(aCase("a"))
	if err := w.Flush(ctx); err != nil {
		t.Fatal(err)
	}
	want("the stop", 1000, 3, 1, 1)

	clock.add(2 * time.Minute)
	w.write(ctx, false)
	if len(w.tally) != 0 {
		t.Fatalf("%d rules are held after they went quiet", len(w.tally))
	}
	for range 3 {
		w.quiet(ctx)
	}
	clock.add(pruneInterval)
	w.quiet(ctx)
	if book.quiet != 2 {
		t.Fatalf("the quiet signs were looked at %d times, want 2", book.quiet)
	}
	w.Note(Case{BastionID: "a", Rule: "other"})
	(*Watch)(nil).Note(aCase("a"))
	if len(w.tally) != 0 {
		t.Fatal("a value that is no rule was counted")
	}
}

// TestR_BAS_9350_TheFirstCaseWakesTheWriter: the first case of a rule is written without waiting for the flush, by a request that waits for
// nothing.
func TestR_BAS_9350_TheFirstCaseWakesTheWriter(t *testing.T) {
	book := &signBook{called: make(chan struct{})}
	w := NewWatch(WatchOptions{Signs: book})
	if err := w.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.Note(aCase("a")) // returns while the store has not answered
	w.Note(aCase("a"))
	select {
	case <-book.called:
	case <-time.After(5 * time.Second):
		t.Fatal("the first case woke nobody")
	}
	go func() {
		for range book.called { //nolint:revive // the writes of the stop are let through
		}
	}()
	if err := w.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := w.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(book.called)
}
