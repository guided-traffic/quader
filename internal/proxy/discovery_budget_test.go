package proxy

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/cluster/kv"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// indexedAdapter is a format whose upstream addresses follow a discovery document; held, when set, holds the fetch before it asks for it.
type indexedAdapter struct {
	refusingAdapter
	held <-chan struct{}
}

func (a indexedAdapter) DiscoveryDocument() (string, string, bool) {
	if a.held != nil {
		<-a.held
	}
	return "index.json", "", true
}

func (a indexedAdapter) Discover(context.Context, []byte) (Adapter, error) { return a, nil }

// liveItems is the world's item store whose committed files are live.
type liveItems struct{ *spoolingItems }

func (s liveItems) Live(_ context.Context, _ items.RepoRef, path string) (items.Item, bool, error) {
	_, ok := s.committed.Load(path)
	return items.Item{Path: path, Kind: items.KindFile, ContentStatus: "ok"}, ok, nil
}

// requestsPerHour is a limits engine under which every anonymous address has n upstream requests in an hour; its counters are in memory.
func requestsPerHour(n int64) *limits.Engine {
	var figures limits.Figures
	figures[limits.UpstreamRequestsPerHour] = n
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p", Key: "few", Name: "few", Figures: figures}},
		Rules:    []limits.Rule{{ID: "r", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "few"}},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	return limits.NewEngine(limits.Options{
		Store: kv.NewMemoryLimits(), Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 },
	})
}

// R-LIM-022, R-REPO-026: the refusal of a caller's upstream budget answers that caller alone, also where the fetch it leads met it at the
// discovery document: a request that waited for the fetch fetches under its own budget. In-memory counters and a loopback upstream,
// bodies of bytes; milliseconds.
func TestR_LIM_022_ABudgetMetAtTheDiscoveryDocumentIsItsCallersOwn(t *testing.T) {
	w := newRefusedWorld(t)
	w.body = []byte("{}")
	w.e.o.Items = liveItems{w.items}
	w.e.o.Blobs = storeAway{} // a document is served as it was fetched: each fetch reads its own
	le := requestsPerHour(2)  // the discovery document and the file
	ask := func(client, path string, held <-chan struct{}) <-chan error {
		done := make(chan error, 1)
		go func() {
			c := le.Begin(limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr(client)}, qname.Repo{})
			defer le.Finish(c)
			rq := w.artifact(path)
			rq.Adapter = indexedAdapter{held: held}
			rq.Serve = func(context.Context, http.ResponseWriter, items.Item) error { return nil }
			done <- w.e.Artifact(limits.WithCharge(context.Background(), c), rq, &clientWriter{header: http.Header{}}, httptest.NewRequest(http.MethodGet, "/x", nil))
		}()
		return done
	}
	const spent, other = "198.51.100.30", "203.0.113.30"
	if err := within(t, "the first file", 3*time.Second, ask(spent, "pkg/a.tgz", nil)); err != nil {
		t.Fatal(err)
	}
	w.wantGets(t, 2, "a file and its discovery document")

	held := make(chan struct{})
	leader := ask(spent, "pkg/b.tgz", held)
	key := w.rem.flightKey("pkg/b.tgz", "").String()
	joined := func(n int64) func() bool {
		return func() bool {
			w.e.fmu.Lock()
			defer w.e.fmu.Unlock()
			fl := w.e.flights[key]
			return fl != nil && fl.joined.Load() == n
		}
	}
	waitFor(t, joined(0))
	waiter := ask(other, "pkg/b.tgz", nil)
	waitFor(t, joined(1))
	close(held)
	err := within(t, "the caller at its budget", 3*time.Second, leader)
	if ee, ok := errs.As(err); !ok || ee.Status() != http.StatusTooManyRequests || ee.Code != errs.CodeUpstreamLimitReached || ee.Headers["Cache-Status"] == "" {
		t.Errorf("the caller at its budget: %v, want its 429 with a Cache-Status", err)
	}
	if err := within(t, "the caller that waited", 3*time.Second, waiter); err != nil {
		t.Errorf("the caller that waited: %v, want the file", err)
	}
	w.wantGets(t, 4, "the second caller's file and discovery document")
}
