package proxy

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	dto "github.com/prometheus/client_model/go"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/remotecuration"
)

// The part of the fetch slots one caller holds (repositories-and-proxy.md R-REPO-040). Unit tier: the slots alone, and the engine in
// front of a loopback upstream with files of some KiB; about 0.2 s together.

// partOf are slots of which one caller holds percent at most.
func partOf(limit, percent int) *slots {
	s := newSlots(limit, nil)
	s.callerPercent = percent
	return s
}

// takes takes a slot that must be free.
func (s *slots) takes(t *testing.T, a slotAsk) *slotHold {
	t.Helper()
	h, _, err := s.acquireFor(t.Context(), a, 0)
	if err != nil {
		t.Fatalf("%+v got no slot: %v", a, err)
	}
	return h
}

// refuses checks that a gets no slot within some milliseconds, for the bound.
func (s *slots) refuses(t *testing.T, a slotAsk, bound string) *errs.Error {
	t.Helper()
	_, _, err := s.acquireFor(t.Context(), a, 5*time.Millisecond)
	var r *slotRefusal
	ee, ok := errs.As(err)
	if !ok || !errors.As(err, &r) || ee.Code != errs.CodeFetchQueueTimeout || ee.Status() != http.StatusServiceUnavailable || r.bound != bound {
		t.Fatalf("%+v: %v, want 503 fetch_queue_timeout for the bound %s", a, err, bound)
	}
	return ee
}

