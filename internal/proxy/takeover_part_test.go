package proxy

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/uploads"
)

// A client's part of a file that a background fetch stages (R-REPO-078 rule 1, Q-REPO-166280): behind what is staged it takes the fetch
// over and is read as the client's own fetch goes on from the stage; before it, it waits. The window world with a stager that keeps what a
// cut fill staged: a file of 256 KiB in parts of 64 KiB, of which the upstream sends the second half at the case's word. Milliseconds.

// keepingStager keeps the parts of a cut fill for the next one.
type keepingStager struct {
	windowStager
	mu   sync.Mutex
	kept *uploads.Stage
	// claimed says that a fill holds the stage: whoever looks for it waits.
	claimed atomic.Bool
}

func (s *keepingStager) FindStages(context.Context, int64, string) ([]uploads.Stage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept == nil {
		return nil, nil
	}
	st := *s.kept
	if s.claimed.Load() {
		st.Claimed = time.Millisecond // it never grows: its holder may have died
	}
	return []uploads.Stage{st}, nil
}

// received is what is staged.
func (s *keepingStager) received() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.kept == nil {
		return 0
	}
	return s.kept.Received
}

// stagedWorld is a replica whose background fetch of pkg/a.bin has staged one part and waits for the upstream.
type stagedWorld struct {
	*arrivingWorld
	stager *keepingStager
	timers *timers // the looks at a fetch that somebody waits for: none comes by itself
	bg     *heldBackground
	mu     sync.Mutex
	ranges []string // what the upstream was asked for, in order
	// answers2, when set, holds the answers from the second request on.
	answers2 chan struct{}
}

func newStagedWorld(t *testing.T) *stagedWorld {
	t.Helper()
	const part = 64 << 10
	w := &stagedWorld{arrivingWorld: newWindowWorld(t, 128<<10, nil), stager: &keepingStager{windowStager: windowStager{partStager{part: part}, nil}}}
	w.timers = &timers{}
	w.e.o.Stager, w.e.after = w.stager, w.timers.after
	w.e.settling.perByte = map[string]float64{"/staged": 1} // no fetch of it is almost done (Q-REPO-731)
	w.e.stageFill = func(_ context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error) {
		h, buf := blob.NewHasher(), make([]byte, part)
		received := w.stager.received()
		_, _ = h.Write(w.body[:received])
		for received < arrivingSize {
			n, err := io.ReadFull(body, buf)
			if err != nil {
				return nil, &uploads.CutError{Kept: received, Err: err}
			}
			_, _ = h.Write(buf[:n])
			received += int64(n)
			w.stager.mu.Lock()
			w.stager.kept = &uploads.Stage{Received: received, Facts: *o.Facts}
			w.stager.mu.Unlock()
			o.Recorded(int64(n))
		}
		return hashedFill{blob.Hashed(h.Digests())}, nil
	}
	w.answers = func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		w.ranges = append(w.ranges, r.Header.Get("Range"))
		first := len(w.ranges) == 1
		w.mu.Unlock()
		if !first && w.answers2 != nil {
			<-w.answers2
		}
		from, _ := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(r.Header.Get("Range"), "bytes="), "-"))
		rw.Header().Set("ETag", `"v1"`)
		rw.Header().Set("Accept-Ranges", "bytes")
		rw.Header().Set("Content-Length", strconv.Itoa(arrivingSize-from))
		if from > 0 {
			rw.Header().Set("Content-Range", "bytes "+strconv.Itoa(from)+"-"+strconv.Itoa(arrivingSize-1)+"/"+strconv.Itoa(arrivingSize))
			rw.WriteHeader(http.StatusPartialContent)
		}
		to := arrivingHalf
		if first {
			to = part + 8<<10
		}
		_, _ = rw.Write(w.body[from:to])
		rw.(http.Flusher).Flush()
		select {
		case <-w.rest:
			_, _ = rw.Write(w.body[to:])
		case <-r.Context().Done():
		}
	}
	close(w.items.gate)
	w.bg = w.backgroundUnder(t, "pkg/a.bin", 1)
	waitFor(t, func() bool {
		fl := w.flightOf("pkg/a.bin")
		return fl != nil && w.stager.received() == part && fl.transfer.Load().waitsBehind(part+8<<10)
	})
	return w
}

// asked checks what the upstream was asked for.
func (w *stagedWorld) asked(t *testing.T, want ...string) {
	t.Helper()
	w.mu.Lock()
	defer w.mu.Unlock()
	if !slices.Equal(w.ranges, want) {
		t.Errorf("the upstream was asked for %q, want %q", w.ranges, want)
	}
}

