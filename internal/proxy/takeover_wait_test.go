package proxy

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/uploads"
)

// A client that asks for a file whose background fetch is almost done waits for it, at most two seconds (R-REPO-078 rule 1, Q-REPO-731),
// at the unit tier: the large-file world's loopback upstream, whose first request of a file sends as much as the case says when the case
// says so and the rest at its word, on a clock and a timer the test moves. Bodies of 80 KiB; no case waits for a time to pass.

const waitSize = 80 << 10

// timers takes the place of the engine's timer: a case fires it itself.
type timers struct {
	mu    sync.Mutex
	limit []time.Duration
	fire  []func()
	ended int
}

func (c *timers) after(d time.Duration, f func()) func() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limit, c.fire = append(c.limit, d), append(c.fire, f)
	return func() bool { c.mu.Lock(); defer c.mu.Unlock(); c.ended++; return true }
}

func (c *timers) started() []time.Duration {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]time.Duration(nil), c.limit...)
}

func (c *timers) run(i int) {
	c.mu.Lock()
	f := c.fire[i]
	c.mu.Unlock()
	f()
}

// logBuffer is a log several goroutines write.
type logBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.b.Write(p)
}

// record returns the one record with the message, nil for none.
func (l *logBuffer) record(t *testing.T, msg string) map[string]any {
	t.Helper()
	l.mu.Lock()
	defer l.mu.Unlock()
	var out map[string]any
	for _, line := range bytes.Split(bytes.TrimSpace(l.b.Bytes()), []byte("\n")) {
		var rec map[string]any
		if json.Unmarshal(line, &rec) == nil && rec["msg"] == msg {
			if out != nil {
				t.Errorf("%q is logged twice", msg)
			}
			out = rec
		}
	}
	return out
}

