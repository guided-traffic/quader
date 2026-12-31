package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/uploads"
)

// A client's fetch that outlasts the wait of another replica says so on its lock, and a whole download there fetches beside it (R-REPO-026,
// Q-REPO-85320), at the unit tier: the holder's side on a clock and a timer the test moves, the waiter's in the large-file world with a
// stand-in for the other replica's lock. Bodies of 80 KiB; no case waits for a time to pass.

// longWorld is a client's flight that holds its lock and receives a file.
type longWorld struct {
	e      *Engine
	clk    *fakeClock
	timers *timers
	fl     *flight
	marks  int
	ran    int      // the timers that have run
	f      *fetcher // the fetch
	free   bool     // what the holder said last of a fetch that may be followed
}

// newLongWorld begins the fetch of a file of size bytes, below zero for one without an announced length, on a replica whose waits end
// after ten seconds. The upstream took a minute to answer, which is no part of the pace.
func newLongWorld(size int64, bg *bgSlot) (*longWorld, *transfer) {
	w := &longWorld{clk: newFakeClock(), timers: &timers{}, fl: &flight{bg: bg}}
	w.e = &Engine{o: Options{Now: w.clk.now, Config: config.Proxy{FetchWaitTimeoutSeconds: 10}}, m: newMetrics(nil), after: w.timers.after}
	w.e.settling.perByte = map[string]float64{"": 0}
	w.e.shortenHold = func(*kv.FlightHold, time.Duration) { w.marks++ }
	w.e.followHold = func(_ *kv.FlightHold, on bool) { w.free = on }
	w.fl.lock.Store(new(kv.FlightHold))
	rq := Request{Kind: Artifact, slot: bg}
	w.f = &fetcher{e: w.e, rq: rq, st: &reqState{}, fl: w.fl, sentAt: w.clk.now()}
	w.clk.advance(time.Minute)
	w.f.measure(&http.Response{ContentLength: size, Header: http.Header{}, Body: http.NoBody})
	return w, w.fl.transfer.Load()
}

// step lets d pass, in which n bytes arrive, and then the next read wait; the holder looks at its fetch at the end.
func (w *longWorld) step(tr *transfer, d time.Duration, n int) {
	w.clk.advance(d)
	tr.add(n)
	tr.ask()
	w.looks()
}

// looks runs the holder's timer, if one is set.
func (w *longWorld) looks() {
	if n := len(w.timers.started()); n > w.ran {
		w.ran = n
		w.timers.run(n - 1)
	}
}

func TestR_REPO_026_AHolderSaysWhenItsFetchOutlastsTheWait(t *testing.T) {
	const half = paceWindow / 2
	for _, c := range []struct {
		name string
		size int64
		bg   *bgSlot
		run  func(*longWorld, *transfer)
		want int
	}{
		{"a rest that takes longer than the wait marks the lock, once", 10_000, nil, func(w *longWorld, tr *transfer) {
			for range 4 {
				w.step(tr, half, 100)
			}
		}, 1},
		{"one that ends inside the wait does not", 1_000, nil, func(w *longWorld, tr *transfer) {
			for range 4 {
				w.step(tr, half, 100)
			}
		}, 0},
		{"one that slows down does then", 1_000, nil, func(w *longWorld, tr *transfer) {
			w.step(tr, half, 100)
			w.step(tr, half, 100)
			if w.marks != 0 {
				t.Error("the lock was marked before the transfer slowed down")
			}
			w.step(tr, half, 10)
			w.step(tr, half, 10)
		}, 1},
		{"the time to store the file counts", 1_000, nil, func(w *longWorld, tr *transfer) {
			w.e.settling.perByte[""] = 0.011 // 11 s
			w.step(tr, half, 500)
		}, 1},
		{"one whose upstream sent nothing for a second does", 1_000, nil, func(w *longWorld, tr *transfer) {
			w.step(tr, half, 900)
			w.clk.advance(paceWindow)
			w.looks()
		}, 1},
		{"one that reads nothing because it stores a part does not", 1_000, nil, func(w *longWorld, tr *transfer) {
			w.clk.advance(half)
			tr.add(900)
			w.clk.advance(paceWindow)
			w.looks()
		}, 0},
		{"one that has every byte and stores them does not", 1_000, nil, func(w *longWorld, tr *transfer) {
			w.step(tr, half, 1_000)
			w.clk.advance(time.Hour)
			w.looks()
		}, 0},
		{"one without an announced length says nothing", -1, nil, func(w *longWorld, tr *transfer) {
			w.step(tr, half, 1)
			w.clk.advance(time.Hour)
			w.looks()
		}, 0},
		{"one that has ended says nothing, though its timer fires still", 10_000, nil, func(w *longWorld, tr *transfer) {
			w.e.endTakeover(w.fl)
			w.step(tr, half, 1)
		}, 0},
		{"a background fetch is left to its take-over", 10_000, &bgSlot{kind: Artifact}, func(w *longWorld, tr *transfer) {
			w.step(tr, half, 1)
		}, 0},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w, tr := newLongWorld(c.size, c.bg)
			c.run(w, tr)
			if w.marks != c.want {
				t.Fatalf("the lock was marked %d times, want %d", w.marks, c.want)
			}
		})
	}

	t.Run("R-REPO-026 it looks a quarter of a second after the body began, and every half second then", func(t *testing.T) {
		w, tr := newLongWorld(1_000, nil)
		w.step(tr, paceFloor, 100)
		w.step(tr, half, 200)
		if d := w.timers.started(); len(d) != 3 || d[0] != paceFloor || d[1] != half || d[2] != half {
			t.Fatalf("it looks after %v", d)
		}
	})
	t.Run("R-REPO-026 a fetch without the lock is not measured", func(t *testing.T) {
		w, _ := newLongWorld(1_000, nil)
		f := &fetcher{e: w.e, rq: Request{Kind: Artifact}, st: &reqState{}, fl: &flight{}}
		if body := f.measure(&http.Response{ContentLength: 1_000, Body: http.NoBody}); body != http.NoBody || f.transfer != nil {
			t.Fatal("the body is measured")
		}
	})
}

