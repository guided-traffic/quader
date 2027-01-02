package limits

import (
	"context"
	"errors"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/qname"
)

// placesRig is a rig whose caller may run figure transfers at once, and the acts of that caller on an engine.
type placesRig struct {
	*rig
	t    *testing.T
	addr string
}

func newPlacesRig(t *testing.T, mode Mode, figure int64) *placesRig {
	f := BuiltinProfiles()[ProfileAnonymous]
	f[ParallelTransfers] = figure
	return &placesRig{rig: newRig(t, mode, f), t: t, addr: "198.51.100.62"}
}

// replica is a further replica on the rig's counters.
func (r *placesRig) replica(name string) *Engine {
	return NewEngine(Options{
		Store: r.store, Index: func() *Index { return r.x }, Replica: name, Now: r.e.o.Now, LeaseTTL: time.Minute, ParallelWait: r.e.o.ParallelWait,
		Share: func() int { return 2 },
	})
}

func (r *placesRig) try(e *Engine) (*Charge, error) {
	c := e.Begin(anonCaller(r.addr), qname.Repo{})
	return c, e.Admit(context.Background(), c)
}

func (r *placesRig) admitted(e *Engine, what string) *Charge {
	r.t.Helper()
	c, err := r.try(e)
	if err != nil {
		r.t.Fatalf("%s: %v, want it admitted", what, err)
	}
	return c
}

func (r *placesRig) refused(e *Engine, what string) {
	r.t.Helper()
	if _, err := r.try(e); codeOf(err) != CodeTooManyParallelTransfers {
		r.t.Fatalf("%s: %v, want %s", what, err, CodeTooManyParallelTransfers)
	}
}

// admits is how many further transfers of the caller the engine admits, at most limit asked.
func (r *placesRig) admits(e *Engine, limit int) (n int) {
	for range limit {
		if _, err := r.try(e); err == nil {
			n++
		}
	}
	return n
}

// TestR_LIM_024_AFinishedTransferGivesItsPlaceBackWhileOthersWait: 64 downloads of one caller begin and end, and the 65th begins
// before the replica's next flush: it is admitted by one round trip, and the ends cost none. The rig waits for no place.
func TestR_LIM_024_AFinishedTransferGivesItsPlaceBackWhileOthersWait(t *testing.T) {
	ctx := context.Background()
	r := newPlacesRig(t, ModeEnforce, 64)
	var running []*Charge
	for i := range 64 {
		running = append(running, r.admitted(r.e, "download "+strconv.Itoa(i+1)))
	}
	before := r.store.trips.Load()
	for _, c := range running {
		c.AddCached(1)
		r.e.Finish(c)
	}
	if n := r.store.trips.Load() - before; n != 0 {
		t.Fatalf("the ends of 64 downloads cost %d round trips, want none", n)
	}
	r.admitted(r.e, "the 65th, after 64 ended and before a flush")
	if n := r.store.trips.Load() - before; n != 1 {
		t.Fatalf("the 65th cost %d round trips, want 1", n)
	}
	r.e.Flush(ctx)
	if n := r.admits(r.replica("r2"), 65); n != 63 {
		t.Fatalf("after the flush another replica admits %d, want the 63 places nobody holds", n)
	}

	t.Run("in audit a transfer that ended does not count against the next", func(t *testing.T) {
		r := newPlacesRig(t, ModeAudit, 2)
		for range 2 {
			r.e.Finish(r.admitted(r.e, "a transfer"))
		}
		if got := r.admitted(r.e, "the third").Outcome(); got != "admitted" {
			t.Fatalf("the third, after two ended: %q, want admitted", got)
		}
	})
}

// inBubble gives the rig the clock of a synctest bubble and the default wait.
func (r *placesRig) inBubble() *placesRig {
	r.e.o.ParallelWait, r.e.o.Now, r.store.mem.Now = 10*time.Second, time.Now, time.Now
	return r
}

