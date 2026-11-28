//go:build integration

package bastioniface

import (
	"context"
	"net/http"
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
)

// TestR_BAS_138_ASecondDeploymentsFirstContactPutsASettingsEntryInTheFeed (Q-BAS-540): the handshake sends the registration's live
// deployments; a second deployment's first contact records bastion.deployments.changed in its transaction, which the feed hands every
// Bastion as one settings entry, and the next handshake counts two. The first deployment's own contact and a new replica of the second
// put nothing in the feed. Rows only.
func TestR_BAS_138_ASecondDeploymentsFirstContactPutsASettingsEntryInTheFeed(t *testing.T) {
	e := newEnv(t)
	s := e.newSite(siteOpts{})
	bid := e.registration("partners")
	bst := s.registered("partners", bid)
	handshake := func() iface.Handshake {
		t.Helper()
		var h iface.Handshake
		rp := s.iface(bst, http.MethodGet, iface.PathHandshake, nil)
		if rp.Status != http.StatusOK {
			t.Fatalf("handshake: %d %s", rp.Status, rp.Body)
		}
		rp.decode(t, &h)
		return h
	}
	h := handshake()
	if h.Configuration.Deployments != 1 {
		t.Fatalf("the first deployment's handshake counts %d deployments", h.Configuration.Deployments)
	}
	b := s.bastionClient(bst)
	b.cursor = h.Feed.Cursor
	if all, _ := b.poll(0); len(all) != 0 {
		t.Fatalf("the first deployment's contact put %v in the feed", ids(all))
	}

	// The second deployment's replicas, at a base URL of their own; the contact as the handshake records it.
	contacts := bastionmain.NewContacts(bastionmain.ContactOptions{DB: s.db, Audit: s.rec})
	contact := func(replica string) {
		t.Helper()
		rec := bastionmain.Recognition{Bastion: "partners", BastionID: bid, Interface: iface.InterfaceVersion, Replica: replica}
		rep := bastionmain.Report{ClientAddress: "198.51.100.30", UserAgent: "quader-bastion/0.14.0", ResponseBaseURL: "https://second.example.com"}
		if err := contacts.Record(context.Background(), rec, rep); err != nil {
			t.Fatal(err)
		}
	}
	contact("second-0")
	all, _ := b.poll(0)
	if len(all) != 1 || all[0].Kind != iface.FeedSettings {
		t.Fatalf("the second deployment's first contact put %+v in the feed, want one settings entry", all)
	}
	if evs := s.rec.named(audit.EventBastionDeploymentsChanged); len(evs) != 1 ||
		string(evs[0].Details) != `{"after":2,"before":1,"replica":"second-0","responseBaseUrl":"https://second.example.com"}` {
		t.Fatalf("bastion.deployments.changed: %+v", evs)
	}
	if h := handshake(); h.Configuration.Deployments != 2 {
		t.Fatalf("the handshake after the join counts %d deployments", h.Configuration.Deployments)
	}

	// The feed repeats an entry within its lookback; what counts is an entry the client has not applied yet.
	applied := len(b.order)
	contact("second-1")
	b.poll(0)
	if len(b.order) != applied || len(s.rec.named(audit.EventBastionDeploymentsChanged)) != 1 {
		t.Fatalf("a new replica of the second deployment put %v in the feed", b.order[applied:])
	}
}
