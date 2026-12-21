package proxy

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// Several worker slots and one remote (repositories-and-proxy.md R-REPO-055, Q-HA-585). Unit tier, no data.

// Four runs of one worker fetch from a remote with limits.maxConcurrentFetches 2: the background share is one, so one fetch runs at a
// time however many slots the worker has.
func TestR_REPO_055_FourWorkerSlotsNeverFetchMoreThanARemotesShare(t *testing.T) {
	s := newSlots(256, nil)
	const budget = 2
	share := BackgroundShare(budget, 4)
	var open, most, done atomic.Int32
	finished := make(chan struct{}, 4)
	for range 4 { // the slots
		go func() {
			for range 3 { // the files of a run
				_, h, err := s.acquireBackground(context.Background(), 1, budget, share)
				if err != nil {
					t.Error(err)
					break
				}
				if n := open.Add(1); n > most.Load() {
					most.Store(n)
				}
				time.Sleep(2 * time.Millisecond) // the exchange
				open.Add(-1)
				h.release()
				done.Add(1)
			}
			finished <- struct{}{}
		}()
	}
	for range 4 {
		<-finished
	}
	if most.Load() != 1 || done.Load() != 12 {
		t.Fatalf("%d fetches at once and %d done, want 1 and 12", most.Load(), done.Load())
	}
}

// Another worker works on the repository too: the share is divided, a fetch that waits takes the place the other gives back, and the
// part is never below one.
func TestR_REPO_055_AShareDividedAmongWorkersIsReadWhileAFetchWaits(t *testing.T) {
	s := newSlots(256, nil)
	var part atomic.Int32
	part.Store(2)
	s.share = func(_ context.Context, repoID int64, share int) int {
		if repoID != 1 || share != 4 {
			t.Errorf("asked for repository %d and share %d", repoID, share)
		}
		return int(part.Load())
	}
	_, a := takeBackground(t, s, 1, 64, 4, nil)
	_, b := takeBackground(t, s, 1, 64, 4, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, _, err := s.acquireBackground(ctx, 1, 64, 4); err == nil {
		t.Fatal("a third fetch started above this worker's part of the share")
	}
	part.Store(0) // the other worker has most of the runs: one fetch stays
	a.release()
	b.release()
	_, c := takeBackground(t, s, 1, 64, 4, nil)
	part.Store(4) // the other worker is done: the whole share again
	_, d := takeBackground(t, s, 1, 64, 4, nil)
	if n := s.background(1); n != 2 {
		t.Fatalf("%d background fetches", n)
	}
	c.release()
	d.release()
}

// A client's fetch takes its slot at once, whether one background fetch runs or four: it pre-empts one and waits for none.
func TestR_REPO_055_AClientWaitsNoLongerWithFourBusySlotsThanWithOne(t *testing.T) {
	for _, busy := range []int{1, 4} {
		s := newSlots(256, nil)
		budget := 16 // B is 4
		clients := make([]*slotHold, 0, budget)
		for range budget - busy { // the clients hold the rest of the repository's share
			h, _, err := s.acquire(context.Background(), 1, budget, time.Second)
			if err != nil {
				t.Fatal(err)
			}
			clients = append(clients, h)
		}
		var bg []*slotHold
		for range busy {
			_, h := takeBackground(t, s, 1, budget, 4, nil)
			bg = append(bg, h)
		}
		queued := countQueued(s)
		h, wait, err := s.acquire(context.Background(), 1, budget, time.Second)
		if err != nil || queued.Load() != 0 {
			t.Fatalf("%d busy background slots: the client's fetch queued (%v, %d)", busy, err, queued.Load())
		}
		if wait > 50*time.Millisecond || s.background(1) != busy-1 {
			t.Errorf("%d busy background slots: waited %s, %d background fetches left", busy, wait, s.background(1))
		}
		for _, x := range append(append(clients, bg...), h) {
			x.release()
		}
	}
}
