//go:build integration

package bastioniface

import (
	"context"
	"net/http"
	"slices"
	"strings"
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

// TestR_BAS_015_ANarrowedDefaultEndpointIsRecordedAtTheStartAndAtTheStop: what a replica's start and stop leave in the database and in the
// feed, for every pair of recorded and own values. A narrower start is a grants entry, or a settings entry when requests without a
// credential end, once for replicas that start together; the stop of a wider replica says it again and stores nothing. Rows only.
func TestR_BAS_015_ANarrowedDefaultEndpointIsRecordedAtTheStartAndAtTheStop(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bst := s.registered("partners", e.registration("partners"))
	var h iface.Handshake
	s.iface(bst, http.MethodGet, iface.PathHandshake, nil).decode(t, &h)
	b := s.bastionClient(bst)
	b.cursor = h.Feed.Cursor
	ctx := context.Background()

	wide := bastionmain.EndpointAccess{
		Exposure: "all", CacheFill: true, Surface: []string{"files", "packages"}, TokenTypes: []string{"cit", "pat", "sat"},
		Anonymous: true, Basic: true, RegistryTokenSeconds: 300, RegistryKeys: []string{"3f0c9a51d27be864", "a1b2c3d4e5f60718"},
	}
	with := func(change func(a *bastionmain.EndpointAccess)) bastionmain.EndpointAccess {
		a := wide
		change(&a)
		return a
	}
	replica := func(a bastionmain.EndpointAccess) *bastionmain.EndpointAccessRecord {
		return bastionmain.NewEndpointAccessRecord(bastionmain.EndpointAccessOptions{
			DB: s.db, Recorder: s.rec, Actor: authz.ConfigurationActor(), Endpoint: "default", Access: a,
		})
	}
	start := func(a bastionmain.EndpointAccess) *bastionmain.EndpointAccessRecord {
		t.Helper()
		r := replica(a)
		if _, err := r.Start(ctx); err != nil {
			t.Fatal(err)
		}
		return r
	}
	stop := func(r *bastionmain.EndpointAccessRecord) {
		t.Helper()
		if _, err := r.Stop(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// step runs act and holds the events it recorded and the kinds of the entries the feed handed out for them.
	step := func(name string, events int, kinds string, act func()) {
		t.Helper()
		seen, applied := len(s.rec.named(audit.EventEndpointAccessChanged)), len(b.order)
		act()
		b.poll(0)
		var got []string
		for _, id := range b.order[applied:] {
			got = append(got, string(b.applied[id].Kind))
		}
		slices.Sort(got)
		if n := len(s.rec.named(audit.EventEndpointAccessChanged)) - seen; n != events || strings.Join(got, " ") != kinds {
			t.Errorf("%s: %d events and the entries %v, want %d and %q", name, n, got, events, kinds)
		}
	}
	stored := func() string {
		return e.text(`SELECT value::text FROM system_state WHERE key = 'default_endpoint_access'`)
	}
	const grants, settings = string(iface.FeedGrants), string(iface.FeedSettings)

	step("a stop before any start", 0, "", func() { stop(replica(wide)) })
	var old *bastionmain.EndpointAccessRecord
	step("the first start", 0, "", func() { old = start(wide) })
	step("a start and a stop with the recorded values", 0, "", func() { stop(start(wide)) })

	// Every member alone: the narrower start, then the stop of the old replica, then the way back, a widening except where a type came.
	for _, c := range []struct {
		name        string
		a           bastionmain.EndpointAccess
		kinds, back string
	}{
		{"exposure by rules", with(func(a *bastionmain.EndpointAccess) { a.Exposure = "rules" }), grants, ""},
		{"no cache fill", with(func(a *bastionmain.EndpointAccess) { a.CacheFill = false }), grants, ""},
		{"a type gone while another came", with(func(a *bastionmain.EndpointAccess) { a.TokenTypes = []string{"cit", "lnk", "sat"} }), grants, grants},
		{"no package route", with(func(a *bastionmain.EndpointAccess) { a.Surface = []string{"files"} }), grants, ""},
		{"no token as a password", with(func(a *bastionmain.EndpointAccess) { a.Basic = false }), grants + " " + settings, ""},
		{"bound tokens only", with(func(a *bastionmain.EndpointAccess) { a.BoundTokensOnly = true }), grants, ""},
		{"a shorter registry token", with(func(a *bastionmain.EndpointAccess) { a.RegistryTokenSeconds = 60 }), grants, ""},
		{"no anonymous request", with(func(a *bastionmain.EndpointAccess) { a.Anonymous = false }), settings, ""},
		{"no anonymous request and a type gone", with(func(a *bastionmain.EndpointAccess) { a.Anonymous, a.TokenTypes = false, []string{"sat"} }), grants + " " + settings, ""},
	} {
		step(c.name+": the start", 1, c.kinds, func() { start(c.a) })
		narrow := stored()
		step(c.name+": the stop of the old replica", 1, c.kinds, func() { stop(old) })
		if stored() != narrow {
			t.Errorf("%s: the stop stored %s", c.name, stored())
		}
		step(c.name+": back", 1, c.back, func() { old = start(wide) })
		old = replica(wide) // one that started before the narrowing
	}
	step("a type added", 1, "", func() {
		start(with(func(a *bastionmain.EndpointAccess) { a.TokenTypes = []string{"cit", "lnk", "pat", "sat"} }))
	})
	step("the type taken off again", 1, grants, func() { start(wide) })

	rules := with(func(a *bastionmain.EndpointAccess) { a.Exposure = "rules" })
	step("two replicas that start together", 1, grants, func() {
		var wg sync.WaitGroup
		for range 2 {
			wg.Go(func() {
				if _, err := replica(rules).Start(ctx); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
	})
	// A replica of the old configuration starts again during the rollout: it stores its values, and at its stop they are the recorded ones.
	step("an old replica that started again", 2, grants, func() { stop(start(wide)) })

	e.exec(`UPDATE system_state SET value = '{"exposure":"rules"}'::jsonb WHERE key = 'default_endpoint_access'`)
	step("recorded values that do not read, a narrow start", 1, grants, func() { start(rules) })

	evs := s.rec.named(audit.EventEndpointAccessChanged)
	const first = `{"after":{"exposure":"rules","cacheFill":true,"surface":["files","packages"],"tokenTypes":["cit","pat","sat"],"boundTokensOnly":false,"anonymous":true,"basic":true,"registryTokenSeconds":300,"registryKeys":["3f0c9a51d27be864","a1b2c3d4e5f60718"]},` +
		`"before":{"exposure":"all","cacheFill":true,"surface":["files","packages"],"tokenTypes":["cit","pat","sat"],"boundTokensOnly":false,"anonymous":true,"basic":true,"registryTokenSeconds":300,"registryKeys":["3f0c9a51d27be864","a1b2c3d4e5f60718"]},"endpoint":"default","phase":`
	if string(evs[0].Details) != first+`"start"}` || string(evs[1].Details) != first+`"stop"}` || evs[0].Actor != authz.ConfigurationActor() {
		t.Errorf("endpoint.access.changed: %s, %s by %+v", evs[0].Details, evs[1].Details, evs[0].Actor)
	}
}