func counter(t *testing.T, c prometheus.Metric) float64 {
	t.Helper()
	var m dto.Metric
	if err := c.Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

// waitWorld is a large-file world with one background fetch of "file" that received `first` bytes within a second and
// waits for more.
type waitWorld struct {
	*largeWorld
	clk    *fakeClock
	timers *timers
	log    *logBuffer
	gets   atomic.Int64
	bg     <-chan flightResult
	fl     *flight
	rest   func() // lets the upstream send the rest
}

func newWaitWorld(t *testing.T, first int, length bool) *waitWorld {
	t.Helper()
	w := &waitWorld{clk: newFakeClock(), timers: &timers{}, log: &logBuffer{}}
	begin, rest := make(chan struct{}), make(chan struct{})
	w.rest = sync.OnceFunc(func() { close(rest) })
	w.largeWorld = newLargeWorld(t, func(rw http.ResponseWriter, r *http.Request) {
		n := w.gets.Add(1)
		if length || n > 1 {
			rw.Header().Set("Content-Length", strconv.Itoa(waitSize))
		}
		if n > 1 {
			_, _ = rw.Write(bodyOf(waitSize))
			return
		}
		<-begin
		_, _ = rw.Write(bodyOf(first))
		rw.(http.Flusher).Flush()
		select {
		case <-rest:
			_, _ = rw.Write(bodyOf(waitSize - first))
		case <-r.Context().Done():
		}
	})
	t.Cleanup(w.rest)
	w.e.o.Now, w.e.after, w.e.log = w.clk.now, w.timers.after, slog.New(slog.NewJSONHandler(w.log, nil))
	_, w.bg = w.background(t, "file")
	waitFor(t, func() bool { return w.gets.Load() == 1 })
	w.clk.advance(time.Second)
	close(begin)
	w.e.fmu.Lock()
	w.fl = w.e.flights[flightKeyOf(w.artifact("file"))]
	w.e.fmu.Unlock()
	waitFor(t, func() bool { return w.fl.transfer.Load().waitsBehind(int64(first)) })
	return w
}

// waitsBehind says that n bytes arrived and that the next read waits for the upstream. The silence counts from that read, not from the
// bytes: a clock moved between the two would set it back.
func (t *transfer) waitsBehind(n int64) bool {
	if t == nil {
		return false
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.read == n && !t.asked.IsZero()
}

// asks starts a client's request of the file and returns once it has joined the background fetch as its n-th follower.
func (w *waitWorld) asks(t *testing.T, n int64) (*clientWriter, <-chan flightResult) {
	t.Helper()
	cw, results := w.client(w.artifact("file"))
	waitFor(t, func() bool { return w.fl.joined.Load() == n })
	return cw, results
}

// ends checks what the take-over came to: the upstream's requests, the outcome counted once and the bytes counted as lost.
func (w *waitWorld) ends(t *testing.T, gets int64, outcome string, lost float64) {
	t.Helper()
	if n := w.gets.Load(); n != gets {
		t.Errorf("the upstream was asked %d times, want %d", n, gets)
	}
	for _, o := range []string{takeoverCut, takeoverFinished, takeoverOverdue, takeoverFailed} {
		want := 0.0
		if o == outcome {
			want = 1
		}
		if got := counter(t, w.e.m.takeovers.WithLabelValues(o)); got != want {
			t.Errorf("quader_remote_takeovers_total{outcome=%s} = %v, want %v", o, got, want)
		}
	}
	if got := counter(t, w.e.m.takeoverLost); got != lost {
		t.Errorf("quader_remote_takeover_discarded_bytes_total = %v, want %v", got, lost)
	}
}

func TestR_REPO_078_AClientWaitsForABackgroundFetchThatIsAlmostDone(t *testing.T) {
	const almost, begun = waitSize - 2<<10, 8 << 10

	t.Run("R-REPO-078 two clients wait for one that is almost done, and the upstream is asked once", func(t *testing.T) {
		w := newWaitWorld(t, almost, true)
		_, first := w.asks(t, 1)
		waitFor(t, func() bool { return len(w.timers.started()) == 1 })
		_, second := w.asks(t, 2)
		w.rest()
		for _, results := range []<-chan flightResult{first, second} {
			if res := within(t, "a client's answer", 5*time.Second, results); !res.stored {
				t.Fatalf("a client's answer: %+v", res)
			}
		}
		if res := within(t, "the background fetch's end", 5*time.Second, w.bg); !res.stored {
			t.Fatalf("the background fetch: %+v", res)
		}
		if d := w.timers.started(); len(d) != 1 || d[0] > takeoverGrace || d[0] < takeoverGrace-10*time.Millisecond {
			t.Errorf("the clients' waits are bounded by %v, want one bound just below %v", d, takeoverGrace)
		}
		w.ends(t, 1, takeoverFinished, 0)
	})

	for _, c := range []struct {
		name   string
		first  int
		before func(*waitWorld)
	}{
		{"R-REPO-078 one that is not almost done is cut at once", begun, nil},
		{"R-REPO-078 one that stands still when the client asks is cut at once", almost, func(w *waitWorld) { w.clk.advance(time.Hour) }},
		{"R-REPO-078 one whose file takes longer to store than the client waits is cut at once", almost, func(w *waitWorld) {
			w.e.settling.perByte = map[string]float64{"": takeoverGrace.Seconds() / waitSize}
		}},
		{"R-REPO-078 one of a replica that shuts down is cut at once", almost, func(w *waitWorld) { w.e.Drain(context.Background()) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newWaitWorld(t, c.first, true)
			if c.before != nil {
				c.before(w)
			}
			cw, results := w.asks(t, 1)
			if res := within(t, "the client's answer", 5*time.Second, results); !res.stored {
				t.Fatalf("the client's fetch: %+v", res)
			}
			if n, _ := cw.got(); n != waitSize {
				t.Errorf("the client got %d bytes of its own fetch, want %d", n, waitSize)
			}
			if d := w.timers.started(); len(d) != 0 {
				t.Errorf("the client waited, bounded by %v", d)
			}
			w.ends(t, 2, takeoverCut, float64(c.first))
			rec := w.log.record(t, "a background fetch was cut")
			if rec == nil || rec["reason"] != errTakenOver.Error() || rec["received"] != float64(c.first) || rec["discarded"] != float64(c.first) {
				t.Errorf("the log says %v, want that a client took the fetch over and %d bytes are lost", rec, c.first)
			}
		})
	}

	t.Run("R-REPO-078 one that stalls while the client waits is cut when the wait is over", func(t *testing.T) {
		w := newWaitWorld(t, almost, true)
		cw, results := w.asks(t, 1)
		waitFor(t, func() bool { return len(w.timers.started()) == 1 })
		if n := w.gets.Load(); n != 1 {
			t.Fatalf("the upstream was asked %d times while the client waited, want once", n)
		}
		w.timers.run(0)
		if res := within(t, "the client's answer", 5*time.Second, results); !res.stored {
			t.Fatalf("the client's fetch: %+v", res)
		}
		if n, _ := cw.got(); n != waitSize {
			t.Errorf("the client got %d bytes of its own fetch, want %d", n, waitSize)
		}
		w.ends(t, 2, takeoverOverdue, almost)
		if rec := w.log.record(t, "a background fetch was cut"); rec == nil || rec["reason"] != errOverdue.Error() {
			t.Errorf("the log says %v, want that the fetch did not end in time", rec)
		}
	})

	t.Run("R-REPO-078 a client of another replica waits as one of its own does", func(t *testing.T) {
		w := newWaitWorld(t, almost, true)
		w.e.onTakeover([]string{w.rem.flightKey("file", "").String()}, false)
		if d := w.timers.started(); len(d) != 1 {
			t.Fatalf("%d waits began, want one", len(d))
		}
		w.rest()
		if res := within(t, "the background fetch's end", 5*time.Second, w.bg); !res.stored {
			t.Fatalf("the background fetch: %+v", res)
		}
		w.ends(t, 1, takeoverFinished, 0)
	})
}

// A client that a background fetch of another replica lets wait waits past the bound while that fetch's lock stands (Q-REPO-734). It never
// waits for more than that: here is how such a wait ends without the holder's release (R-REPO-026 step 4), behind the stand-in for the
// other replica's lock of beside_test.go. The bound and every look are the case's to let go. Bodies of 80 KiB, milliseconds.
func TestR_REPO_078_AWaitPastTheBoundEnds(t *testing.T) {
	// behind is a replica whose requests for the file wait for the background fetch of another one.
	behind := func(t *testing.T) *besideWorld {
		t.Helper()
		w := newBesideWorld(t)
		w.other.marked.Store(true)
		w.other.background.Store(true)
		return w
	}
	// renewed is one whose client has waited past the bound once.
	renewed := func(t *testing.T, ctx context.Context) (*besideWorld, <-chan flightResult) {
		t.Helper()
		w := behind(t)
		results := w.part(ctx)
		w.other.reachesBound(t)
		w.waiting(t, 2)
		return w, results
	}
	t.Run("R-REPO-026 with a Valkey that answers no more: it fetches without the lock", func(t *testing.T) {
		w, results := renewed(t, context.Background())
		close(w.other.broken)
		isStored(t, "the answer", results)
		w.ends(t, 1, bypassValkey)
	})
	t.Run("R-REPO-026 with a lock that cannot be read when the bound ends: it fetches", func(t *testing.T) {
		w, results := renewed(t, context.Background())
		w.other.unread.Store(true)
		w.other.reachesBound(t)
		isStored(t, "the answer", results)
		w.ends(t, 1, bypassWaitTimeout)
	})
	t.Run("R-REPO-026 with a replica that drains, when the bound ends: it fetches once", func(t *testing.T) {
		w, results := renewed(t, context.Background())
		w.e.Drain(context.Background())
		w.other.reachesBound(t)
		isStored(t, "the answer", results)
		w.ends(t, 1, bypassWaitTimeout)
		if n := w.other.waits.Load(); n != 2 {
			t.Errorf("the replica waited %d times, want no more than the 2 it had begun when it drained", n)
		}
	})
	t.Run("R-REPO-026 with its last client: nothing is sent", func(t *testing.T) {
		ctx, leave := context.WithCancel(context.Background())
		w, results := renewed(t, ctx)
		leave()
		within(t, "the end of the client that left", 5*time.Second, results)
		waitFor(t, func() bool { return w.flight() == nil })
		w.ends(t, 0, "")
	})
	t.Run("R-REPO-078 with a client that pre-empts the background request which waits: the client's fetch runs", func(t *testing.T) {
		w := behind(t)
		ended, results := w.background(t, "file")
		w.other.reachesBound(t)
		w.waiting(t, 2)
		_, answers := w.client(w.artifact("file"))
		if sctx := within(t, "the background request's end", 5*time.Second, ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
			t.Fatalf("the background request ended with %v, want a pre-emption", context.Cause(sctx))
		}
		if res := within(t, "the background request's result", 5*time.Second, results); res.usable() {
			t.Fatalf("the background request's result: %+v, want none", res)
		}
		w.waiting(t, 3) // the client waits for the other replica now
		w.ends(t, 0, "")
		w.other.released <- kv.OutcomeFailed
		isStored(t, "the client's answer", answers)
		w.ends(t, 1, "")
	})

	for _, c := range []struct {
		name string
		now  func(*testing.T, *besideWorld) // what happens while the wait goes on
		want func(flightResult) bool
	}{
		{"what was stored", func(t *testing.T, w *besideWorld) { w.storesElsewhere(t) }, func(r flightResult) bool { return r.negative }},
		{"the open circuit of the remote", func(_ *testing.T, w *besideWorld) {
			w.e.state.Set(w.rem.id, &repoState{gone: map[string]goneMark{}, hasOpen: true, openUntil: w.e.now().Add(time.Hour)})
		}, func(r flightResult) bool {
			e, ok := errs.As(r.err)
			return ok && e.Code == errs.CodeUpstreamAssumedOffline
		}},
		{"the refusal this replica remembers", func(_ *testing.T, w *besideWorld) {
			now := w.e.now()
			w.e.refusals.Set(refusalKeyOf(w.artifact("file")), refusal{
				err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "refused"), sentAt: now, decidedAt: now, version: w.rem.Repo.Version, holds: true,
			})
		}, func(r flightResult) bool { _, held := heldRefusalOf(r.err); return held }},
	} {
		t.Run("R-REPO-026 with "+c.name+", when the bound ends: that is the answer", func(t *testing.T) {
			w, results := renewed(t, context.Background())
			c.now(t, w)
			w.other.reachesBound(t)
			if res := within(t, "the answer", 5*time.Second, results); !c.want(res) {
				t.Errorf("the answer: %+v", res)
			}
			w.ends(t, 0, "")
		})
	}
}

// The pace of a transfer (Q-REPO-731) on a clock of the test: over the last window, never over less than a quarter of a second, so that
// neither the burst an answer begins with nor the average of a transfer that slowed down makes it almost done. Microseconds.
func TestR_REPO_078_WhatIsLeftIsReadAtThePaceOfTheLastSecond(t *testing.T) {
	type step struct {
		after time.Duration
		bytes int
	}
	for _, c := range []struct {
		name  string
		steps []step
		at    time.Duration // after the last step
		left  time.Duration
		ok    bool
	}{
		{"a burst at the start counts as a quarter of a second's", []step{{time.Millisecond, 500}}, 0, 250 * time.Millisecond, true},
		{"a burst too small for the rest is not almost done", []step{{time.Millisecond, 10}}, 0, 0, false},
		{"a steady transfer", []step{{500 * time.Millisecond, 250}, {500 * time.Millisecond, 250}}, 0, time.Second, true},
		{"one that slowed down is read at its new pace", []step{{500 * time.Millisecond, 900}, {500 * time.Millisecond, 10}, {500 * time.Millisecond, 10}}, 0, 0, false},
		{"one that stands still", []step{{500 * time.Millisecond, 990}}, time.Hour, 0, false},
		{"one that has every byte", []step{{500 * time.Millisecond, 1000}}, time.Hour, 0, true},
		{"one without a byte", nil, time.Second, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			clk := newFakeClock()
			tr := newTransfer(clk.now, clk.now(), 1000, 1000, "")
			for _, s := range c.steps {
				clk.advance(s.after)
				tr.add(s.bytes)
			}
			clk.advance(c.at)
			left, ok := tr.left()
			if ok != c.ok || (left-c.left).Abs() > time.Microsecond {
				t.Fatalf("left = %v, %v; want %v, %v", left, ok, c.left, c.ok)
			}
		})
	}
}

