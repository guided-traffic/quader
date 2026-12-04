package proxy

import (
	"context"
	"net/http"
	"net/netip"
	"testing"

	"github.com/guided-traffic/quader/internal/cluster"
	"github.com/guided-traffic/quader/internal/limits"
	"github.com/guided-traffic/quader/internal/qname"
)

// upstreamSum sums the upstream requests and the background downloads the usage store learnt, per subject.
type upstreamSum struct{ upstream, background map[string]int64 }

func (u *upstreamSum) Add(d limits.UsageDelta) {
	u.upstream[d.Subject.String()] += d.Upstream
	u.background[d.Subject.String()] += d.Background
}

// R-LIM-006, R-LIM-037, Q-LIM-54, Q-LIM-315: every exchange of a background request with the upstream is one upstream request of
// the charge it carries, counted once: a person's download, whose first exchange its decision counted, and a probe's download, whose
// every exchange counts in the ceiling of its caller's class and in no budget key. Three sends of the fetcher against a stub on
// loopback that answers a few bytes; in-memory counters (the usage store's flush is the engine's, one call); milliseconds.
func TestR_LIM_006_EveryExchangeOfABackgroundRequestIsCountedOnce(t *testing.T) {
	ctx := context.Background()
	w := newQueryWorld(t, func(rw http.ResponseWriter, _ *http.Request) { _, _ = rw.Write([]byte("ok")) })
	ceiling := limits.Ceiling{RepoID: w.rem.id, Class: limits.CeilingAnonymous, UpstreamRequestsPerHour: 100}
	var figures limits.Figures
	figures[limits.UpstreamRequestsPerHour] = 1000 // a figure, so that step 9a counts its upstream request in the window
	x := limits.NewIndex(limits.Snapshot{
		Profiles: []limits.Profile{{ID: "p-open", Key: "open", Name: "open", Figures: figures}},
		Rules: []limits.Rule{{
			ID: "r-anon", Place: limits.InstancePlace(), WhoKind: limits.WhoEvery, WhoRef: limits.EveryAnonymous, Profile: "open",
		}},
		Ceilings: []limits.Ceiling{ceiling},
		Settings: limits.Settings{Mode: limits.ModeEnforce, BlockSeconds: 900, Version: 1},
	})
	usage := &upstreamSum{upstream: map[string]int64{}, background: map[string]int64{}}
	store := cluster.NewMemoryLimits()
	le := limits.NewEngine(limits.Options{
		Store: store, Index: func() *limits.Index { return x }, Replica: "r1", Share: func() int { return 1 }, Usage: usage,
	})
	caller := limits.Caller{Kind: limits.CallerAnonymous, Anonymous: true, Client: netip.MustParseAddr("198.51.100.60")}
	cl, err := w.e.o.Clients.For(ctx, w.rem.Repo, w.rem.Settings)
	if err != nil {
		t.Fatal(err)
	}
	sendThree := func(t *testing.T, c *limits.Charge) {
		t.Helper()
		f := &fetcher{
			e: w.e, rq: Request{Remote: w.rem, Path: "pkg", Kind: Metadata, Priority: PriorityBackground, Adapter: quietAdapter{}},
			st: &reqState{role: roleMirror}, fl: &flight{done: make(chan struct{})}, cl: cl, charge: c,
		}
		for range 3 {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, cl.Origin().String()+"pkg", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, cancel, _, err := f.send(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
			cancel()
		}
	}
	window := func(t *testing.T, key string) int64 {
		t.Helper()
		used, err := le.Live(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		return used[limits.UpstreamRequestsPerHour]
	}
	subject, _ := limits.SubjectOf(caller)

	t.Run("a person's download: the decision's upstream request and two more", func(t *testing.T) {
		ticket, ok, err := le.StartDownload(ctx, caller, qname.Repo{Project: "it", Key: "search"}, w.rem.id)
		if err != nil || !ok || !ticket.Charged() {
			t.Fatalf("ticket %+v, ok %t, err %v", ticket, ok, err)
		}
		c := le.Resume(ticket, w.rem.id)
		sendThree(t, c)
		c.Done()
		le.Flush(ctx)
		if got := window(t, ticket.Key); got != 3 {
			t.Fatalf("the person's upstream window holds %d, want 3 for three exchanges", got)
		}
		if got := usage.upstream[subject.String()]; got != 3 {
			t.Fatalf("the usage store learnt %d upstream requests of the person, want 3 (%v)", got, usage.upstream)
		}
	})

	t.Run("a probe's download: three in the ceiling, none in the caller's budget key", func(t *testing.T) {
		probe := le.Begin(caller, qname.Repo{Project: "it", Key: "search"})
		before := window(t, ceiling.Key())
		ticket, ok, err := probe.AdmitProbe(ctx, w.rem.id)
		if err != nil || !ok || !ticket.CeilingOnly() {
			t.Fatalf("ticket %+v, ok %t, err %v", ticket, ok, err)
		}
		le.Finish(probe)
		c := le.Resume(ticket, w.rem.id)
		sendThree(t, c)
		c.Done()
		le.Flush(ctx)
		if got := window(t, ceiling.Key()) - before; got != 3 {
			t.Fatalf("the ceiling's upstream window gained %d, want 3", got)
		}
		if got := window(t, probe.Key) - 3; got != 0 { // the person's three above share the address's budget key
			t.Fatalf("the caller's upstream window gained %d, want 0", got)
		}
		if got := usage.upstream[limits.System().String()]; got != 3 {
			t.Fatalf("the usage store learnt %d upstream requests of the system, want 3", got)
		}
	})
}
