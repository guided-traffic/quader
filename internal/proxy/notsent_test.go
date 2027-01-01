package proxy

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// R-LIM-022: an upstream request step 9a admitted is given back when the remote engine then sends nothing, because the open
// circuit answers, the slot queue times out or the caller's own fetches hold its part of the slots. The caller's figure allows one
// upstream request an hour; requests that send nothing leave it, and the last is still admitted. In-memory counters, no upstream;
// milliseconds.
func TestR_LIM_022_AnUpstreamRequestTheRemoteEngineDoesNotSendIsGivenBack(t *testing.T) {
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := hsProxyConfig(t)
	cfg.QueueTimeoutSeconds = 0 // a busy slot times the queue out at once
	e, err := newEngine(Options{Runner: noRunner{}, Items: noItems{}, Caches: reg, Config: cfg}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	rem := Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote}, id: 7}
	rem.Settings.Availability.CircuitOpenSeconds = 300
	rem.Settings.Limits.MaxConcurrentFetches = 1
	rem.Settings.Cache.StoreArtifacts = true

	var one limits.Figures
	one[limits.UpstreamRequestsPerHour] = 1
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p-one", Key: "one", Name: "one", Figures: one}},
		Rules:    []limits.Rule{{ID: "r-anon", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "one"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	le := limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 },
	})
	caller := limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr("198.51.100.30")}
	query := func() error {
		c := le.Begin(caller, qname.Repo{})
		defer le.Finish(c)
		ctx := limits.WithCharge(context.Background(), c)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://upstream.invalid/q", nil)
		_, err := e.queryFetch(ctx, QueryRequest{Remote: rem, Path: "q", Caller: CallerFacts{SpoolKey: "anonymous"}}, nil, req, 0, nil)
		return err
	}
	codeOf := func(err error) string {
		if ee, ok := errs.As(err); ok {
			return ee.Code
		}
		return ""
	}

	e.state.Set(rem.id, &repoState{gone: map[string]goneMark{}, hasOpen: true, openUntil: time.Now().Add(time.Hour)})
	for range 2 {
		if err := query(); codeOf(err) != errs.CodeUpstreamAssumedOffline {
			t.Fatalf("the open circuit: %v", err)
		}
	}
	e.state.Set(rem.id, &repoState{gone: map[string]goneMark{}})
	hold, _, err := e.slots.acquire(context.Background(), rem.id, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := query(); codeOf(err) != errs.CodeFetchQueueTimeout {
		t.Fatalf("the busy slot: %v", err)
	}
	hold.release()
	rem.Settings.Limits.MaxConcurrentFetches, e.slots.callerPercent = 8, 25 // two fetches of a caller, and two queries
	mine := slotAsk{repo: rem.id, budget: 8, caller: "anonymous"}
	first, second := e.slots.takes(t, mine), e.slots.takes(t, mine)
	if err := query(); !errors.Is(err, errCallerSlots) {
		t.Fatalf("the caller's part is held: %v", err)
	}
	first.release()
	second.release()
	e.state.Set(rem.id, &repoState{gone: map[string]goneMark{}, hasOpen: true, openUntil: time.Now().Add(time.Hour)})
	if err := query(); codeOf(err) != errs.CodeUpstreamAssumedOffline {
		t.Fatalf("after requests that sent nothing the upstream request is refused: %v", err)
	}
}
