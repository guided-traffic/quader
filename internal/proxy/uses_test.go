package proxy

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"
)

// recordedUses is a useWriter that keeps what it was asked to write, and refuses the repositories in fail.
type recordedUses struct {
	mu     sync.Mutex
	calls  []int64
	writes map[int64][]useKey
	fail   map[int64]bool
}

func (r *recordedUses) write(_ context.Context, repoID int64, keys []useKey) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail[repoID] {
		return errors.New("database unavailable")
	}
	r.calls = append(r.calls, repoID)
	if r.writes == nil {
		r.writes = map[int64][]useKey{}
	}
	r.writes[repoID] = append(r.writes[repoID], keys...)
	return nil
}

func (r *recordedUses) snapshot() ([]int64, map[int64][]useKey) {
	r.mu.Lock()
	defer r.mu.Unlock()
	w := map[int64][]useKey{}
	for id, k := range r.writes {
		w[id] = slices.Clone(k)
	}
	return slices.Clone(r.calls), w
}

func testUses(rec *recordedUses) *uses {
	return &uses{write: rec.write, pending: map[int64]map[useKey]struct{}{}}
}

// The use of a metadata entry (R-REPO-046) is noted in memory and written in batches, one statement per flush and repository. Unit,
// in-memory, well under a second.
func TestR_REPO_046_TheUseOfADocumentIsWrittenInBatches(t *testing.T) {
	t.Run("one write per repository and flush, each document once", func(t *testing.T) {
		rec := &recordedUses{}
		u := testUses(rec)
		u.note(7, "pkg/b", "")
		u.note(7, "pkg/a", "")
		u.note(7, "pkg/a", "")
		u.note(7, "pkg/a", "gzip")
		u.note(3, "pkg/x", "")
		if err := u.flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		calls, writes := rec.snapshot()
		if !slices.Equal(calls, []int64{3, 7}) {
			t.Fatalf("writes for the repositories %v, want one each in id order", calls)
		}
		want := []useKey{{"pkg/a", ""}, {"pkg/a", "gzip"}, {"pkg/b", ""}}
		if !slices.Equal(writes[7], want) || !slices.Equal(writes[3], []useKey{{"pkg/x", ""}}) {
			t.Fatalf("%v", writes)
		}
		if err := u.flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		if calls, _ := rec.snapshot(); len(calls) != 2 {
			t.Fatalf("an empty buffer wrote: %v", calls)
		}
	})

	t.Run("a repository whose write fails keeps its batch, merged with what arrived, and the others are written", func(t *testing.T) {
		rec := &recordedUses{fail: map[int64]bool{7: true}}
		u := testUses(rec)
		u.note(7, "pkg/a", "")
		u.note(3, "pkg/x", "")
		if err := u.flush(context.Background()); err == nil {
			t.Fatal("the flush did not fail")
		}
		u.note(7, "pkg/b", "")
		rec.mu.Lock()
		rec.fail = nil
		rec.mu.Unlock()
		if err := u.flush(context.Background()); err != nil {
			t.Fatal(err)
		}
		calls, writes := rec.snapshot()
		if !slices.Equal(calls, []int64{3, 7}) || !slices.Equal(writes[7], []useKey{{"pkg/a", ""}, {"pkg/b", ""}}) {
			t.Fatalf("calls %v, writes %v: a use was lost", calls, writes)
		}
	})

	t.Run("the loop writes on its period", func(t *testing.T) {
		rec := &recordedUses{}
		u := testUses(rec)
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); u.loop(ctx, 10*time.Millisecond, slog.New(slog.DiscardHandler)) }()
		u.note(5, "pkg/a", "")
		deadline := time.Now().Add(2 * time.Second)
		for {
			if calls, _ := rec.snapshot(); len(calls) == 1 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the loop wrote nothing")
			}
			time.Sleep(5 * time.Millisecond)
		}
		cancel()
		<-done
	})

	t.Run("a nil buffer notes and writes nothing", func(t *testing.T) {
		var none *uses
		none.note(1, "pkg/a", "")
		if err := none.flush(context.Background()); err != nil {
			t.Fatal(err)
		}
	})
}