// TestR_LIM_024_AWaitingTransferTakesThePlaceOfOneThatEnds: the transfers that wait on a replica start in the order in which they began
// to wait, each the moment one of their caller's ends there, by one round trip, also after they asked in between.
func TestR_LIM_024_AWaitingTransferTakesThePlaceOfOneThatEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 2).inBubble()
		held := []*Charge{r.admitted(r.e, "the first"), r.admitted(r.e, "the second")}
		type end struct {
			waiter int
			err    error
		}
		ended := make(chan end, 3)
		for i := range 3 {
			go func() {
				_, err := r.try(r.e)
				ended <- end{i + 1, err}
			}()
			synctest.Wait()
		}
		next := func(c *Charge, want int) {
			t.Helper()
			trips := r.store.trips.Load()
			r.e.Finish(c)
			synctest.Wait() // no time passes
			select {
			case got := <-ended:
				if got.waiter != want || got.err != nil {
					t.Fatalf("waiter %d ended its wait with %v, want waiter %d admitted", got.waiter, got.err, want)
				}
			default:
				t.Fatalf("nobody started when a transfer ended, want waiter %d", want)
			}
			if n := r.store.trips.Load() - trips; n != 1 {
				t.Fatalf("the start of waiter %d cost %d round trips, want 1", want, n)
			}
		}
		next(held[0], 1)
		time.Sleep(1500 * time.Millisecond) // the two others ask, and there is no place
		next(held[1], 2)
		if got := <-ended; got.waiter != 3 || codeOf(got.err) != CodeTooManyParallelTransfers {
			t.Fatalf("waiter %d ended its wait with %v, want waiter 3 refused after the wait", got.waiter, got.err)
		}
		if len(r.e.places.waiting) != 0 {
			t.Fatalf("still listed: %v", r.e.places.waiting)
		}
	})
}

// TestR_LIM_024_AWaitingTransferThatLeavesPassesItsPlaceOn: a transfer whose client left while it was handed a place gives the place to
// the next one that waits, and keeps none.
func TestR_LIM_024_AWaitingTransferThatLeavesPassesItsPlaceOn(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 1).inBubble()
		held := r.admitted(r.e, "the first")
		gone, leave := context.WithCancel(context.Background())
		left, admitted := make(chan error, 1), make(chan error, 1)
		go func() { left <- r.e.Admit(gone, r.e.Begin(anonCaller(r.addr), qname.Repo{})) }()
		synctest.Wait()
		go func() {
			_, err := r.try(r.e)
			admitted <- err
		}()
		synctest.Wait()
		leave()
		r.e.Finish(held)
		synctest.Wait()
		if err := <-left; !errors.Is(err, context.Canceled) {
			t.Fatalf("the transfer whose client left: %v", err)
		}
		select {
		case err := <-admitted:
			if err != nil {
				t.Fatalf("the next one: %v", err)
			}
		default:
			t.Fatal("the next one still waits")
		}
	})
}

// TestR_LIM_024_ThePlacesOfEndedTransfersAreHandedOnInOrder is the list alone, without an engine or a clock.
func TestR_LIM_024_ThePlacesOfEndedTransfersAreHandedOnInOrder(t *testing.T) {
	at := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	of := func(member string) lease { return lease{key: "a", member: member, taken: at} }
	got := func(w *waiter) string {
		select {
		case l := <-w.handed:
			return l.member
		default:
			return ""
		}
	}
	p := newPlaces()
	first, second, third := newWaiter("a"), newWaiter("a"), newWaiter("a")
	for _, w := range []*waiter{first, second, third} {
		p.wait(w, at)
	}
	p.wait(second, at) // it is listed once
	if _, ok := p.take("a", at); ok {
		t.Fatal("a place without a lease")
	}
	p.give(of("1"), at)
	if a, b := got(first), got(second); a != "1" || b != "" {
		t.Fatalf("the first lease went to %q, %q", a, b)
	}
	p.wait(first, at) // its take was refused: it has its turn again
	p.give(of("2"), at)
	if a, b := got(first), got(second); a != "2" || b != "" {
		t.Fatalf("the second lease went to %q, %q; the first keeps its turn", a, b)
	}
	p.give(of("3"), at)
	p.wait(second, at) // handed and not asked with yet: it gets no second one
	p.leave(second, at)
	if l := got(third); l != "3" {
		t.Fatalf("a lease handed to a transfer that left went to the next as %q", l)
	}
	p.give(of("4"), at)
	p.wait(first, at) // a lease that ended before is taken at once
	if l := got(first); l != "4" {
		t.Fatalf("a wait beside an ended lease got %q", l)
	}

	late := at.Add(handOnFor)
	p.give(of("5"), at)
	p.wait(third, late)
	p.give(of("6"), late)
	if l := got(third); l != "" {
		t.Fatalf("a lease of %s was handed on as %q", handOnFor, l)
	}
	if _, ok := p.take("a", late); ok {
		t.Fatalf("a lease of %s was taken over", handOnFor)
	}
	if ls := p.drain(); len(ls) != 2 {
		t.Fatalf("the flush drops %v, want the two aged leases", ls)
	}
	p.leave(third, late)
	if len(p.ended)+len(p.waiting)+len(p.aged) != 0 || len(p.drain()) != 0 {
		t.Fatalf("something is left: %v %v %v", p.ended, p.waiting, p.aged)
	}
}

