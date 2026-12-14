package proxy

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/outbound"
	"github.com/guided-traffic/quader/internal/proxy/upstream"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/repository"
)

// quietAdapter is a format without a discovery document: a fetch goes straight to its slot.
type quietAdapter struct{ Adapter }

func (quietAdapter) DiscoveryDocument() (string, string, bool) { return "", "", false }

// R-REPO-026, R-REPO-040: a fetch whose every waiter's client has gone, while it still waits for its slot, gives its place up at once;
// only a fetch that holds its slot outlives its clients. Many callers (as many anonymous address prefixes, each under its own request
// and upstream figures) that ask for distinct uncached paths and leave at once therefore leave no fetch behind that waits outside
// server.max_in_flight and the memory guard: the waiting fetches are bounded by the clients that wait, not by the request rate. Unit
// tier, about 100 ms, no upstream, no data: the repository's one slot is held, so every fetch would queue for 30 s.
func TestR_REPO_026_AFetchWhoseClientsLeftBeforeItsSlotGivesItsPlaceUp(t *testing.T) {
	reg, err := cache.NewRegistry(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := hsProxyConfig(t)
	cfg.QueueTimeoutSeconds = 30
	s := repository.RemoteSettings{
		Cache: repository.RemoteCache{StoreArtifacts: true},
		URL:   "http://127.0.0.1:9/", AuthMode: repository.AuthNone, OutboundProxy: repository.OutboundProxy{Mode: repository.ProxyDirect},
		ConnectTimeoutMs: 1000, ReadTimeoutMs: 1000, Limits: repository.RemoteLimits{MaxConcurrentFetches: 1},
	}
	clients, err := upstream.New(upstream.Options{Factory: outbound.New(allowLoopbackOutbound()), Caches: reg, Proxy: cfg, SafetyTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	cl, err := clients.Ephemeral("r", s, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(cl.Close)
	e, err := newEngine(Options{Runner: nothingStored{}, Items: noItems{}, Caches: reg, Clients: staticClients{cl}, Config: cfg}, false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.cancel)
	rem := Remote{Repo: repository.Repository{ID: "7", Name: qname.Repo{Project: "it", Key: "r"}, Class: repository.Remote}, Settings: s, id: 7}
	e.state.Set(rem.id, &repoState{gone: map[string]string{}})
	busy, _, err := e.slots.acquire(context.Background(), rem.id, 1, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	flights := func() int { e.fmu.Lock(); defer e.fmu.Unlock(); return len(e.flights) }

	const callers = 200
	for i := range callers {
		ctx, leave := context.WithCancel(context.Background())
		rq := Request{Remote: rem, Path: "pkg/n" + strconv.Itoa(i), Kind: Metadata, Adapter: quietAdapter{}}
		done := make(chan waitEnd, 1)
		go func() { _, end := e.collapse(ctx, rq, &reqState{role: roleLeader}); done <- end }()
		waitFor(t, func() bool { return flights() > 0 || len(done) > 0 }) // the flight is waiting for the slot
		leave()
		if end := <-done; end != endGone {
			t.Fatalf("caller %d: the wait ended with %v, want the client's leaving", i, end)
		}
	}
	// Before the repair the fetches of all 200 stayed queued for the 30 s of the queue timeout; waitFor gives up after 5 s.
	waitFor(t, func() bool { return flights() == 0 })

	t.Run("R-REPO-026 a fetch that a client still waits for keeps its place, and a late joiner of an abandoned flight leads its own", func(t *testing.T) {
		rq := Request{Remote: rem, Path: "pkg/kept", Kind: Metadata, Adapter: quietAdapter{}}
		stay, cancelStay := context.WithCancel(context.Background())
		defer cancelStay()
		leaveCtx, leave := context.WithCancel(context.Background())
		results := make(chan waitEnd, 2)
		go func() { _, end := e.collapse(leaveCtx, rq, &reqState{role: roleLeader}); results <- end }()
		waitFor(t, func() bool { return flights() == 1 })
		go func() { _, end := e.collapse(stay, rq, &reqState{role: roleLeader}); results <- end }()
		key := flightKeyOf(rq)
		waitFor(t, func() bool {
			e.fmu.Lock()
			defer e.fmu.Unlock()
			return e.flights[key] != nil && e.flights[key].joined.Load() == 1
		})
		leave()
		if end := <-results; end != endGone {
			t.Fatalf("the leaving client: %v", end)
		}
		time.Sleep(50 * time.Millisecond)
		if flights() != 1 {
			t.Fatal("the fetch gave its place up although a client still waits for it")
		}
		busy.release()
		if end := <-results; end != endDone {
			t.Fatalf("the waiting client: %v", end)
		}
	})
}

// flightKeyOf is the key of the flight of a request.
func flightKeyOf(rq Request) string {
	return kv.NewFlightKey(rq.Remote.id, rq.Path, rq.Variant).String()
}

// allowLoopbackOutbound is an outbound configuration that may reach the loopback addresses.
func allowLoopbackOutbound() config.Outbound {
	cfg := config.Outbound{TLS: config.OutboundTLS{UseSystemRoots: true, MinVersion: "1.2"}}
	cfg.AddressPolicy.AllowCIDRs = []string{"127.0.0.0/8", "::1/128"}
	return cfg
}