// otherReplica is the lock of a flight another replica holds, until it releases it with an outcome. A wait for it reaches its bound when
// the case says so.
type otherReplica struct {
	kv.FlightLock
	marked, background, free atomic.Bool
	waits, reads             atomic.Int64
	released                 chan kv.Outcome
	bound                    chan struct{}
	// broken, closed: the Valkey between them answers no more.
	broken chan struct{}
}

func (o *otherReplica) Acquire(context.Context, kv.FlightKey) (*kv.FlightHold, bool, error) {
	select {
	case <-o.released: // closed: nobody holds it any more
		return new(kv.FlightHold), true, nil
	default:
		return nil, false, nil
	}
}

func (o *otherReplica) AcquireBackground(ctx context.Context, f kv.FlightKey) (*kv.FlightHold, bool, error) {
	return o.Acquire(ctx, f)
}

func (o *otherReplica) Wait(ctx context.Context, _ kv.FlightKey) (kv.Outcome, error) {
	o.waits.Add(1)
	select {
	case out, ok := <-o.released:
		if ok {
			close(o.released)
			return out, nil
		}
		return kv.OutcomeGone, nil
	case <-o.bound:
		return "", context.DeadlineExceeded
	case <-o.broken:
		return "", kv.ErrUnavailable
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

func (o *otherReplica) Marks(context.Context, kv.FlightKey) (kv.Marks, error) {
	o.reads.Add(1)
	select {
	case <-o.broken:
		return kv.Marks{}, kv.ErrUnavailable
	default:
		return kv.Marks{Background: o.background.Load(), Watched: o.marked.Load(), Free: o.free.Load()}, nil
	}
}

func newOtherReplica() *otherReplica {
	return &otherReplica{released: make(chan kv.Outcome, 1), bound: make(chan struct{}), broken: make(chan struct{})}
}

// reachesBound ends the wait for the other replica as proxy.fetch_wait_timeout_seconds does.
func (o *otherReplica) reachesBound(t *testing.T) {
	t.Helper()
	select {
	case o.bound <- struct{}{}:
	case <-time.After(5 * time.Second):
		t.Fatal("no flight waits for the other replica")
	}
}

// besideWorld is a replica whose clients ask for "file", which another replica fetches.
type besideWorld struct {
	*largeWorld
	other  *otherReplica
	timers *timers
	gets   atomic.Int64
}

func newBesideWorld(t *testing.T) *besideWorld {
	t.Helper()
	w := &besideWorld{other: newOtherReplica(), timers: &timers{}}
	w.largeWorld = newLargeWorld(t, func(rw http.ResponseWriter, _ *http.Request) {
		w.gets.Add(1)
		rw.Header().Set("Content-Length", strconv.Itoa(waitSize))
		_, _ = rw.Write(bodyOf(waitSize))
	})
	w.e.o.Flights, w.e.after = w.other, w.timers.after
	w.e.releaseHold = func(*kv.FlightHold, kv.Outcome) {}
	w.e.shortenHold = func(*kv.FlightHold, time.Duration) {}
	return w
}

// part starts a client's request that gets nothing early of a fetch of its own: a range the arriving file does not answer.
func (w *besideWorld) part(ctx context.Context) <-chan flightResult {
	results := make(chan flightResult, 1)
	go func() {
		res, _ := w.e.collapse(ctx, w.artifact("file"), &reqState{role: roleLeader, get: true})
		results <- res
	}()
	return results
}

// waiting waits until the flight waits for the other replica for the n-th time.
func (w *besideWorld) waiting(t *testing.T, n int64) {
	t.Helper()
	waitFor(t, func() bool { return w.other.waits.Load() >= n })
}

// storesElsewhere lets the other replica leave its answer. The stand-in for the stored file is a negative entry, which the same checks read.
func (w *besideWorld) storesElsewhere(t *testing.T) {
	t.Helper()
	if err := w.e.neg.record(context.Background(), w.rem, "file", "", http.StatusNotFound, w.e.now()); err != nil {
		t.Error(err)
	}
}

// ends checks how often the upstream was asked, and the reason counted once for a fetch without the lock, "" for none.
func (w *besideWorld) ends(t *testing.T, gets int64, reason string) {
	t.Helper()
	if n := w.gets.Load(); n != gets {
		t.Errorf("the upstream was asked %d times, want %d", n, gets)
	}
	for _, r := range []string{bypassValkey, bypassWaitTimeout, bypassDraining, bypassHolderLong} {
		want := 0.0
		if r == reason {
			want = 1
		}
		if got := counter(t, w.e.m.bypass.WithLabelValues(r)); got != want {
			t.Errorf("quader_flight_lock_bypass_total{reason=%s} = %v, want %v", r, got, want)
		}
	}
}

func TestR_REPO_026_AWholeDownloadFetchesBesideAHolderThatGoesOn(t *testing.T) {
	t.Run("R-REPO-026 it fetches at once where the lock is marked already", func(t *testing.T) {
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		cw, results := w.client(w.artifact("file"))
		isStored(t, "the client's answer", results)
		if n, _ := cw.got(); n != waitSize {
			t.Errorf("the client got %d bytes, want %d", n, waitSize)
		}
		w.ends(t, 1, bypassHolderLong)
	})
	t.Run("R-REPO-026 it fetches at the next look once the holder says so", func(t *testing.T) {
		w := newBesideWorld(t)
		_, results := w.client(w.artifact("file"))
		w.waiting(t, 1)
		if d := w.timers.started(); len(d) != 1 || d[0] != takeoverGrace {
			t.Fatalf("it looks again after %v, want %v", d, takeoverGrace)
		}
		w.timers.run(0) // not marked: it waits on
		w.other.marked.Store(true)
		w.timers.run(1)
		isStored(t, "the client's answer", results)
		w.ends(t, 1, bypassHolderLong)
	})
	t.Run("R-REPO-026 what the holder stored meanwhile is served, and nothing is fetched", func(t *testing.T) {
		w := newBesideWorld(t)
		_, results := w.client(w.artifact("file"))
		w.waiting(t, 1)
		w.storesElsewhere(t)
		w.other.marked.Store(true)
		w.timers.run(0)
		if res := within(t, "the client's answer", 5*time.Second, results); !res.negative {
			t.Fatalf("the client's answer: %+v, want what the holder left", res)
		}
		w.ends(t, 0, "")
	})
	t.Run("R-REPO-026 one that joins the flight of a part turns it", func(t *testing.T) {
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		part := w.part(context.Background())
		w.waiting(t, 1)
		w.timers.run(0)
		if n := w.gets.Load(); n != 0 {
			t.Fatalf("the upstream was asked %d times for a part", n)
		}
		_, whole := w.client(w.artifact("file"))
		waitFor(t, func() bool { return w.flight().streams.Load() == 1 })
		w.timers.run(1)
		isStored(t, "the whole answer", whole)
		isStored(t, "the part's answer", part)
		w.ends(t, 1, bypassHolderLong)
	})
	t.Run("R-REPO-026 one that has left leaves the flight to the part", func(t *testing.T) {
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		part := w.part(context.Background())
		w.waiting(t, 1)
		ctx, leave := context.WithCancel(context.Background())
		gone := make(chan struct{})
		go func() {
			defer close(gone)
			rq := w.artifact("file")
			rq.Arriving = &ArrivingAnswer{}
			_, _ = w.e.collapse(ctx, rq, &reqState{role: roleLeader, get: true, stream: &stream{}, reader: &taker{}})
		}()
		fl := w.flight()
		waitFor(t, func() bool { return fl.streams.Load() == 1 })
		leave()
		<-gone
		w.timers.run(0)
		w.storesElsewhere(t)
		w.other.released <- kv.OutcomeStored
		if res := within(t, "the part's answer", 5*time.Second, part); !res.negative {
			t.Fatalf("the part's answer: %+v, want what the holder left", res)
		}
		w.ends(t, 0, "")
	})
	// Another fill of the item runs and renews its claim. Its stage could be continued as far as the look-up can tell.
	staged := func(w *besideWorld) *oneStage {
		st := uploads.Stage{Received: 1, Claimed: 20 * time.Second, Facts: uploads.StageFacts{
			Source: sourceKey(w.rem.Settings, &url.URL{Scheme: "http", Host: strings.TrimSuffix(strings.TrimPrefix(w.rem.Settings.URL, "http://"), "/"), Path: "/file"}),
			ETag:   `"v1"`, Length: waitSize,
		}}
		renewed := st
		renewed.Claimed++
		s := &oneStage{found: []uploads.Stage{st, renewed}}
		w.e.o.Stager = s
		return s
	}
	t.Run("R-REPO-026 it looks for no stage of the fill that runs", func(t *testing.T) {
		w := newBesideWorld(t)
		s := staged(w)
		w.other.marked.Store(true)
		_, results := w.client(w.artifact("file"))
		isStored(t, "the client's answer", results)
		w.ends(t, 1, bypassHolderLong)
		if n := s.asked.Load(); n != 0 {
			t.Errorf("the stager was asked %d times for a stage", n)
		}
	})
	t.Run("R-STOR-118 a fetch at the bound's end does look for one", func(t *testing.T) {
		w := newBesideWorld(t)
		s := staged(w)
		s.found[0].Facts.Source = "another address" // which decides at the first look
		part := w.part(context.Background())
		w.other.reachesBound(t)
		isStored(t, "the part's answer", part)
		w.ends(t, 1, bypassWaitTimeout)
		if n := s.asked.Load(); n != 1 {
			t.Errorf("the stager was asked %d times for a stage, want once", n)
		}
	})
	t.Run("R-REPO-026 not beside a background fetch, which knows of the client", func(t *testing.T) {
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		w.other.background.Store(true)
		_, results := w.client(w.artifact("file"))
		w.waiting(t, 1)
		w.timers.run(0)
		w.storesElsewhere(t)
		w.other.released <- kv.OutcomeStored
		if res := within(t, "the client's answer", 5*time.Second, results); !res.negative {
			t.Fatalf("the client's answer: %+v, want what the holder left", res)
		}
		w.ends(t, 0, "")
	})
}

// R-REPO-026: every look at the lock of another replica's holder is one read, whatever is asked of it, so that its answers are those of one
// holder.
func TestR_REPO_026_ALookAtTheHoldersLockIsOneRead(t *testing.T) {
	for _, c := range []struct {
		name                     string
		background, free, stream bool
		by                       waitsFor
		ends                     error
	}{
		{"a background fetch that lets a client wait", true, false, true, waitsForBackground, nil},
		{"a client's that moves unpaced, for a part far into the file", false, true, false, waitsForClient, nil},
		{"a client's that is paced, for such a part", false, false, false, waitsForNobody, errFollowed},
		{"a client's, for a whole download", false, false, true, waitsForNobody, errBeside},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w := newBesideWorld(t)
			w.other.marked.Store(true)
			w.other.background.Store(c.background)
			w.other.free.Store(c.free)
			fl, f := &flight{}, w.rem.flightKey("file", "")
			if c.stream {
				fl.streams.Store(1)
				fl.near.Store(1)
			}
			if by := w.e.waitsOn(context.Background(), f, fl); by != c.by || w.other.reads.Load() != 1 {
				t.Errorf("the end of the bound: %d after %d reads, want %d after 1", by, w.other.reads.Load(), c.by)
			}
			ctx, end := context.WithCancelCause(context.Background())
			defer end(nil)
			w.e.lookBeside(ctx, f, fl, !c.stream, end)
			if cause := context.Cause(ctx); !errors.Is(cause, c.ends) || w.other.reads.Load() != 2 {
				t.Errorf("the look: %v after %d reads, want %v after 1", cause, w.other.reads.Load()-1, c.ends)
			}
		})
	}
}

