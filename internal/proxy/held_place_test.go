package proxy

import (
	"context"
	"testing"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// leavingStore ends a request while the counters answer the take of its lease.
type leavingStore struct {
	*kv.MemoryLimits
	leave func()
}

func (s *leavingStore) Run(ctx context.Context, b *kv.LimitBatch) ([]kv.LimitResult, error) {
	res, err := s.MemoryLimits.Run(ctx, b)
	if leave := s.leave; leave != nil {
		s.leave = nil
		leave()
	}
	return res, err
}

// TestR_LIM_024_AFetchKeepsThePlaceOfALeaderThatLeavesAtItsCheck: the request that leads a fetch ends while step 9a runs, and the fetch
// goes on for the others that wait for it: it holds the leader's place until it has ended. A fake upstream of 256 KiB; milliseconds.
func TestR_LIM_024_AFetchKeepsThePlaceOfALeaderThatLeavesAtItsCheck(t *testing.T) {
	var one limits.Figures
	one[limits.ParallelTransfers] = 1
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p-one", Key: "one", Name: "one", Figures: one}},
		Rules:    []limits.Rule{{ID: "r-users", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryUser, Profile: "one"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	store := &leavingStore{MemoryLimits: kv.NewMemoryLimits()}
	le := limits.NewEngine(limits.Options{Store: store, Index: func() *limits.Index { return x }, Replica: "r1"})
	begin := func() *limits.Charge {
		return le.Begin(limits.Caller{Kind: limits.CallerUser, PrincipalID: "u", TokenID: "tok-u"}, qname.Repo{Project: "it", Key: "r"})
	}
	next := func() string {
		err := begin().Admit(context.Background())
		if e, ok := errs.As(err); ok {
			return e.Code
		}
		return ""
	}

	w := newArrivingWorld(t)
	leader := begin()
	store.leave = func() { le.Finish(leader) }
	beside := make(chan string, 1)
	w.asked = func(string) { beside <- next() }
	r := w.ask(limits.WithCharge(context.Background(), leader), &taker{}, nil)
	if got := <-beside; got != limits.CodeTooManyParallelTransfers {
		t.Errorf("a transfer beside the fetch at a figure of 1: %q, want %s", got, limits.CodeTooManyParallelTransfers)
	}
	close(w.rest)
	close(w.items.gate)
	w.whole(t, "the fetch", r, 200, 0, arrivingSize)
	w.idle(t)
	if got := next(); got != "" {
		t.Errorf("a transfer after the fetch: %q, want it admitted before a flush", got)
	}
}
