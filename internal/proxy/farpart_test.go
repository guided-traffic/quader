package proxy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/panics"
	"github.com/guided-traffic/quader/internal/repository"
)

// A part that begins a part of a staged fill or more into the file follows a fetch on another replica as long as that moves and nothing of
// its own request paces it (R-REPO-026), at the unit tier: the world of staged_window_test.go, whose part is 64 KiB of a file of 256 KiB,
// behind a stand-in for the other replica's lock. The bound and every look are the case's to let go; no case waits for a time to pass.

const farFrom = 64 << 10 // the part size of the world

type farWorld struct {
	*arrivingWorld
	other  *otherReplica
	timers *timers
	gets   atomic.Int64
}

// newFarWorld is a replica whose clients ask for a file that another replica fetches, whose holder says that its fetch goes on.
func newFarWorld(t *testing.T) *farWorld {
	t.Helper()
	w := &farWorld{arrivingWorld: newWindowWorld(t, arrivingSize, nil), other: newOtherReplica(), timers: &timers{}}
	w.asked = func(string) { w.gets.Add(1) }
	w.e.o.Flights, w.e.after = w.other, w.timers.after
	w.e.releaseHold = func(*kv.FlightHold, kv.Outcome) {}
	w.e.shortenHold = func(*kv.FlightHold, time.Duration) {}
	w.other.marked.Store(true)
	close(w.rest)
	close(w.items.gate)
	return w
}

// from asks for the 100 bytes at off.
func (w *farWorld) from(off int) request {
	return w.get(nil, "Range", "bytes="+strconv.Itoa(off)+"-"+strconv.Itoa(off+99))
}

// waiting waits until the flight waits for the other replica for the n-th time.
func (w *farWorld) waiting(t *testing.T, n int64) {
	t.Helper()
	waitFor(t, func() bool { return w.other.waits.Load() >= n })
}

// storesElsewhere lets the other replica leave its answer. The stand-in for the stored file is a negative entry, which the same checks read.
func (w *farWorld) storesElsewhere(t *testing.T) {
	t.Helper()
	if err := w.e.neg.record(context.Background(), w.rem, "pkg/a.bin", "", http.StatusNotFound, w.e.now()); err != nil {
		t.Error(err)
	}
}

// followed checks that r got what the other replica left, and that this one fetched nothing.
func (w *farWorld) followed(t *testing.T, r request) {
	t.Helper()
	out := within(t, "the part's answer", 5*time.Second, r.done)
	if ee, ok := errs.As(out.err); !ok || ee.Kind != errs.NotFound {
		t.Fatalf("the part's answer: %v, want what the holder left", out)
	}
	w.ends(t, 0, "")
}

// ends checks how often this replica asked the upstream, and the reason counted once for a fetch without the lock, "" for none.
func (w *farWorld) ends(t *testing.T, gets int64, reason string) {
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

// asks asks for pkg/a.bin with the headers.
func (w *farWorld) asks(header ...string) request { return w.get(nil, header...) }

// looks runs the flight's next look at the lock.
func (w *farWorld) looks() { w.timers.run(len(w.timers.started()) - 1) }

// follows asks for a part far into the file beside a holder whose fetch moves unpaced, and brings it past the bound.
func (w *farWorld) follows(t *testing.T) request {
	t.Helper()
	w.other.free.Store(true)
	part := w.from(farFrom)
	w.other.reachesBound(t)
	w.waiting(t, 2)
	return part
}

func TestR_REPO_026_APartFarIntoTheFileFollowsAFetchThatMovesUnpaced(t *testing.T) {
	sum := sha256.Sum256([]byte("the file"))
	for _, c := range []struct {
		name   string
		header []string
	}{
		{"a part that begins at the part size", []string{"Range", "bytes=65536-65635"}},
		{"the rest of the file from there on", []string{"Range", "bytes=65536-"}},
		{"two parts that both begin beyond it", []string{"Range", "bytes=200000-200099, 70000-70099"}},
		{"a part of the file whose digest is announced", []string{"Range", "bytes=65536-", "If-Range", `"` + hex.EncodeToString(sum[:]) + `"`}},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w := newFarWorld(t)
			w.rem.Settings.Integrity.ChecksumPolicy = repository.ChecksumVerifyIfAvailable
			w.other.free.Store(true)
			part := w.get(func(rq *Request) { rq.Expected = Digests{SHA256: sum[:]} }, c.header...)
			w.other.reachesBound(t)
			w.other.reachesBound(t)
			w.waiting(t, 3)
			w.storesElsewhere(t)
			w.other.released <- kv.OutcomeStored
			w.followed(t, part)
		})
	}
	t.Run("R-REPO-026 a holder that was paced and goes on before the bound ends", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.from(farFrom)
		w.waiting(t, 1)
		w.looks() // the mark is off: within the bound that ends nothing
		w.other.free.Store(true)
		w.other.reachesBound(t)
		w.waiting(t, 2)
		w.storesElsewhere(t)
		w.other.released <- kv.OutcomeStored
		w.followed(t, part)
	})
}