// TestR_LIM_024_ATakeLeavesTheLeaseAFlushHoldsUntouched: a take under the name a transfer holds replaces its lease instead of writing into
// it, since a flush reads the lease it took from the charge after it gave the charge's lock back.
func TestR_LIM_024_ATakeLeavesTheLeaseAFlushHoldsUntouched(t *testing.T) {
	r := newPlacesRig(t, ModeEnforce, 2)
	c := r.e.Begin(anonCaller(r.addr), qname.Repo{})
	t0 := r.clk.now()
	t1 := t0.Add(time.Second)
	held := &lease{key: c.Key, member: "handed", taken: t0, renewed: t0}
	c.lease = held
	got := r.e.leaseOf(c, t1)
	if want := (lease{key: c.Key, member: "handed", taken: t0, renewed: t1}); got != want || *c.lease != want {
		t.Errorf("the take returns %+v and leaves %+v, want %+v", got, *c.lease, want)
	}
	if held.renewed != t0 {
		t.Errorf("the lease a flush may hold says %v, want it untouched at %v", held.renewed, t0)
	}
}

// TestR_LIM_024_APlaceIsHandedOnForFiveSecondsThenAnotherReplicaGetsIt: a caller that keeps its places busy on one replica leaves each
// to the flush 5 s after it was first taken, and the caller's transfer on another replica that asks next gets it.
func TestR_LIM_024_APlaceIsHandedOnForFiveSecondsThenAnotherReplicaGetsIt(t *testing.T) {
	r := newPlacesRig(t, ModeEnforce, 2)
	other := r.replica("r2")
	a := r.admitted(r.e, "the first")
	r.admitted(r.e, "the second")
	r.refused(other, "the other replica beside two")
	r.e.Finish(a)
	c := r.admitted(r.e, "the next, without a flush")
	r.refused(other, "the other replica while the place is handed on")
	r.clk.add(4 * time.Second)
	r.e.Finish(c)
	d := r.admitted(r.e, "the next after 4 s")
	r.clk.add(time.Second)
	r.e.Finish(d)
	r.refused(r.e, "the next after 5 s")
	r.e.Flush(context.Background())
	r.admitted(other, "the other replica after the flush")
	r.refused(r.e, "the first replica after that")
}

// TestR_LIM_024_HandedPlacesNeverPassTheFigure: 200 transfers of one caller at two replicas with the default wait, at a figure of 8: no
// more than 8 run at once, none is refused, and the replicas leave nothing behind when they stop.
func TestR_LIM_024_HandedPlacesNeverPassTheFigure(t *testing.T) {
	const figure = 8
	synctest.Test(t, func(t *testing.T) {
		ctx := context.Background()
		r := newPlacesRig(t, ModeEnforce, figure).inBubble()
		es := []*Engine{r.e, r.replica("r2")}
		for _, e := range es {
			e.Start(ctx)
		}
		var running, most, refused atomic.Int64
		var wg sync.WaitGroup
		for i := range 200 {
			wg.Go(func() {
				e := es[i%2]
				c, err := r.try(e)
				defer e.Finish(c)
				if err != nil {
					refused.Add(1)
					return
				}
				n := running.Add(1)
				for m := most.Load(); n > m && !most.CompareAndSwap(m, n); m = most.Load() {
				}
				time.Sleep(20 * time.Millisecond)
				running.Add(-1)
			})
		}
		wg.Wait()
		if most.Load() > figure || refused.Load() != 0 {
			t.Fatalf("%d at once, %d refused; want at most %d and none", most.Load(), refused.Load(), figure)
		}
		for _, e := range es {
			e.Stop(ctx)
		}
		last := r.replica("r3")
		last.o.ParallelWait = 0
		if n := r.admits(last, figure+1); n != figure {
			t.Fatalf("after both stopped a third replica admits %d, want %d", n, figure)
		}
	})
}

