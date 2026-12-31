package proxy

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/repository"
)

// A client whose own fetch would send it no byte before the commit waits for a background fetch of its file as long as that fetch moves
// (R-REPO-078 rule 1, Q-REPO-733), in the world of takeover_wait_test.go: its clock and timer, bodies of 80 KiB, no wait for a time to
// pass.

// holdingAdapter is a format whose fill hook reads a file before a client gets it.
type holdingAdapter struct{ sharingAdapter }

func (holdingAdapter) InspectsFill(string) bool { return true }
func (holdingAdapter) InspectFill(context.Context, string, *items.Spooled) (any, error) {
	return nil, nil
}

// heldAsks starts a held client's request, one for a range, as the fetch's n-th follower.
func (w *waitWorld) heldAsks(t *testing.T, n int64) <-chan flightResult {
	t.Helper()
	results := make(chan flightResult, 1)
	go func() {
		res, _ := w.e.collapse(context.Background(), w.artifact("file"), &reqState{role: roleLeader, get: true})
		results <- res
	}()
	waitFor(t, func() bool { return w.fl.joined.Load() == n })
	return results
}

// waits waits for the n-th look at the fetch to be set and returns the time to it.
func (w *waitWorld) waits(t *testing.T, n int) time.Duration {
	t.Helper()
	waitFor(t, func() bool { return len(w.timers.started()) == n })
	return w.timers.started()[n-1]
}

// holdsCommits lets the store commit nothing until bothWait. Two clients whose background fetch was cut share the next fetch: in this
// world no entry is ever found, so one that looks only after that fetch has ended would fetch the file once more.
func (w *waitWorld) holdsCommits() { w.items.gate = make(chan struct{}) }

// bothWait waits until one client leads the fetch after the cut and the other has joined it, then lets the store commit.
func (w *waitWorld) bothWait(t *testing.T) {
	t.Helper()
	waitFor(t, func() bool {
		w.e.fmu.Lock()
		defer w.e.fmu.Unlock()
		fl := w.e.flights[flightKeyOf(w.artifact("file"))]
		return fl != nil && fl != w.fl && fl.joined.Load() == 1
	})
	close(w.items.gate)
}

// raises is the signal of a flight whose one request is rq.
func (e *Engine) raises(t *testing.T, f kv.FlightKey, rq Request, st *reqState) {
	t.Helper()
	fl := &flight{}
	defer e.counts(fl, rq, st)()
	e.raiseTakeover(t.Context(), f, rq, fl)
}

func isStored(t *testing.T, what string, results <-chan flightResult) {
	t.Helper()
	if res := within(t, what, 5*time.Second, results); !res.stored {
		t.Fatalf("%s: %+v", what, res)
	}
}

// windowed is an engine that keeps a window of the files it stages for a client.
var windowed = &Engine{o: Options{Config: config.Proxy{StagedFills: config.ProxyStagedFills{ReadWindow: config.MiB}}}}

func TestR_REPO_078_AClientThatIsHeldAnywayIsToldFromOneThatStreams(t *testing.T) {
	whole := &reqState{stream: &stream{}, reader: &taker{}}
	for _, c := range []struct {
		name string
		rq   Request
		st   *reqState
		want client
	}{
		{"a whole file of a format without a hook", Request{Kind: Artifact, Adapter: sharingAdapter{}, Arriving: &ArrivingAnswer{}}, whole, client{spooled: true, staged: true}},
		{"a whole file under a condition only the stored file answers", Request{Kind: Artifact, Adapter: sharingAdapter{}}, &reqState{stream: &stream{}}, client{staged: true}},
		{"the headers alone", Request{Kind: Artifact, Adapter: sharingAdapter{}}, &reqState{}, client{}},
		{"a format's hook reads the file first", Request{Kind: Artifact, Adapter: holdingAdapter{}, Arriving: &ArrivingAnswer{}}, whole, client{}},
		{"a gate judges the stored item", Request{Kind: Artifact, Adapter: sharingAdapter{}, HoldFill: true, Arriving: &ArrivingAnswer{}}, whole, client{}},
		{"a document is no artifact", Request{Kind: Metadata, Adapter: sharingAdapter{}}, &reqState{}, client{spooled: true, staged: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := windowed.clientOf(c.rq, c.st)
			if got != c.want {
				t.Fatalf("%+v, want %+v", got, c.want)
			}
			// the holder of another replica reads the same from the signal
			f := kv.NewFlightKey(7, "", "file", "")
			if key, read := readTakeover(takeoverPayload(f, got)); key != f.String() || read != got {
				t.Fatalf("read back as %q %+v, want %q %+v", key, read, f.String(), got)
			}
		})
	}
}