// The shutdown (R-ARCH-024): the quiesce ends the engine's loop, and the flush of step 6 writes what the last requests noted. Unit,
// in-memory, well under a second.
func TestR_REPO_046_TheShutdownWritesTheNotedUses(t *testing.T) {
	rec := &recordedUses{}
	e := &Engine{uses: testUses(rec), log: slog.New(slog.DiscardHandler), flights: map[string]*flight{}}
	e.base, e.cancel = context.WithCancel(context.Background())
	if err := e.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.uses.note(9, "pkg/last", "")
	e.Quiesce(context.Background())
	if calls, _ := rec.snapshot(); len(calls) != 0 {
		t.Fatalf("the loop wrote before its period: %v", calls)
	}
	if err := e.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := e.Stop(context.Background()); err != nil {
		t.Fatal(err)
	}
	if calls, writes := rec.snapshot(); !slices.Equal(calls, []int64{9}) || !slices.Equal(writes[9], []useKey{{"pkg/last", ""}}) {
		t.Fatalf("calls %v, writes %v: the shutdown lost the last use", calls, writes)
	}
}

// What is a use (R-REPO-046): a client served a stored document whose recorded use is older than the granularity. A background request
// is the system's work, and a recent use is written already. Unit.
func TestR_REPO_046_AUseIsAClientsDocumentOlderThanTheGranularity(t *testing.T) {
	old := entry{Kind: entryMetadata, UsedAge: 2 * time.Hour}
	for name, tc := range map[string]struct {
		rq   Request
		en   entry
		want bool
	}{
		"a client's request of an entry used two hours ago":   {Request{}, old, true},
		"a client's request of an entry used ten minutes ago": {Request{}, entry{Kind: entryMetadata, UsedAge: 10 * time.Minute}, false},
		"a mirror's pass":         {Request{Priority: PriorityBackground}, old, false},
		"an artifact's entry":     {Request{}, entry{Kind: "artifact", UsedAge: 2 * time.Hour}, false},
		"exactly the granularity": {Request{}, entry{Kind: entryMetadata, UsedAge: UseGranularity}, true},
	} {
		if got := useDue(tc.rq, tc.en); got != tc.want {
			t.Errorf("%s: %v, want %v", name, got, tc.want)
		}
	}
}

// A flush of the metadata uses waits for the batch the loop is writing (R-REPO-046, R-ARCH-032), as long as its caller's context lives;
// one that cannot wait says so and takes nothing. Unit, on the test's own clock, one use in memory.
func TestR_REPO_046_AFlushWaitsForTheBatchTheLoopWrites(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		rec, entered, release := &recordedUses{}, make(chan struct{}, 4), make(chan struct{})
		u := testUses(rec)
		u.write = func(ctx context.Context, repoID int64, keys []useKey) error {
			entered <- struct{}{}
			<-release
			return rec.write(ctx, repoID, keys)
		}
		u.note(7, "pkg/a", "")
		go u.loop(t.Context(), time.Second, slog.New(slog.DiscardHandler))
		<-entered // the loop has taken the batch, and nothing is written
		ended, cancel := context.WithCancel(t.Context())
		cancel()
		if err := u.flush(ended); !errors.Is(err, context.Canceled) {
			t.Errorf("a flush beside the loop's write answered %v, want its context's error", err)
		}
		flushed := make(chan error, 1)
		go func() { flushed <- u.flush(t.Context()) }()
		synctest.Wait()
		if len(flushed) != 0 {
			t.Error("a flush returned while the loop's batch was not written")
		}
		close(release)
		if err := <-flushed; err != nil {
			t.Errorf("the flush after the write: %v", err)
		}
		if calls, _ := rec.snapshot(); !slices.Equal(calls, []int64{7}) {
			t.Errorf("writes for the repositories %v, want the loop's one", calls)
		}
	})
}