// The cause a take-over gives the cut fetch is a pre-emption to everything that asks for one.
func TestR_REPO_078_ATakeOverIsAPreEmption(t *testing.T) {
	for _, err := range []error{errTakenOver, errOverdue} {
		if !errors.Is(err, ErrPreempted) || !backgroundOutcome(err) {
			t.Errorf("%v is no pre-emption", err)
		}
	}
}

// The time a replica learns from the last byte of a file to its commit is its own work: a fetch that wrote to its client's stream, that
// waited for its client's place, or that its caller's rate paced, teaches nothing (Q-REPO-731). Staged files of 8 MiB, the least that
// teaches; each is stored in one second of the test's clock.
func TestR_REPO_078_TheTimeToStoreIsLearnedWhereNoClientPacesTheFetch(t *testing.T) {
	const class = "/staged"
	paced := func() context.Context {
		var f limits.Figures
		f[limits.UncachedBytesPerSecond] = 1 << 40 // a rate the test never waits for
		x := limits.NewIndex(limits.Snapshot{
			Profiles: []limits.Profile{{ID: "p", Key: "p", Name: "p", Figures: f}},
			Rules:    []limits.Rule{{ID: "r-users", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "p"}},
			Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
		})
		le := limits.NewEngine(limits.Options{Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 }})
		return limits.WithCharge(context.Background(), le.Begin(limits.Caller{Kind: limits.CallerUser, PrincipalID: "u", TokenID: "tok"}, qname.Repo{Project: "it", Key: "r"}))
	}
	for _, c := range []struct {
		name    string
		ctx     context.Context
		window  int64 // kept for the first client of the whole file, who takes nothing until the fetch waits or the file is stored; 0 for none
		hdr     []string
		learned bool
	}{
		{"a file its first client reads as it is staged teaches nothing", context.Background(), 0, nil, false},
		{"one that waited for its first client teaches nothing", context.Background(), 1 << 20, nil, false},
		{"one whose window holds all its first client has to take teaches it", context.Background(), settleFrom, nil, true},
		{"one its caller's rate paces teaches nothing", paced(), 0, []string{"Range", "bytes=0-9"}, false},
		{"one a part is asked of teaches it", context.Background(), 0, []string{"Range", "bytes=0-9"}, true},
	} {
		t.Run("R-REPO-078 "+c.name, func(t *testing.T) {
			w := newWindowWorld(t, c.window, nil)
			w.body = make([]byte, settleFrom)
			clk, held := newFakeClock(), make(chan kv.Outcome)
			close(held) // nobody holds the lock
			w.e.o.Now, w.e.o.Flights = clk.now, &otherReplica{released: held}
			w.e.releaseHold = func(*kv.FlightHold, kv.Outcome) {}
			w.e.shortenHold = func(*kv.FlightHold, time.Duration) {}
			w.answers = func(rw http.ResponseWriter, _ *http.Request) {
				rw.Header().Set("Content-Length", strconv.Itoa(len(w.body)))
				_, _ = rw.Write(w.body)
			}
			stage := w.e.stageFill
			w.e.stageFill = func(ctx context.Context, body io.Reader, o uploads.FillOptions) (stagedFill, error) {
				fill, err := stage(ctx, body, o)
				clk.advance(time.Second)
				return fill, err
			}
			close(w.items.gate)
			before := w.e.settling.whole(class, settleFrom)
			tk := &taker{wrote: func(n int) {
				if n == settleFrom-withheldTail {
					clk.advance(time.Minute)
				}
			}}
			var with func(*Request)
			if c.window > 0 {
				tk, with = &taker{takes: make(chan struct{})}, ofAlice
			}
			r := w.ask(c.ctx, tk, with, c.hdr...)
			if c.window > 0 {
				waitFor(t, tk.asked.Load)
				if !c.learned {
					waitFor(t, w.window(t).Waiting)
					clk.advance(time.Minute)
				} else {
					w.fetched(t)
				}
				close(tk.takes)
			}
			if out := within(t, "the answer", 10*time.Second, r.done); out.err != nil || out.cut {
				t.Fatalf("the answer: %+v", out)
			}
			want := before
			if c.learned {
				want = time.Second
			}
			if got := w.e.settling.whole(class, settleFrom); got != want {
				t.Errorf("a file of the class is taken to store in %v, want %v", got, want)
			}
		})
	}
}