func TestR_REPO_078_APartBehindWhatABackgroundFetchHasStagedIsReadBeforeTheFileIsStored(t *testing.T) {
	w := newStagedWorld(t)
	part := w.get(nil, "Range", "bytes=100000-100999")
	w.whole(t, "the part, before the upstream sent the second half", part, 206, 100000, 101000)
	if sctx := within(t, "the background request's end", 5*time.Second, w.bg.ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
		t.Errorf("the background request ended with %v, want a pre-emption", context.Cause(sctx))
	}
	next := w.get(nil, "Range", "bytes=110000-110999")
	w.whole(t, "the next part, of the same fetch", next, 206, 110000, 111000)
	// Both clients have gone: the fetch that took over runs to its end all the same.
	close(w.rest)
	waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil })
	if _, stored, _ := w.kept.Live(context.Background(), items.RepoRef{}, ""); !stored {
		t.Error("the fetch that took over stored nothing")
	}
	w.asked(t, "", "bytes=65536-")
}

// fillsShare gives the replica a spool of four parts, of which caller holds its share, two parts, until free is called.
func (w *arrivingWorld) fillsShare(t *testing.T, caller string) (free func()) {
	t.Helper()
	sp, err := blob.NewSpool(config.StorageSpool{Dir: t.TempDir(), MaxBytes: 4 * stagedTestPart, MaxPrincipalPercent: 50, MemoryThreshold: 4 << 10})
	if err != nil {
		t.Fatal(err)
	}
	w.e.o.Spool = sp
	h, err := sp.HoldPart(2*stagedTestPart, caller)
	if err != nil {
		t.Fatal(err)
	}
	return h.Release
}

// A client that takes a background fetch over and leaves before its own fetch holds a slot leaves the file to the background fetch that
// runs again, which no other client cuts within the bound of a wait: it continues the stage to the file's end.
func TestR_REPO_078_ABackgroundFetchIsTakenOverOnceWithinTheBoundOfAWait(t *testing.T) {
	for _, answered := range []bool{true, false} {
		t.Run("R-REPO-078 the fetch that runs again has its answer: "+strconv.FormatBool(answered), func(t *testing.T) {
			w := newStagedWorld(t)
			w.stager.claimed.Store(true)
			ctx, leave := context.WithCancel(context.Background())
			gone := w.ask(ctx, &taker{}, nil, "Range", "bytes=100000-100999")
			within(t, "the background request's end", 5*time.Second, w.bg.ended)
			waitFor(t, func() bool { fl := w.flightOf("pkg/a.bin"); return fl != nil && fl.bg == nil })
			leave()
			within(t, "the end of the client that left", 5*time.Second, gone.done)
			waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil })

			w.answers2 = make(chan struct{})
			release := sync.OnceFunc(func() { close(w.answers2) })
			defer release()
			w.stager.claimed.Store(false)
			again := w.backgroundUnder(t, "pkg/a.bin", 1)
			waitFor(t, func() bool { w.mu.Lock(); defer w.mu.Unlock(); return len(w.ranges) == 2 })
			if answered {
				release()
				waitFor(t, func() bool { return w.stager.received() == arrivingHalf })
			}
			part := w.get(nil, "Range", "bytes=200000-200999")
			cuts := func() float64 { return counter(t, w.e.m.takeovers.WithLabelValues(takeoverCut)) }
			waitFor(t, func() bool { return len(w.timers.started()) == 1 || cuts() > 1 })
			if cuts() == 1 {
				w.timers.run(0) // the look at a fetch that has no answer yet, or moves
			}
			release()
			close(w.rest)
			if out := within(t, "the second part", 5*time.Second, part.done); out.err != nil || !*part.fromStore {
				t.Errorf("the second part: %+v, from the stored file %v", out, *part.fromStore)
			}
			within(t, "the end of the background request", 5*time.Second, again.ended)
			w.asked(t, "", "bytes=65536-")
			if n := cuts(); n != 1 {
				t.Errorf("the background fetch was cut %v times, want once", n)
			}
		})
	}
}

