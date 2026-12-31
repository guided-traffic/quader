package proxy

import (
	"context"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
)

// The line of the waiting client fetches (repositories-and-proxy.md R-REPO-040). Unit tier, the slots alone, no payload, milliseconds: a
// case waits until the line holds what it needs, never for a time.

// lined is the number of client fetches in the line.
func (s *slots) lined() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.line)
}

// grant is what a wait in the line ended with.
type grant struct {
	hold *slotHold
	err  error
}

// joins starts a client's fetch that has to wait, and returns once it stands in the line.
func (s *slots) joins(ctx context.Context, t *testing.T, a slotAsk) <-chan grant {
	t.Helper()
	before, got := s.lined(), make(chan grant, 1)
	go func() {
		h, _, err := s.acquireFor(ctx, a, time.Minute)
		got <- grant{h, err}
	}()
	waitFor(t, func() bool { return s.lined() == before+1 })
	return got
}

// served is the slot the wait what ended with.
func served(t *testing.T, what string, got <-chan grant) *slotHold {
	t.Helper()
	g := within(t, what, 3*time.Second, got)
	if g.err != nil || g.hold == nil {
		t.Fatalf("%s got no slot: %v", what, g.err)
	}
	return g.hold
}

// waits checks that a wait has not ended.
func waits(t *testing.T, what string, got <-chan grant) {
	t.Helper()
	select {
	case g := <-got:
		t.Fatalf("%s ended its wait: %+v", what, g)
	default:
	}
}

// leavingContext holds a fetch between the end of its context and its leaving the line.
type leavingContext struct {
	context.Context
	leaves, goOn chan struct{}
}

func (c leavingContext) Err() error {
	close(c.leaves)
	<-c.goOn
	return c.Context.Err()
}