func TestR_REPO_026_EveryOtherPartKeepsTheBoundBesideAFetchThatMovesUnpaced(t *testing.T) {
	keeps := func(t *testing.T, w *farWorld, header ...string) {
		t.Helper()
		w.other.free.Store(true)
		part := w.asks(header...)
		w.other.reachesBound(t)
		if out := within(t, "the part's answer", 5*time.Second, part.done); out.err != nil || out.cut {
			t.Fatalf("the part's answer: %+v", out)
		}
		w.ends(t, 1, bypassWaitTimeout)
	}
	for name, header := range map[string][]string{
		"one that begins a byte below the part size":       {"Range", "bytes=65535-65600"},
		"one that begins at the file's start":              {"Range", "bytes=0-99"},
		"one that counts from the end":                     {"Range", "bytes=-100"},
		"two of which one begins below the part size":      {"Range", "bytes=70000-70099, 65535-65600"},
		"two of which one counts from the end":             {"Range", "bytes=70000-70099, -100"},
		"one that an If-Range with another tag sets aside": {"Range", "bytes=70000-", "If-Range", `"another"`},
		"one that an If-Range with a date may set aside":   {"Range", "bytes=70000-", "If-Range", "Thu, 31 Dec 2026 00:00:00 GMT"},
		"a range that ends before it begins":               {"Range", "bytes=70000-69999"},
		"a range that is no number":                        {"Range", "bytes=70000x-"},
		"a range in another unit":                          {"Range", "pages=70000-"},
	} {
		t.Run("R-REPO-026 "+name, func(t *testing.T) { keeps(t, newFarWorld(t), header...) })
	}
	t.Run("R-REPO-026 any on a replica that stages nothing", func(t *testing.T) {
		w := newFarWorld(t)
		w.e.o.Stager = nil
		keeps(t, w, "Range", "bytes=70000-")
	})
	t.Run("R-REPO-026 a far one beside a holder that says nothing of its pace", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.from(farFrom)
		w.other.reachesBound(t)
		if out := within(t, "the part's answer", 5*time.Second, part.done); out.err != nil || out.cut {
			t.Fatalf("the part's answer: %+v", out)
		}
		w.ends(t, 1, bypassWaitTimeout)
	})
}