func TestR_REPO_078_WhatWasTakenOverIsRememberedForTheBoundOfAWait(t *testing.T) {
	const part = 8 << 10
	begin := func(t *testing.T, ago time.Duration, stages bool) (*waitWorld, func()) {
		t.Helper()
		w := newWaitWorld(t, part, true)
		w.fl.transfer.Load().stages = stages
		f := w.rem.flightKey("file", "")
		w.e.taken.note(f.String(), w.clk.now().Add(-ago), w.e.o.Config.FetchWaitTimeout())
		return w, func() {
			w.e.onTakeover([]string{takeoverPayload(f, client{spooled: true, staged: true, from: part})}, false)
		}
	}
	for _, c := range []struct {
		name   string
		ago    time.Duration
		stages bool
		waits  bool
	}{
		{"a staged file that was taken over just now is waited for", 0, true, true},
		{"one that was longer ago is taken over again", 120 * time.Second, true, false},
		{"a spooled one is taken over again", 0, false, false},
	} {
		t.Run("R-REPO-078 "+c.name, func(t *testing.T) {
			w, asks := begin(t, c.ago, c.stages)
			asks()
			if waits := len(w.timers.started()) == 1; waits != c.waits {
				t.Fatalf("the client waits: %v, want %v", waits, c.waits)
			}
			w.rest()
			within(t, "the background fetch's end", 5*time.Second, w.bg)
		})
	}
	t.Run("R-REPO-078 one without an answer yet is waited for, and taken over once its answer says that it is spooled", func(t *testing.T) {
		w, asks := begin(t, 0, false)
		answer := w.fl.transfer.Swap(nil)
		asks()
		w.timers.run(0)
		if n := len(w.timers.started()); n != 2 {
			t.Fatalf("%d looks at a fetch without an answer, want one after the other", n)
		}
		w.fl.transfer.Store(answer)
		w.timers.run(1)
		within(t, "the background fetch's end", 5*time.Second, w.fl.done)
		w.ends(t, 1, takeoverOverdue, part)
	})
	t.Run("R-REPO-078 a full memory counts every file as taken over until its entries are over", func(t *testing.T) {
		var m takenOver
		now := time.Now()
		for i := range maxTakenOver + 1 {
			m.note(strconv.Itoa(i), now, time.Minute)
		}
		if len(m.at) != maxTakenOver || !m.has("other", now, time.Minute) {
			t.Fatalf("%d files are remembered, want %d and any other counted as one", len(m.at), maxTakenOver)
		}
		if m.has("0", now.Add(time.Minute), time.Minute) || len(m.at) != 0 {
			t.Fatalf("%d files are remembered past their time", len(m.at))
		}
	})
}

func TestR_REPO_078_APartTakesNothingOverThatItsOwnFetchCouldNotBring(t *testing.T) {
	waits := func(t *testing.T, w *stagedWorld, part request) {
		t.Helper()
		waitFor(t, func() bool { return len(w.timers.started()) == 1 || w.flightOf("pkg/a.bin").joined.Load() == 1 })
		close(w.rest)
		if out := within(t, "the part", 5*time.Second, part.done); out.err != nil || out.cut || !*part.fromStore {
			t.Fatalf("the part: %+v, from the stored file %v; want it from the file the background fetch stored", out, *part.fromStore)
		}
		w.asked(t, "")
	}
	t.Run("R-REPO-078 one that begins in what is staged waits for the background fetch", func(t *testing.T) {
		w := newStagedWorld(t)
		waits(t, w, w.get(nil, "Range", "bytes=60000-69999"))
	})
	t.Run("R-REPO-078 one whose caller's share of the spool has no room for a part does", func(t *testing.T) {
		w := newStagedWorld(t)
		defer w.fillsShare(t, "alice")()
		waits(t, w, w.get(by("alice", "pkg/a.bin"), "Range", "bytes=100000-100999"))
	})
}