// flight is the flight of "file" on this replica.
func (w *besideWorld) flight() *flight {
	w.e.fmu.Lock()
	defer w.e.fmu.Unlock()
	return w.e.flights[flightKeyOf(w.artifact("file"))]
}

// asking are the requests that get nothing of a fetch beside the holder: each starts one for "file".
var asking = []struct {
	name string
	ask  func(*testing.T, *besideWorld) <-chan flightResult
}{
	{"a part", func(_ *testing.T, w *besideWorld) <-chan flightResult { return w.part(context.Background()) }},
	{"a client held until the file is stored", func(_ *testing.T, w *besideWorld) <-chan flightResult {
		rq := w.artifact("file")
		rq.HoldFill = true
		_, results := w.client(rq)
		return results
	}},
	{"a background fetch", func(t *testing.T, w *besideWorld) <-chan flightResult {
		_, results := w.background(t, "file")
		return results
	}},
}

// Whoever does not fetch beside a client's holder that says that it goes on fetches when the bound ends, but for a part far into the file
// (farpart_test.go). A background fetch that lets a client wait is waited for longer (Q-REPO-734), with a look at the entry each time the
// bound ends.
func TestR_REPO_026_APartKeepsTheBoundBesideAHolderThatGoesOn(t *testing.T) {
	for _, c := range asking {
		t.Run("R-REPO-026 "+c.name+" fetches for itself when the bound ends", func(t *testing.T) {
			w := newBesideWorld(t)
			w.other.marked.Store(true)
			results := c.ask(t, w)
			w.other.reachesBound(t)
			isStored(t, "the answer", results)
			w.ends(t, 1, bypassWaitTimeout)
		})
	}
	t.Run("R-REPO-026 what the holder stores before the bound ends is served, and nothing is fetched", func(t *testing.T) {
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		results := w.part(context.Background())
		w.waiting(t, 1)
		w.storesElsewhere(t)
		w.other.released <- kv.OutcomeStored
		w.servedFromTheHolder(t, results)
	})
	t.Run("R-REPO-026 without the mark the bound holds", func(t *testing.T) {
		w := newBesideWorld(t)
		results := w.part(context.Background())
		w.other.reachesBound(t)
		isStored(t, "the part's answer", results)
		w.ends(t, 1, bypassWaitTimeout)
	})
	t.Run("R-REPO-026 a mark on a document's lock delays its refresh no longer than the bound", func(t *testing.T) {
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		w.other.background.Store(true)
		rq := w.artifact("file")
		rq.Kind = Metadata
		done := make(chan struct{})
		go func() {
			defer close(done)
			_, _ = w.e.collapse(context.Background(), rq, &reqState{role: roleLeader})
		}()
		w.other.reachesBound(t)
		within(t, "the document's fetch", 5*time.Second, done)
		w.ends(t, 1, bypassWaitTimeout)
	})

	// behind begins a client's request for a part, or for the whole file, behind a background fetch that knows of the client.
	behind := func(t *testing.T, whole bool) (*besideWorld, <-chan flightResult) {
		t.Helper()
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		w.other.background.Store(true)
		if whole {
			_, results := w.client(w.artifact("file"))
			return w, results
		}
		return w, w.part(context.Background())
	}
	for name, whole := range map[string]bool{"a part": false, "a whole download": true} {
		t.Run("R-REPO-078 "+name+" waits past the bound for a background fetch that lets it wait", func(t *testing.T) {
			w, results := behind(t, whole)
			w.other.reachesBound(t)
			w.other.reachesBound(t)
			w.waiting(t, 3)
			w.storesElsewhere(t)
			w.other.released <- kv.OutcomeStored
			w.servedFromTheHolder(t, results)
		})
	}
	t.Run("R-REPO-078 what was stored while that lock stands is served when the bound ends", func(t *testing.T) {
		w, results := behind(t, false)
		w.waiting(t, 1)
		w.storesElsewhere(t)
		w.other.reachesBound(t)
		w.servedFromTheHolder(t, results)
	})
	t.Run("R-REPO-078 a background holder that failed past the bound lets it take the lock and fetch", func(t *testing.T) {
		w, results := behind(t, false)
		w.other.reachesBound(t)
		w.waiting(t, 2)
		w.other.released <- kv.OutcomeFailed
		isStored(t, "the part's answer", results)
		w.ends(t, 1, "")
	})
}

// servedFromTheHolder checks that a request got what the other replica left, and that nothing was fetched.
func (w *besideWorld) servedFromTheHolder(t *testing.T, results <-chan flightResult) {
	t.Helper()
	if res := within(t, "the answer", 5*time.Second, results); !res.negative {
		t.Fatalf("the answer: %+v, want what the holder left", res)
	}
	w.ends(t, 0, "")
}