func TestR_REPO_040_WaitersGetSlotsInTheOrderTheyCame(t *testing.T) {
	of := func(repo int64, caller string) slotAsk {
		return slotAsk{repo: repo, budget: 8, name: "npm-remote", caller: caller}
	}

	t.Run("R-REPO-040 each slot that comes free goes to the next, and a fetch that arrives meanwhile goes last", func(t *testing.T) {
		s := newSlots(1, nil)
		hold := s.takes(t, of(1, ""))
		var line []<-chan grant
		for i := range 3 {
			line = append(line, s.joins(t.Context(), t, of(int64(2+i), "")))
		}
		for i, next := range line {
			hold.release()
			s.refuses(t, of(9, ""), boundReplica) // arrives as the slot comes free
			hold = served(t, "the next of the line", next)
			for _, behind := range line[i+1:] {
				waits(t, "a fetch behind it", behind)
			}
		}
		hold.release()
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 a fetch that waits for its repository's share holds nobody back", func(t *testing.T) {
		s := newSlots(2, nil) // a repository's share is 1
		same, other := s.takes(t, of(1, "")), s.takes(t, of(2, ""))
		first, second := s.joins(t.Context(), t, of(1, "")), s.joins(t.Context(), t, of(3, ""))
		other.release()
		behind := served(t, "the fetch of another repository", second)
		waits(t, "the first", first)
		same.release()
		served(t, "the first", first).release()
		behind.release()
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 a fetch that waits for its caller's part holds nobody back", func(t *testing.T) {
		s := partOf(4, 50)
		hers, more := s.takes(t, of(1, "alice")), s.takes(t, of(2, "alice"))
		his, rest := s.takes(t, of(3, "bob")), s.takes(t, of(4, "bob"))
		first, second := s.joins(t.Context(), t, of(5, "alice")), s.joins(t.Context(), t, of(6, "carol"))
		his.release()
		behind := served(t, "the fetch of another caller", second)
		waits(t, "the first", first)
		hers.release()
		for _, h := range []*slotHold{served(t, "the first", first), behind, more, rest} {
			h.release()
		}
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 a slot that meets the end of its request goes to the next", func(t *testing.T) {
		s := newSlots(1, nil)
		hold := s.takes(t, of(1, ""))
		inner, end := context.WithCancel(t.Context())
		ctx := leavingContext{inner, make(chan struct{}), make(chan struct{})}
		gone, next := s.joins(ctx, t, of(2, "")), s.joins(t.Context(), t, of(3, ""))
		end()
		within(t, "the end of the first request", 3*time.Second, ctx.leaves)
		hold.release() // the first still stands in the line and is given the slot
		waits(t, "the second", next)
		close(ctx.goOn)
		if g := within(t, "the first", 3*time.Second, gone); g.hold != nil || g.err == nil {
			t.Errorf("the ended request got %+v", g)
		}
		served(t, "the second", next).release()
		emptySlots(t, s)
	})

	t.Run("R-REPO-040 a contested fetch gives way once its caller's part alone is short", func(t *testing.T) {
		s := partOf(4, 50)
		held := []*slotHold{s.takes(t, of(1, "alice")), s.takes(t, of(2, "alice")), s.takes(t, of(3, "bob")), s.takes(t, of(4, "bob"))}
		c := newContest("alice")
		c.join("bob")
		a := of(5, "alice")
		a.contested = c.others()
		first := s.joins(t.Context(), t, a) // the replica is full: another caller would wait as well
		waits(t, "the contested fetch", first)
		held[2].release()
		g := within(t, "the contested fetch", 3*time.Second, first)
		if ee, ok := errs.As(g.err); !ok || ee.RetryAfter != time.Second {
			t.Errorf("the contested fetch ended %+v", g)
		}
		for _, h := range held {
			h.release()
		}
		emptySlots(t, s)
	})

	t.Run("R-REPO-055 the first that may take a background fetch's place does", func(t *testing.T) {
		s := newSlots(2, nil)
		same := s.takes(t, of(1, ""))
		var free bool // read and written with the slots' lock held
		ctx, running := takeBackground(t, s, 2, 8, 1, func() bool { return !free })
		first, second := s.joins(t.Context(), t, of(1, "")), s.joins(t.Context(), t, of(3, ""))
		s.mu.Lock()
		free = true // no follower waits for the background fetch any more
		s.mu.Unlock()
		third := make(chan grant, 1)
		go func() { // its arrival looks at the line from the front
			h, _, err := s.acquireFor(t.Context(), of(4, ""), time.Minute)
			third <- grant{h, err}
		}()
		behind := served(t, "the second", second)
		waitFor(t, func() bool { return s.lined() == 2 })
		if !preempted(ctx) {
			t.Error("the background fetch was not pre-empted")
		}
		waits(t, "the first, whose repository's share is held", first)
		waits(t, "the third", third)
		behind.release()
		served(t, "the third", third).release()
		same.release()
		served(t, "the first", first).release()
		running.release()
		emptySlots(t, s)
	})

	t.Run("R-REPO-055 a fetch that ends gives its slot on and costs no background fetch its place", func(t *testing.T) {
		s := newSlots(2, nil)
		hold := s.takes(t, of(1, ""))
		ctx, running := takeBackground(t, s, 2, 8, 1, nil)
		next := s.joins(t.Context(), t, of(1, ""))
		hold.release() // both parts at once
		served(t, "the waiting fetch", next).release()
		if preempted(ctx) {
			t.Error("the background fetch was pre-empted for a slot that came free")
		}
		running.release()
		emptySlots(t, s)
	})

	t.Run("R-REPO-055 a wait that becomes one for the replica's slots is told then", func(t *testing.T) {
		s := partOf(8, 50) // a repository's share is 2, a caller's part of it 1
		var held []*slotHold
		for repo := int64(1); repo <= 8; repo++ {
			caller := ""
			if repo == 1 {
				caller = "alice"
			}
			held = append(held, s.takes(t, of(repo, caller)))
		}
		queued := countQueued(s)
		first := s.joins(t.Context(), t, of(1, "alice"))
		if n := queued.Load(); n != 0 {
			t.Errorf("a wait for the caller's part was told %d times", n)
		}
		held[0].exchanged() // her part of the repository's share is free, the replica is full
		waitFor(t, func() bool { return queued.Load() == 1 })
		held[1].release()
		served(t, "the fetch", first).release()
		for _, h := range held {
			h.release()
		}
		if n := queued.Load(); n != 1 {
			t.Errorf("the wait was told %d times, want once", n)
		}
		emptySlots(t, s)
	})
}
