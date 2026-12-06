package mirror

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/repository"
)

// fakeBounds is a storage bound the test sets: the kind that holds ("" for none) with its figures, and the repositories asked.
type fakeBounds struct {
	mu          sync.Mutex
	kind        string
	used, limit int64
	asked       []string
}

func (f *fakeBounds) Bound(_ context.Context, repo repository.Repository, _ int64) (string, int64, int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, repo.Name.String())
	return f.kind, f.used, f.limit, nil
}

func (f *fakeBounds) set(kind string, used, limit int64) {
	f.mu.Lock()
	f.kind, f.used, f.limit = kind, used, limit
	f.mu.Unlock()
}

// R-REPO-052, storage.md R-STOR-029: a mirror without a maxBytes of its own stops at its project's quota and at the capacity guard's
// warning level like at maxBytes: the pass ends bound_reached with the bound's kind, keeps its pending names, writes
// mirror.bound_reached with the bound's figures once, and a later pass asks nothing upstream while the bound holds.
func TestR_REPO_052_TheProjectQuotaAndTheCapacityStopAMirror(t *testing.T) {
	for _, kind := range []string{BoundQuota, BoundCapacity} {
		t.Run(kind, func(t *testing.T) {
			b := &fakeBounds{}
			g := newRig(t, []string{"@acme/*"}, `{"concurrency":1}`)
			g.bounds = b
			g.eng = g.newEngine("holder-a")
			g.names("@acme/a", "@acme/b", "@acme/c")
			for _, n := range []string{"@acme/a", "@acme/b", "@acme/c"} {
				g.plan(n, "1.0.0")
			}
			g.host.fill = func(item discover.Item, _ int) (FillResult, error) {
				if len(g.host.stored()) == 1 { // after the first artifact the bound holds
					b.set(kind, 4096, 4000)
				}
				return FillResult{Bytes: 100}, nil
			}
			res, err := g.run()
			if err != nil {
				t.Fatal(err)
			}
			mustEqual(t, "outcome", fmt.Sprint(res.get("outcome")), "bound_reached")
			mustEqual(t, "the bound in the state", g.store.state(rigRepoID).BoundReached, kind)
			if len(g.store.names(rigRepoID)) == 0 {
				t.Fatal("the pending names were not kept")
			}
			evs := g.rec.of(audit.EventMirrorBoundReached)
			if len(evs) != 1 {
				t.Fatalf("bound_reached events: %d", len(evs))
			}
			var d map[string]any
			_ = json.Unmarshal(evs[0].Details, &d)
			mustEqual(t, "bound", d["bound"].(string), kind)
			mustEqual(t, "usedBytes", d["usedBytes"].(float64), 4096)
			mustEqual(t, "limitBytes", d["limitBytes"].(float64), 4000)

			stored := len(g.host.stored())
			g.clock.advance(2 * time.Hour)
			calls := g.lister.namesCalls
			if res, err = g.run(); err != nil {
				t.Fatal(err)
			}
			mustEqual(t, "outcome while it holds", fmt.Sprint(res.get("outcome")), "bound_reached")
			if g.lister.namesCalls != calls || len(g.host.stored()) != stored {
				t.Fatal("a pass under a bound that holds sent a request")
			}

			b.set("", 0, 0)
			g.clock.advance(2 * time.Hour)
			if res, err = g.run(); err != nil {
				t.Fatal(err)
			}
			mustEqual(t, "outcome once the bound is gone", fmt.Sprint(res.get("outcome")), "complete")
			mustEqual(t, "the bound is cleared", g.store.state(rigRepoID).BoundReached, "")
		})
	}
}