// TestR_LIM_024_TheTakeDecidesOfAHandedPlace: a place is taken over by a take that Valkey, or the replica's share, counts by the figure
// of then; it is its budget key's alone.
func TestR_LIM_024_TheTakeDecidesOfAHandedPlace(t *testing.T) {
	ctx := context.Background()
	t.Run("a lowered figure", func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 4)
		var cs []*Charge
		for range 4 {
			cs = append(cs, r.admitted(r.e, "one of four"))
		}
		s := builtinSnapshot()
		for i := range s.Profiles {
			if s.Profiles[i].Key == ProfileAnonymous {
				s.Profiles[i].Figures[ParallelTransfers] = 2
			}
		}
		s.Settings.Mode = ModeEnforce
		lowered := NewIndex(s)
		r.e.o.Index = func() *Index { return lowered }
		for i := range 2 {
			r.e.Finish(cs[i])
			r.refused(r.e, "beside "+strconv.Itoa(3-i)+" that run")
		}
		r.e.Finish(cs[2])
		r.admitted(r.e, "beside one that runs")
		r.e.Finish(cs[3])
		r.e.Flush(ctx)
		if n := r.admits(r.e, 3); n != 1 {
			t.Fatalf("%d more admitted beside one, want 1", n)
		}
	})
	t.Run("counters that lost their leases", func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 2)
		c := r.admitted(r.e, "the first")
		mem := kv.NewMemoryLimits()
		mem.Now = r.clk.now
		r.store.mem = mem
		r.e.Finish(c)
		r.admitted(r.e, "the next")
		if n := r.admits(r.replica("r2"), 3); n != 1 {
			t.Fatalf("another replica admits %d, want 1: the handed place counts", n)
		}
	})
	t.Run("Valkey away and back", func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 4) // the share of two replicas is 2
		c := r.admitted(r.e, "in Valkey")
		r.e.Finish(c)
		r.store.down.Store(true)
		c = r.admitted(r.e, "on the share")
		r.e.Finish(c)
		r.e.Flush(ctx)
		if n := r.admits(r.e, 3); n != 2 {
			t.Fatalf("the share admits %d, want 2", n)
		}
		r.store.down.Store(false)
		r.e.Flush(ctx)
		if n := r.admits(r.replica("r2"), 5); n != 4 {
			t.Fatalf("Valkey admits %d, want 4: nothing is left there", n)
		}
	})
	t.Run("another caller's transfer", func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 1)
		r.e.Finish(r.admitted(r.e, "the first"))
		r.addr = "198.51.100.63"
		r.admitted(r.e, "another caller's")
		r.addr = "198.51.100.62"
		r.refused(r.replica("r2"), "the first caller's place waits for its next transfer or the flush")
		r.admitted(r.e, "the first caller's next")
	})
}

// TestR_LIM_024_ATransferThatLeadsAFetchHandsItsPlaceOnWhenBothEnded: the place of a transfer whose client left goes on when its fetch
// has ended, whichever ends last.
func TestR_LIM_024_ATransferThatLeadsAFetchHandsItsPlaceOnWhenBothEnded(t *testing.T) {
	r := newPlacesRig(t, ModeEnforce, 1)
	c := r.admitted(r.e, "the leader")
	c.Hold()
	r.e.Finish(c)
	r.refused(r.e, "the next while the fetch goes on")
	c.Release()
	c = r.admitted(r.e, "the next after the fetch")
	c.Hold()
	c.Release()
	r.refused(r.e, "the next while the request goes on")
	r.e.Finish(c)
	c = r.admitted(r.e, "the next after the request")
	r.e.Finish(c)
	r.e.Finish(c) // a second end gives nothing more
	r.admitted(r.e, "one place")
	r.refused(r.e, "a second beside it")

	t.Run("a take of a request that has ended is a lease of its own", func(t *testing.T) {
		r := newPlacesRig(t, ModeEnforce, 2)
		ended := r.admitted(r.e, "the first")
		r.e.Finish(ended)
		r.admitted(r.e, "the next, under the first one's name")
		if err := r.e.Admit(context.Background(), ended); err != nil {
			t.Fatal(err)
		}
		r.refused(r.replica("r2"), "a third beside the two")
	})
}

// TestR_LIM_040_APlaceIsKeptUntilTheFlushThatChargesALinksSize: a transfer answered by a signed link or handed to a Bastion keeps its
// place until the flush that carries its size to the windows.
func TestR_LIM_040_APlaceIsKeptUntilTheFlushThatChargesALinksSize(t *testing.T) {
	r := newPlacesRig(t, ModeEnforce, 2)
	var key string
	for range 2 {
		c := r.admitted(r.e, "a link")
		key = c.Key
		c.ChargeLink(5 * mb)
		r.e.Finish(c)
	}
	r.refused(r.e, "a third link before the flush")
	r.e.Flush(context.Background())
	r.admitted(r.e, "a third link after the flush")
	used, err := r.e.Live(context.Background(), key)
	if err != nil || used[CachedBytesPerHour] != 10*mb {
		t.Fatalf("the hour's window holds %d (%v), want the size of both links", used[CachedBytesPerHour], err)
	}
}