func TestR_REPO_040_OneCallersFetchesHoldAPartOfTheSlots(t *testing.T) {
	ask := func(caller string, repo int64) slotAsk {
		return slotAsk{repo: repo, budget: 4, name: "npm-remote", caller: caller}
	}

	t.Run("R-REPO-040 a fetch beyond the part of a repository's share waits, another caller's does not", func(t *testing.T) {
		s := partOf(100, 50)
		first, second := s.takes(t, ask("alice", 1)), s.takes(t, ask("alice", 1))
		ee := s.refuses(t, ask("alice", 1), boundCaller)
		if !strings.Contains(ee.Detail, "npm-remote") || !strings.Contains(ee.Detail, "(2 of 4)") || !strings.Contains(ee.Detail, "proxy.max_caller_fetch_percent") || ee.RetryAfter != 5*time.Second {
			t.Errorf("the refusal reads %q with Retry-After %v", ee.Detail, ee.RetryAfter)
		}
		bob, elsewhere := s.takes(t, ask("bob", 1)), s.takes(t, ask("alice", 2))

		got := make(chan *slotHold, 1)
		go func() {
			h, _, _ := s.acquireFor(context.Background(), ask("alice", 1), 5*time.Second)
			got <- h
		}()
		first.exchanged() // the repository's part ends with the exchange
		third := within(t, "the waiting fetch", 3*time.Second, got)
		if third == nil {
			t.Fatal("the waiting fetch got no slot when one of its caller's ended")
		}
		for _, h := range []*slotHold{first, second, third, bob, elsewhere} {
			h.release()
			h.release()
		}
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 the part of the replica's slots is held until the fetch ends", func(t *testing.T) {
		s := partOf(4, 50)
		first, second := s.takes(t, ask("alice", 1)), s.takes(t, ask("alice", 2))
		first.exchanged()
		if ee := s.refuses(t, ask("alice", 3), boundCaller); !strings.Contains(ee.Detail, "this replica runs at a time (2 of 4)") {
			t.Errorf("the refusal reads %q", ee.Detail)
		}
		first.release()
		third := s.takes(t, ask("alice", 3))
		second.release()
		third.release()
		emptySlots(t, s)
	})

	t.Run("R-REPO-055 a wait for the caller's part alone disturbs no background fetch", func(t *testing.T) {
		s := partOf(100, 50)
		queued := countQueued(s)
		first, second := s.takes(t, ask("alice", 1)), s.takes(t, ask("alice", 1))
		ctx, running := takeBackground(t, s, 1, 4, 2, nil)
		done := make(chan error, 1)
		wctx, stop := context.WithCancel(context.Background())
		go func() {
			_, _, err := s.acquireFor(wctx, ask("alice", 1), 5*time.Second)
			done <- err
		}()
		_, beside := takeBackground(t, s, 1, 4, 2, nil) // starts while the client's fetch waits
		if preempted(ctx) || queued.Load() != 0 {
			t.Errorf("the wait pre-empted: %v, and told of itself %d times", preempted(ctx), queued.Load())
		}
		// Now the repository's share is full too: that is still a wait for a share of its own.
		s.refuses(t, ask("alice", 1), boundRepository)
		if preempted(ctx) || queued.Load() != 0 {
			t.Errorf("at a full share the wait pre-empted: %v, and told of itself %d times", preempted(ctx), queued.Load())
		}
		stop()
		if err := within(t, "the wait's end", 3*time.Second, done); !errors.Is(err, context.Canceled) {
			t.Errorf("the wait ended %v", err)
		}
		bob := s.takes(t, ask("bob", 1)) // another caller takes a background fetch's place, as ever
		if !preempted(ctx) && queued.Load() != 0 {
			t.Error("another caller waited instead of taking a background fetch's place")
		}
		for _, h := range []*slotHold{first, second, running, beside, bob} {
			h.release()
		}
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 a fetch gives up at once when another caller waits for its file", func(t *testing.T) {
		s := partOf(100, 50)
		first, second := s.takes(t, ask("alice", 1)), s.takes(t, ask("alice", 1))
		c := newContest("alice")
		a := ask("alice", 1)
		a.contested = c.others()
		done := make(chan error, 1)
		go func() {
			_, _, err := s.acquireFor(context.Background(), a, time.Minute)
			done <- err
		}()
		c.join("alice") // her own second request waits with the first
		select {
		case err := <-done:
			t.Fatalf("a request of the same caller ended the wait: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
		c.join("bob")
		c.join("carol")
		err := within(t, "the wait's end", 3*time.Second, done)
		if ee, ok := errs.As(err); !ok || ee.RetryAfter != time.Second || !strings.Contains(ee.Detail, "another caller is waiting for the same file") {
			t.Fatalf("the contested wait ended %v", err)
		}
		if c.answers(err, "alice") || c.answers(err, "bob") {
			t.Error("a wait that gave way answers a request that joined it")
		}
		if timedOut := s.refuses(t, ask("alice", 1), boundCaller); !c.answers(timedOut, "alice") || c.answers(timedOut, "bob") {
			t.Error("a wait that timed out answers its own caller's requests, and no one else's")
		}
		// At a repository's full share another caller would wait as well: nobody gives way.
		others := []*slotHold{s.takes(t, ask("bob", 1)), s.takes(t, ask("bob", 1))}
		_, _, err = s.acquireFor(t.Context(), a, 5*time.Millisecond)
		if ee, ok := errs.As(err); !ok || ee.RetryAfter != 5*time.Second {
			t.Errorf("at a full share the contested wait ended %v", err)
		}
		for _, h := range append(others, first, second) {
			h.release()
		}
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 who has no part, and when a part bounds nothing", func(t *testing.T) {
		for _, c := range []struct {
			name           string
			percent        int
			budget, served int
			caller         string
		}{
			{"three quarters", 75, 4, 3, "alice"},
			{"a part is one fetch at least", 1, 4, 1, "alice"},
			{"a share of one is one caller's", 75, 1, 1, "alice"},
			{"100 sets no part", 100, 4, 4, "alice"},
			{"the installation's own requests", 50, 4, 4, ""},
		} {
			s := partOf(100, c.percent)
			a := slotAsk{repo: 1, budget: c.budget, caller: c.caller}
			var held []*slotHold
			for range c.served {
				held = append(held, s.takes(t, a))
			}
			bound := boundRepository
			if c.served < c.budget {
				bound = boundCaller
			}
			s.refuses(t, a, bound)
			for _, h := range held {
				h.release()
			}
			emptySlots(t, s)
		}
	})
}

// slotRefusals reads quader_remote_fetch_slot_refusals_total of the world's remote.
func (w *largeWorld) slotRefusals(t *testing.T, bound string) float64 {
	t.Helper()
	var m dto.Metric
	if err := w.e.m.slotRefusals.WithLabelValues(w.rem.Repo.Name.String(), bound).Write(&m); err != nil {
		t.Fatal(err)
	}
	return m.GetCounter().GetValue()
}

// A caller at its part asks for a file, and another caller for the same: the first reads the refusal at once, the other gets the file.
// Without another caller its requests wait together until one of its fetches ends.
func TestR_REPO_040_ACallerAtItsPartDelaysNoOtherCallersFile(t *testing.T) {
	newWorld := func(t *testing.T) (*arrivingWorld, request) {
		w := newArrivingWorld(t)
		w.rem.Settings.Limits.MaxConcurrentFetches, w.e.slots.callerPercent = 4, 25
		first := w.get(by("alice", "pkg/a.bin"))
		first.holds(t, "alice's first file", arrivingHalf)
		return w, first
	}

	t.Run("R-REPO-040 another caller's request for the file is served", func(t *testing.T) {
		w, first := newWorld(t)
		failures := &recordedFailures{}
		w.e.o.ClientFailures = failures
		beyond := w.get(by("alice", "pkg/b.bin"))
		waitFor(t, func() bool { return w.flightOf("pkg/b.bin") != nil })
		bob := w.get(by("bob", "pkg/b.bin"))

		out := within(t, "the refusal", 3*time.Second, beyond.done)
		ee, ok := errs.As(out.err)
		if !ok || ee.Code != errs.CodeFetchQueueTimeout || ee.RetryAfter != time.Second || !strings.Contains(ee.Detail, "another caller is waiting") {
			t.Fatalf("the fetch beyond the part ended %+v", out)
		}
		if f := Describe(context.Background(), ee); f.Side != remotecuration.SideQuader {
			t.Errorf("the refusal is described as %+v, want Quader's own", f)
		}
		if n := w.slotRefusals(t, boundCaller); n != 1 {
			t.Errorf("%v refusals counted, want 1", n)
		}
		if len(failures.got) != 0 {
			t.Errorf("the refusal was recorded as a failed download: %+v", failures.got)
		}
		bob.holds(t, "bob's file", arrivingHalf)
		close(w.rest)
		close(w.items.gate)
		w.whole(t, "alice's first file", first, 200, 0, arrivingSize)
		w.whole(t, "bob's file", bob, 200, 0, arrivingSize)
		w.idle(t)
		waitFor(t, func() bool { return w.e.slots.held() == 0 })
		emptySlots(t, w.e.slots)
	})

	t.Run("R-REPO-040 a caller's own requests for a file wait together", func(t *testing.T) {
		w, first := newWorld(t)
		one := w.get(by("alice", "pkg/b.bin"))
		waitFor(t, func() bool { return w.flightOf("pkg/b.bin") != nil })
		two := w.get(by("alice", "pkg/b.bin"))
		waitFor(t, func() bool { return w.flightOf("pkg/b.bin").joined.Load() == 1 })
		for what, r := range map[string]request{"the first": one, "the second": two} {
			if status, n := r.has(); status != 0 || n != 0 {
				t.Errorf("%s waiting request was answered %d with %d bytes", what, status, n)
			}
		}
		close(w.rest)
		close(w.items.gate)
		w.whole(t, "alice's first file", first, 200, 0, arrivingSize)
		w.whole(t, "the first waiting request", one, 200, 0, arrivingSize)
		w.whole(t, "the second waiting request", two, 200, 0, arrivingSize)
		if n := w.slotRefusals(t, boundCaller); n != 0 {
			t.Errorf("%v refusals counted, want none", n)
		}
		w.idle(t)
	})
}

// A caller whose part is held waits for a background fetch of the file it asks for and does not cancel it: its own fetch would find no
// slot. Another caller's request takes the fetch over as before.
func TestR_REPO_078_ACallerAtItsPartTakesNoBackgroundFetchOver(t *testing.T) {
	w, bus, gets := trickleWorld(t)
	w.e.slots.callerPercent = 25
	alice := slotAsk{caller: "alice"}.at(w.rem)
	hold := w.e.slots.takes(t, alice)
	bg := w.backgroundUnder(t, "trickle", 1)
	waitFor(t, func() bool { return gets("trickle") == 1 })

	rq := w.artifact("trickle")
	rq.Caller.SpoolKey = "alice"
	_, waits := w.client(rq)
	key := flightKeyOf(rq)
	waitFor(t, func() bool {
		w.e.fmu.Lock()
		defer w.e.fmu.Unlock()
		return w.e.flights[key] != nil && w.e.flights[key].joined.Load() == 1
	})
	if preempted(bg.ctx) {
		t.Fatal("a caller at its part cancelled the background fetch")
	}
	f := kv.NewFlightKey(w.rem.id, "trickle", "")
	w.e.raiseTakeover(t.Context(), f, rq, &reqState{}) // the background fetch runs on another replica
	if got := bus.all(); len(got) != 0 {
		t.Fatalf("a caller at its part raised %v", got)
	}

	rq.Caller.SpoolKey = "bob"
	_, results := w.client(rq)
	if sctx := within(t, "the background request's end", 2*time.Second, bg.ended); !errors.Is(context.Cause(sctx), ErrPreempted) {
		t.Fatalf("the background request ended with %v, want a pre-emption", context.Cause(sctx))
	}
	if res := within(t, "bob's answer", 5*time.Second, results); !res.stored {
		t.Errorf("bob's answer: %+v", res)
	}
	hold.release()
	// She reads bob's fetch, or gave way to it when she looked first.
	if res := within(t, "alice's answer", 5*time.Second, waits); !res.stored && !errors.Is(res.own, errCallerSlots) {
		t.Errorf("alice's answer: %+v", res)
	}
	w.e.o.Flights = heldFlights{}
	w.e.raiseTakeover(t.Context(), f, rq, &reqState{})
	if got := bus.all(); len(got) != 1 || !strings.HasPrefix(got[0], cluster.AreaFlightTakeover+" ") {
		t.Errorf("another caller raised %v, want one take-over", got)
	}
}

// Identical pass-through queries in flight run once: a leader refused for its caller's part is no answer for another caller, who asks for
// itself.
func TestR_REPO_040_AQueryRefusedForItsCallersPartIsNoAnswerForAnother(t *testing.T) {
	w := newQueryWorld(t, func(http.ResponseWriter, *http.Request) {})
	refused := (&slotRefusal{bound: boundCaller}).answer(slotAsk{}, 0)
	ask := func(caller string, fn func(*contest) error) <-chan error {
		done := make(chan error, 1)
		go func() {
			_, err := w.e.queryOnce(context.Background(), "it/r", queryKey{}, caller, func(_ context.Context, c *contest) (*QueryResponse, error) {
				return &QueryResponse{}, fn(c)
			})
			done <- err
		}()
		return done
	}
	leads := make(chan struct{})
	leader := ask("alice", func(c *contest) error {
		close(leads)
		<-c.others() // the other caller waits for this answer
		return refused
	})
	<-leads
	asked := make(chan struct{}, 2)
	other := ask("bob", func(*contest) error { asked <- struct{}{}; return nil })
	if err := within(t, "the leader", 3*time.Second, leader); !errors.Is(err, errCallerSlots) {
		t.Fatalf("the leader: %v", err)
	}
	if err := within(t, "the other caller's query", 3*time.Second, other); err != nil || len(asked) != 1 {
		t.Fatalf("the other caller's query: %v, asked %d times", err, len(asked))
	}
}

// TestR_REPO_026_AQueryThatPanicsLeavesItsKeyFree: a pass-through query that panics ends for the identical query that waits, which is
// answered an internal error, and for the next one, which asks for itself; the panic stays its own request's. Channels only; milliseconds.
func TestR_REPO_026_AQueryThatPanicsLeavesItsKeyFree(t *testing.T) {
	w := newQueryWorld(t, func(http.ResponseWriter, *http.Request) {})
	ask := func(ctx context.Context, caller string, fn func(*contest)) error {
		_, err := w.e.queryOnce(ctx, "it/r", queryKey{}, caller, func(_ context.Context, c *contest) (*QueryResponse, error) {
			fn(c)
			return &QueryResponse{}, nil
		})
		return err
	}
	bounded := func(caller string) error {
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		return ask(ctx, caller, func(*contest) {})
	}
	leads, waiter := make(chan struct{}), make(chan error, 1)
	go func() {
		<-leads
		waiter <- bounded("bob")
	}()
	func() {
		defer func() {
			if p := recover(); p != "a bug" {
				t.Errorf("the query that panicked: %v, want its panic", p)
			}
		}()
		_ = ask(t.Context(), "alice", func(c *contest) {
			close(leads)
			<-c.others() // the other caller waits for this answer
			panic("a bug")
		})
	}()
	if ee, ok := errs.As(within(t, "the query that waited", 3*time.Second, waiter)); !ok || ee.Kind != errs.Internal {
		t.Errorf("the query that waited: %v, want an internal error", ee)
	}
	if err := bounded("alice"); err != nil {
		t.Errorf("the next query: %v, want an answer of its own", err)
	}
}
