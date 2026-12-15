//go:build integration

package bastioniface

import (
	"context"
	"net/http"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
)

// TestR_BAS_057_AMovedBindingPutsOneSettingsEntryInTheFeed (Q-BAS-579): a replica that starts with host_roots other than the ones the
// database recorded records them with endpoint.host_roots.changed, which the feed hands every Bastion as one settings entry; a
// replica that starts with the recorded ones, the first start without a binding, and the second of two replicas that start together
// with the same new host_roots put nothing in the feed. Rows only.
func TestR_BAS_057_AMovedBindingPutsOneSettingsEntryInTheFeed(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bid := e.registration("partners")
	bst := s.registered("partners", bid)
	var h iface.Handshake
	if rp := s.iface(bst, http.MethodGet, iface.PathHandshake, nil); rp.Status != http.StatusOK {
		t.Fatalf("handshake: %d %s", rp.Status, rp.Body)
	} else {
		rp.decode(t, &h)
	}
	b := s.bastionClient(bst)
	b.cursor = h.Feed.Cursor
	start := func(roots map[string]string) bool {
		t.Helper()
		changed, err := bastionmain.RecordBoundHosts(context.Background(), bastionmain.BoundHostsOptions{
			DB: s.db, Recorder: s.rec, Actor: authz.ConfigurationActor(), Endpoint: "default", Roots: roots,
		})
		if err != nil {
			t.Fatal(err)
		}
		return changed
	}
	entries := func() []iface.FeedEntry {
		t.Helper()
		applied := len(b.order)
		b.poll(0)
		var out []iface.FeedEntry
		for _, id := range b.order[applied:] {
			out = append(out, b.applied[id])
		}
		return out
	}

	if start(nil) || len(entries()) != 0 {
		t.Fatal("the first start without a binding recorded a change")
	}
	moved := map[string]string{"mirror.example.com": "web/docker-local"}
	if !start(map[string]string{"mirror.example.com": "web/docker-hub"}) || len(entries()) != 1 {
		t.Fatal("a new binding put no settings entry in the feed")
	}
	// Two replicas start together with the binding moved to another repository: one records it.
	var wg sync.WaitGroup
	results := make(chan bool, 2)
	for range 2 {
		wg.Go(func() {
			changed, err := bastionmain.RecordBoundHosts(context.Background(), bastionmain.BoundHostsOptions{
				DB: s.db, Recorder: s.rec, Actor: authz.ConfigurationActor(), Endpoint: "default", Roots: moved,
			})
			if err != nil {
				t.Error(err)
			}
			results <- changed
		})
	}
	wg.Wait()
	close(results)
	n := 0
	for c := range results {
		if c {
			n++
		}
	}
	if es := entries(); n != 1 || len(es) != 1 || es[0].Kind != iface.FeedSettings {
		t.Fatalf("two replicas that moved the binding together: %d recorded it, the feed has %+v, want one settings entry", n, es)
	}
	if start(moved) || len(entries()) != 0 {
		t.Fatal("a start with the recorded binding put an entry in the feed")
	}
	evs := s.rec.named(audit.EventEndpointHostRootsChanged)
	if len(evs) != 2 || string(evs[1].Details) != `{"after":{"mirror.example.com":"web/docker-local"},"before":{"mirror.example.com":"web/docker-hub"},"endpoint":"default"}` ||
		evs[1].Actor != authz.ConfigurationActor() {
		t.Fatalf("endpoint.host_roots.changed: %+v", evs)
	}
}