// A client that asks for a part gets it as its own fetch receives it, from the spooled file or from the window of a staged one, so it takes
// a background fetch over like one that asks for the whole file; but not for a part of what is staged, which no fetch reads back, and of no
// staged file where the replica keeps no window.
func TestR_REPO_078_AClientThatAsksForAPartTakesOverWhatItsOwnFetchReachesFirst(t *testing.T) {
	sum := make([]byte, 32)
	bound := repository.RemoteSettings{Integrity: repository.RemoteIntegrity{ChecksumPolicy: repository.ChecksumVerifyIfAvailable}}
	for _, c := range []struct {
		name   string
		ask    ArrivingAnswer
		begins int64
		rq     Request
		want   client
	}{
		{"a part at the file's start", ArrivingAnswer{}, 0, Request{}, client{spooled: true, staged: true}},
		{"a part behind it", ArrivingAnswer{}, 70_000, Request{}, client{spooled: true, staged: true, from: 70_000}},
		{"the last bytes alone, which wait for the checks", ArrivingAnswer{Suffix: withheldTail}, 0, Request{}, client{}},
		{"more than the last bytes", ArrivingAnswer{Suffix: withheldTail + 1}, 0, Request{}, client{spooled: true, staged: true}},
		{"a tag of a file without a digest", ArrivingAnswer{Tagged: true}, 0, Request{}, client{}},
		{"a tag of a file with one", ArrivingAnswer{Tagged: true}, 0, Request{Remote: Remote{Settings: bound}, Expected: Digests{SHA256: sum}}, client{spooled: true, staged: true}},
	} {
		t.Run("R-REPO-078 "+c.name, func(t *testing.T) {
			rq := c.rq
			rq.Kind, rq.Adapter, rq.Arriving = Artifact, sharingAdapter{}, &c.ask
			st, f := &reqState{reader: &taker{}, begins: c.begins}, kv.NewFlightKey(7, "", "file", "")
			spooled := client{spooled: c.want.spooled}
			for of, got := range map[client]client{c.want: windowed.clientOf(rq, st), spooled: (&Engine{}).clientOf(rq, st)} {
				if got != of {
					t.Errorf("%+v, want %+v", got, of)
				}
				if key, read := readTakeover(takeoverPayload(f, got)); key != f.String() || read != got {
					t.Errorf("read back as %q %+v, want %q %+v", key, read, f.String(), got)
				}
			}
		})
	}
	part := func(from int64) client { return client{spooled: true, staged: true, from: from} }
	for _, c := range []struct {
		name   string
		stages bool
		staged int64
		ranges bool
		c      client
		waits  bool
	}{
		{"a spooled file is taken over", false, 0, true, client{spooled: true}, false},
		{"a staged one is waited for where no window is kept", true, 0, true, client{spooled: true}, true},
		{"one of which nothing is staged is taken over", true, 0, true, part(8 << 10), false},
		{"a part behind what is staged takes it over", true, 4 << 10, true, part(4 << 10), false},
		{"a part that begins in it waits", true, 4 << 10, true, part(4<<10 - 1), true},
		{"a part whose begin is not known waits", true, 4 << 10, true, part(0), true},
		{"one whose rest the upstream does not send alone is taken over", true, 4 << 10, false, part(1), false},
	} {
		t.Run("R-REPO-078 "+c.name, func(t *testing.T) {
			w := newWaitWorld(t, 8<<10, true)
			tr := w.fl.transfer.Load()
			tr.stages, tr.ranges = c.stages, c.ranges
			tr.keep(c.staged)
			// as another replica's client asks: by the payload of the signal
			w.e.onTakeover([]string{takeoverPayload(w.rem.flightKey("file", ""), c.c)}, false)
			if waits := len(w.timers.started()) == 1; waits != c.waits {
				t.Fatalf("the client waits: %v, want %v", waits, c.waits)
			}
			if c.waits {
				w.rest()
			}
			within(t, "the background fetch's end", 5*time.Second, w.bg)
		})
	}
}