// A flight that waits for a background fetch of another replica tells it, once a second for each kind of client, what its clients would get
// of a fetch of their own. A client whose signal was left out, or who joins and would get more, is heard at the flight's next look.
func TestR_REPO_078_AWaitingFlightTellsTheHolderOfItsPartsAtItsNextLook(t *testing.T) {
	const second = 1001 * time.Millisecond
	newWorld := func(t *testing.T) (*farWorld, *fakeClock, func(...string)) {
		t.Helper()
		w, clk := newFarWorld(t), newFakeClock()
		w.e.o.Now = clk.now
		w.other.background.Store(true)
		w.other.marked.Store(false)
		return w, clk, func(marks ...string) {
			t.Helper()
			want := make([]string, len(marks))
			for i, m := range marks {
				want[i] = cluster.AreaFlightTakeover + " " + w.rem.flightKey("pkg/a.bin", "").String() + m
			}
			if got := w.sig.all(); !slices.Equal(got, want) {
				t.Errorf("signals %q, want %q", got, want)
			}
		}
	}
	joins := func(t *testing.T, w *farWorld, n int64) {
		t.Helper()
		waitFor(t, func() bool { return w.flightOf("pkg/a.bin").joined.Load() == n })
	}
	end := func(t *testing.T, w *farWorld, rs ...request) {
		t.Helper()
		w.storesElsewhere(t)
		w.other.released <- kv.OutcomeStored
		for _, r := range rs {
			within(t, "the end of a request", 5*time.Second, r.done)
		}
	}
	t.Run("R-REPO-078 a part that joins, of those that wait the one that begins last", func(t *testing.T) {
		w, clk, told := newWorld(t)
		first := w.from(0)
		w.waiting(t, 1)
		told("")
		w.looks()
		far, farther := w.from(farFrom), w.from(2*farFrom)
		joins(t, w, 2)
		w.looks()
		told("", ".from=131072")
		clk.advance(second)
		w.looks() // the holder knows of all
		told("", ".from=131072")
		end(t, w, first, far, farther)
	})
	t.Run("R-REPO-078 one whose signal was left out", func(t *testing.T) {
		w, clk, told := newWorld(t)
		first := w.from(farFrom)
		w.waiting(t, 1)
		told(".from=65536")
		next := w.from(2 * farFrom)
		joins(t, w, 1)
		w.looks() // within the second of the first
		told(".from=65536")
		clk.advance(second)
		w.looks()
		told(".from=65536", ".from=131072")
		end(t, w, first, next)
	})
	t.Run("R-REPO-078 a client that asks for the headers, and then one for the file", func(t *testing.T) {
		w, _, told := newWorld(t)
		headers := make(chan struct{})
		go func() {
			defer close(headers)
			_, _ = w.e.collapse(context.Background(), w.artifact("pkg/a.bin"), &reqState{role: roleLeader})
		}()
		w.waiting(t, 1)
		told(".held")
		whole := w.asks()
		joins(t, w, 1)
		w.looks()
		told(".held", "")
		end(t, w, whole)
		<-headers
	})
	for _, round := range []bool{false, true} {
		t.Run("R-REPO-078 nothing while the request that leads could not fetch, and its clients once it can, in a later round: "+strconv.FormatBool(round), func(t *testing.T) {
			w, _, told := newWorld(t)
			free := w.fillsShare(t, "alice")
			defer free()
			w.other.marked.Store(true)
			first := w.get(by("alice", "pkg/a.bin"), "Range", "bytes=100000-100099")
			w.waiting(t, 1)
			far := w.from(2 * farFrom)
			joins(t, w, 1)
			w.looks()
			told()
			if round {
				w.other.reachesBound(t)
				w.waiting(t, 2)
				told()
			}
			free()
			w.looks()
			told(".from=131072")
			end(t, w, first, far)
		})
	}
	t.Run("R-REPO-078 nobody of a flight that waits for a client's fetch", func(t *testing.T) {
		w, _, told := newWorld(t)
		w.other.background.Store(false)
		first := w.from(farFrom)
		w.waiting(t, 1)
		reads := w.other.reads.Load()
		w.looks()
		told()
		if n := w.other.reads.Load(); n != reads {
			t.Errorf("the look read the lock %d times", n-reads)
		}
		end(t, w, first)
	})
}

// A second fetch beside another replica's begins at the file's start: it gives a client of the whole file its bytes sooner, and a part
// none (Q-REPO-85320), whatever a fetch that takes over would do for that part.
func TestR_REPO_026_APartIsNoReasonToFetchBesideAnotherReplica(t *testing.T) {
	w := newFarWorld(t)
	rq := w.artifact("pkg/a.bin")
	rq.Arriving = &ArrivingAnswer{}
	for name, c := range map[string]struct {
		st   *reqState
		want int64
	}{
		"the whole file":             {&reqState{reader: &taker{}, stream: &stream{}}, 1},
		"a part":                     {&reqState{reader: &taker{}, begins: farFrom}, 0},
		"a part at the file's start": {&reqState{reader: &taker{}}, 0},
	} {
		fl := &flight{}
		left := w.e.counts(fl, rq, c.st)
		if n := fl.streams.Load(); n != c.want {
			t.Errorf("%s: %d requests would read a fetch beside the holder's, want %d", name, n, c.want)
		}
		left()
		if len(fl.asks) != 0 || fl.streams.Load() != 0 {
			t.Errorf("%s: a request that left is counted still", name)
		}
	}
}