func TestR_REPO_026_APartThatFollowsAFetchWaitsNoLongerThanItMovesUnpaced(t *testing.T) {
	served := func(t *testing.T, r request) {
		t.Helper()
		if out := within(t, "the answer", 5*time.Second, r.done); out.err != nil || out.cut {
			t.Fatalf("the answer: %+v", out)
		}
	}
	t.Run("R-REPO-026 the holder takes its mark back", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		w.looks() // it stands: the part waits on
		if n := w.gets.Load(); n != 0 {
			t.Fatalf("the upstream was asked %d times beside a fetch that moves unpaced", n)
		}
		w.other.free.Store(false)
		w.looks()
		served(t, part)
		w.ends(t, 1, bypassWaitTimeout)
	})
	t.Run("R-REPO-026 what was stored until then is served, and nothing is fetched", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		w.storesElsewhere(t)
		w.other.free.Store(false)
		w.looks()
		w.followed(t, part)
	})
	t.Run("R-REPO-026 a part at the file's start joins", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		near := w.from(0)
		waitFor(t, func() bool { return w.flightOf("pkg/a.bin").near.Load() == 1 })
		w.looks()
		served(t, part)
		served(t, near)
		w.ends(t, 1, bypassWaitTimeout)
	})
	t.Run("R-REPO-026 a whole download joins", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		whole := w.asks()
		waitFor(t, func() bool { return w.flightOf("pkg/a.bin").streams.Load() == 1 })
		w.looks()
		served(t, whole)
		served(t, part)
		w.ends(t, 1, bypassHolderLong)
	})
	t.Run("R-REPO-026 another fetch stores the file while the lock stands", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		w.storesElsewhere(t)
		w.other.reachesBound(t)
		w.followed(t, part)
	})
	t.Run("R-REPO-026 the holder fails", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		w.other.released <- kv.OutcomeFailed
		served(t, part)
		w.ends(t, 1, "")
	})
	t.Run("R-REPO-026 a new holder that has said nothing yet is waited for", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		w.other.free.Store(false)
		w.other.marked.Store(false)
		w.looks()
		w.storesElsewhere(t)
		w.other.released <- kv.OutcomeStored
		w.followed(t, part)
	})
	t.Run("R-REPO-026 Valkey fails", func(t *testing.T) {
		w := newFarWorld(t)
		part := w.follows(t)
		close(w.other.broken)
		served(t, part)
		w.ends(t, 1, bypassValkey)
	})
	t.Run("R-REPO-026 its last client leaves", func(t *testing.T) {
		w := newFarWorld(t)
		w.other.free.Store(true)
		ctx, leave := context.WithCancel(context.Background())
		part := w.ask(ctx, &taker{}, nil, "Range", "bytes=65536-")
		w.other.reachesBound(t)
		w.waiting(t, 2)
		leave()
		within(t, "the end of the client that left", 5*time.Second, part.done)
		waitFor(t, func() bool { return w.flightOf("pkg/a.bin") == nil })
		w.ends(t, 0, "")
	})
}