func TestR_REPO_078_AHeldClientWaitsForABackgroundFetchAsLongAsItMoves(t *testing.T) {
	const begun, almost = 8 << 10, waitSize - 2<<10

	t.Run("R-REPO-078 a held client waits for a fetch that has just begun, and the upstream is asked once", func(t *testing.T) {
		w := newWaitWorld(t, begun, true)
		results := w.heldAsks(t, 1)
		w.waits(t, 1)
		w.rest()
		isStored(t, "the client's answer", results)
		w.ends(t, 1, takeoverFinished, 0)
	})

	for _, c := range []struct {
		name   string
		length bool
		before func(*waitWorld)
	}{
		{"R-REPO-078 any client waits for one without a length, which streams to nobody", false, func(*waitWorld) {}},
		{"R-REPO-078 any client waits for one whose stage its own fetch would continue", true, func(w *waitWorld) {
			tr := w.fl.transfer.Load()
			tr.ranges = true
			tr.keep(begun)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWaitWorld(t, begun, c.length)
			c.before(w)
			_, results := w.asks(t, 1)
			w.waits(t, 1)
			w.rest()
			isStored(t, "the client's answer", results)
			w.ends(t, 1, takeoverFinished, 0)
		})
	}

	for _, c := range []struct {
		name   string
		before func(*waitWorld)
	}{
		{"R-REPO-078 a held client cuts one that stands still", func(w *waitWorld) { w.clk.advance(takeoverGrace) }},
		{"R-REPO-078 a held client cuts one without an answer yet", func(w *waitWorld) { w.fl.transfer.Store(nil) }},
		{"R-REPO-078 a held client cuts one of a replica that shuts down", func(w *waitWorld) { w.e.Drain(context.Background()) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWaitWorld(t, begun, true)
			c.before(w)
			isStored(t, "the client's answer", w.heldAsks(t, 1))
			if d := w.timers.started(); len(d) != 0 {
				t.Errorf("the client waited: %v", d)
			}
			w.ends(t, 2, takeoverCut, begun)
		})
	}

	for _, c := range []struct {
		name   string
		change func(*waitWorld)
		reason error
	}{
		{"R-REPO-078 one that stops moving is cut two seconds after its last byte", func(w *waitWorld) { w.clk.advance(takeoverGrace / 2) }, errStalled},
		{"R-REPO-078 one whose replica begins to shut down is cut at the next look", func(w *waitWorld) { w.e.Drain(context.Background()) }, errStalled},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWaitWorld(t, begun, true)
			w.clk.advance(takeoverGrace / 4)
			results := w.heldAsks(t, 1)
			if d := w.waits(t, 1); d != takeoverGrace*3/4 {
				t.Errorf("the first look comes after %v, want two seconds after the last byte", d)
			}
			w.clk.advance(takeoverGrace / 4)
			w.timers.run(0)
			if d := w.waits(t, 2); d != takeoverGrace/2 {
				t.Errorf("the second look comes after %v, want two seconds after the last byte", d)
			}
			c.change(w)
			w.timers.run(1)
			isStored(t, "the client's answer", results)
			w.ends(t, 2, takeoverOverdue, begun)
			if rec := w.log.record(t, "a background fetch was cut"); rec == nil || rec["reason"] != c.reason.Error() {
				t.Errorf("the log says %v, want %q", rec, c.reason)
			}
		})
	}

	t.Run("R-REPO-078 a client that streams cuts the fetch a held one waits for", func(t *testing.T) {
		w := newWaitWorld(t, begun, true)
		w.holdsCommits()
		held := w.heldAsks(t, 1)
		w.waits(t, 1)
		_, streams := w.asks(t, 2)
		w.bothWait(t)
		isStored(t, "the held client's answer", held)
		isStored(t, "the other client's answer", streams)
		w.ends(t, 2, takeoverCut, begun)
	})

	t.Run("R-REPO-078 a client that streams waits at most two seconds with a held one", func(t *testing.T) {
		w := newWaitWorld(t, almost, true)
		w.holdsCommits()
		held := w.heldAsks(t, 1)
		w.waits(t, 1)
		_, streams := w.asks(t, 2)
		w.waits(t, 2)
		w.timers.run(0) // the held client's look does nothing any more
		w.timers.run(1)
		w.bothWait(t)
		isStored(t, "the held client's answer", held)
		isStored(t, "the other client's answer", streams)
		w.ends(t, 2, takeoverOverdue, almost)
	})
}