// The holder's side, on the clock of beside_test.go: what it says with each look at its fetch.
func TestR_REPO_026_AHolderSaysWhetherItsFetchMovesUnpaced(t *testing.T) {
	const half = paceWindow / 2
	for _, c := range []struct {
		name string
		run  func(*longWorld, *transfer)
		want bool
	}{
		{"one that receives does", func(w *longWorld, tr *transfer) { w.step(tr, half, 100) }, true},
		{"one that stores a part, or the whole file, does", func(w *longWorld, tr *transfer) {
			w.clk.advance(half)
			tr.add(100)
			w.clk.advance(time.Hour)
			w.looks()
		}, true},
		{"one whose upstream is silent does not", func(w *longWorld, tr *transfer) {
			w.step(tr, half, 100)
			w.clk.advance(takeoverGrace)
			w.looks()
		}, false},
		{"one whose upstream sends again does", func(w *longWorld, tr *transfer) {
			w.step(tr, half, 100)
			w.clk.advance(takeoverGrace)
			w.looks()
			w.step(tr, half, 100)
		}, true},
		{"one of a replica that drains does not", func(w *longWorld, tr *transfer) {
			w.step(tr, half, 100)
			w.e.draining.Store(true)
			w.step(tr, half, 100)
		}, false},
		{"one that writes to its client does not", func(w *longWorld, tr *transfer) {
			w.f.tee = &stream{}
			w.step(tr, half, 100)
		}, false},
		{"one at its caller's rate does not", func(w *longWorld, tr *transfer) {
			w.f.paced = true
			w.step(tr, half, 100)
		}, false},
		{"one whose body is not read yet does not", func(w *longWorld, tr *transfer) {
			tr.pace(nil)
			w.step(tr, half, 100)
		}, false},
		{"one that said so and whose next look panics does not", func(w *longWorld, tr *transfer) {
			w.step(tr, half, 100)
			tr.pace(func() bool { panic("a look that does not end") })
			_ = panics.Contain(nil, "the test's look", func() { w.step(tr, half, 100) })
		}, false},
	} {
		t.Run("R-REPO-026 "+c.name, func(t *testing.T) {
			w, tr := newLongWorld(10_000, nil)
			tr.pace(w.f.pacedNow)
			c.run(w, tr)
			if w.free != c.want {
				t.Fatalf("the holder says %v, want %v", w.free, c.want)
			}
		})
	}
	t.Run("R-REPO-026 it says so before the lock is marked, looks on afterwards, and marks it once", func(t *testing.T) {
		w, tr := newLongWorld(10_000, nil)
		tr.pace(w.f.pacedNow)
		w.e.shortenHold = func(*kv.FlightHold, time.Duration) {
			if w.marks++; !w.free {
				t.Error("the lock is marked before the holder said that its fetch moves unpaced")
			}
		}
		for range 4 {
			w.step(tr, half, 100)
		}
		if d := w.timers.started(); w.marks != 1 || len(d) != 5 || d[4] != half {
			t.Fatalf("the lock was marked %d times, the looks are set after %v", w.marks, d)
		}
	})
	t.Run("R-REPO-026 the looks end with the flight", func(t *testing.T) {
		w, tr := newLongWorld(10_000, nil)
		w.step(tr, half, 100)
		w.e.endTakeover(w.fl)
		if w.timers.ended != 1 {
			t.Fatalf("%d timers were ended, want the one that was set", w.timers.ended)
		}
		w.looks()
		if n := len(w.timers.started()); n != 2 {
			t.Fatalf("%d looks were set, want none after the end", n-2)
		}
	})
}

// The fetch of a client that reads the staged file from its window is paced while the window waits for it, and by nothing else; one that
// writes to its client, for want of a window, is paced throughout.
func TestR_REPO_026_AStagedFetchIsFollowedWhileItWaitsForNoClient(t *testing.T) {
	holder := func(t *testing.T, window int64) (*arrivingWorld, func() bool) {
		t.Helper()
		w, clk, timers := newWindowWorld(t, window, nil), newFakeClock(), &timers{}
		w.e.o.Now, w.e.after = clk.now, timers.after
		w.e.o.Flights = &grantingFlights{hold: new(kv.FlightHold)}
		w.e.releaseHold = func(*kv.FlightHold, kv.Outcome) {}
		w.e.shortenHold = func(*kv.FlightHold, time.Duration) {}
		var free bool
		w.e.followHold = func(_ *kv.FlightHold, on bool) { free = on }
		return w, func() bool { timers.run(len(timers.started()) - 1); return free }
	}
	t.Run("R-REPO-026 a window that waits for its client, and goes on", func(t *testing.T) {
		w, looks := holder(t, 64<<10)
		close(w.rest)
		first := w.slowly(t, nil)
		win := w.window(t)
		waitFor(t, win.Waiting)
		if looks() {
			t.Fatal("the holder says that nothing paces a fetch that waits for its client")
		}
		close(first.takes)
		within(t, "the commit", 3*time.Second, w.items.committing)
		if !looks() {
			t.Fatal("the holder does not say that nothing paces a fetch that stores its file")
		}
		close(w.items.gate)
		w.whole(t, "the first client", first, 200, 0, arrivingSize)
	})
	t.Run("R-REPO-026 a client that is written to", func(t *testing.T) {
		w, looks := holder(t, 0)
		first := w.get(ofAlice)
		waitFor(t, func() bool { status, _ := first.has(); return status == 200 })
		if looks() {
			t.Fatal("the holder says that nothing paces a fetch that writes to its client")
		}
		close(w.rest)
		close(w.items.gate)
		w.whole(t, "the first client", first, 200, 0, arrivingSize)
	})
}