func TestR_REPO_078_TheSignalOfATakeOverSaysThatItsClientIsHeld(t *testing.T) {
	const begun = 8 << 10
	w := newWaitWorld(t, begun, true)
	f := w.rem.flightKey("file", "")

	sig := &raised{}
	clients := &Engine{o: Options{Signals: sig, Flights: heldFlights{}, Now: w.clk.now}, slots: newSlots(64, nil), throttled: map[string]time.Time{}}
	clients.raises(t, f, w.artifact("file"), &reqState{})
	rq := w.artifact("file")
	rq.Arriving = &ArrivingAnswer{}
	clients.raises(t, f, rq, &reqState{stream: &stream{}, reader: &taker{}})
	if got, want := sig.all(), cluster.AreaFlightTakeover+" "+f.String(); len(got) != 2 || got[0] != want+".held" || got[1] != want {
		t.Fatalf("signals %q, want the flight's key with the mark and without", got)
	}

	// What names no flight does nothing, a batch without payloads included.
	w.e.onTakeover([]string{f.String() + ".held.held", f.String() + ".other", f.String() + ".from=", f.String() + ".from=0", f.String() + ".from=-1", ".held", ""}, false)
	w.e.onTakeover(nil, true)
	w.e.onTakeover([]string{f.String() + ".held"}, false)
	if n := len(w.timers.started()); n != 1 {
		t.Fatalf("%d waits began, want the marked key's", n)
	}
	// A client of another replica waits for it: neither a client short of a slot nor the end of its pass ends it now.
	w.e.onYield([]string{"7"}, false)
	w.rest()
	isStored(t, "the background fetch", w.bg)
	w.ends(t, 1, takeoverFinished, 0)
}

// A read that waits for the upstream is silence; the time in which the fetch stores a part and reads nothing is not (Q-REPO-733).
func TestR_REPO_078_OnlyAReadThatWaitsForTheUpstreamIsSilence(t *testing.T) {
	clk := newFakeClock()
	tr := newTransfer(clk.now, clk.now(), 1000, 1000, "")
	tr.ask()
	clk.advance(3 * time.Second)
	if got := tr.silence(); got != 3*time.Second {
		t.Errorf("silence of a read of 3 s = %v", got)
	}
	tr.add(10)
	clk.advance(time.Minute)
	if got := tr.silence(); got != 0 {
		t.Errorf("silence while nothing is read = %v, want none", got)
	}
}
