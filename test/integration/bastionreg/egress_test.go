//go:build integration

package bastionreg

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/httpserver/caller"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
)

// TestR_BAS_017_ARestoreDoesNotBringBackARemovedNetwork (R-HA-054): a PATCH that removes networks records bastion.updated with the
// journal entry {principalId, name, removed}, one that only adds records none; after a restore to a point before the removal, the
// replay of the entry removes the networks again and keeps the others in their order, already in effect the second time, and an
// unknown registration is reported as such.
func TestR_BAS_017_ARestoreDoesNotBringBackARemovedNetwork(t *testing.T) {
	e := newEnv(t)
	r, c := e.newCast("web-1", replicaOpts{})
	created := r.call("POST", bastions, c.admin, map[string]any{"name": "partners", "egress": []string{"198.51.100.16/28", "203.0.113.0/28", "2001:db8:4::/64"}})
	want(t, created, http.StatusCreated, "")
	bid := e.text(`SELECT id::text FROM principal WHERE kind = 'bastion' AND name = 'partners'`)
	want(t, r.call("PATCH", bastions+"/partners", c.admin, map[string]any{"egress": []string{"203.0.113.0/28"}}, "If-Match", "*"), http.StatusOK, "")
	want(t, r.call("PATCH", bastions+"/partners", c.admin, map[string]any{"egress": []string{"203.0.113.0/28", "192.0.2.0/28"}}, "If-Match", "*"), http.StatusOK, "")
	if n := e.number(`SELECT count(*) FROM revocation_outbox WHERE event = 'bastion.updated' AND entry ->> 'principalId' = $1 AND entry ->> 'name' = 'partners'
		AND entry -> 'removed' = '["198.51.100.16/28", "2001:db8:4::/64"]'::jsonb`, bid); n != 1 {
		t.Fatalf("journal entries of the removal = %d, want 1", n)
	}
	if n := e.number(`SELECT count(*) FROM revocation_outbox WHERE event = 'bastion.updated'`); n != 1 {
		t.Fatalf("%d journal entries of bastion.updated, want only the removal's", n)
	}

	// The restored row: the list of a point before the removal, with the network added since.
	e.exec(`UPDATE bastion SET egress = '{198.51.100.16/28,203.0.113.0/28,2001:db8:4::/64,192.0.2.0/28}'::cidr[] WHERE principal_id = $1::uuid`, bid)
	h, ok := journal.HandlerFor(audit.EventBastionUpdated)
	if !ok {
		t.Fatal("no replay handler")
	}
	replay := func(entry string) journal.Outcome {
		var res journal.Result
		if err := r.db.InTx(context.Background(), func(tx meta.Tx) error {
			var err error
			res, err = h.Apply(context.Background(), tx, journal.Env{Notifier: r.changes}, journal.Object{Event: audit.EventBastionUpdated, Entry: []byte(entry)})
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return res.Outcome
	}
	entry := `{"principalId":"` + bid + `","name":"partners","removed":["198.51.100.16/28","2001:db8:4::/64"]}`
	if got := replay(entry); got != journal.Applied {
		t.Fatalf("first replay: %s", got)
	}
	if got := e.text(`SELECT egress::text FROM bastion WHERE principal_id = $1::uuid`, bid); got != "{203.0.113.0/28,192.0.2.0/28}" {
		t.Fatalf("the list after the replay: %s", got)
	}
	if got := replay(entry); got != journal.AlreadyInEffect {
		t.Fatalf("second replay: %s", got)
	}
	if got := replay(`{"principalId":"0192f1c4-0000-7000-8000-00000000dead","name":"gone","removed":["198.51.100.16/28"]}`); got != journal.SubjectUnknown {
		t.Fatalf("an unknown registration: %s", got)
	}
}

// TestR_BAS_017_EachRegistrationNamesTheNetworksItsBastionConnectsFrom (Q-BAS-334, Q-BAS-430, Q-BAS-431): partners is created with
// its network, edge without one and is given its own by PATCH, which a caller with endpoints:read is refused, /0 is refused at the
// entry, and the change raises the revision and records bastion.updated with the lists before and after. The replica's snapshot
// follows the change area; then a forward with edge's token from partners' network is edge's request, served, but the caller's
// address it forwards does not count: the request is the Bastion's own, from its address. From edge's own network it counts.
func TestR_BAS_017_EachRegistrationNamesTheNetworksItsBastionConnectsFrom(t *testing.T) {
	e := newEnv(t)
	r, c := e.newCast("web-1", replicaOpts{})
	p := r.call("POST", bastions, c.admin, map[string]any{"name": "partners", "egress": []string{"198.51.100.16/28"}})
	want(t, p, http.StatusCreated, "")
	if got := fmt.Sprint(p.json(t)["egress"]); got != "[198.51.100.16/28]" {
		t.Fatalf("partners' networks: %s", got)
	}
	created := r.call("POST", bastions, c.admin, map[string]any{"name": "edge"})
	want(t, created, http.StatusCreated, "")
	if got := fmt.Sprint(created.json(t)["egress"]); got != "[]" {
		t.Fatalf("a registration created without networks: %s", got)
	}
	edgeID := e.text(`SELECT id::text FROM principal WHERE kind = 'bastion' AND name = 'edge'`)
	snap := bastionmain.NewRegistrationSnapshot(r.db, r.caches, quiet)
	if err := snap.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = snap.Stop(context.Background()) })

	want(t, r.call("PATCH", bastions+"/edge", c.auditor, map[string]any{"egress": []string{"203.0.113.0/28"}}, "If-Match", "*"), http.StatusForbidden, "")
	wide := r.call("PATCH", bastions+"/edge", c.admin, map[string]any{"egress": []string{"203.0.113.0/28", "0.0.0.0/0"}}, "If-Match", "*")
	want(t, wide, http.StatusUnprocessableEntity, "")
	if !strings.Contains(string(wide.Body), `"/egress/1"`) {
		t.Fatalf("the refusal of /0 does not point at the entry: %s", wide.Body)
	}
	set := r.call("PATCH", bastions+"/edge", c.admin, map[string]any{"egress": []string{"203.0.113.0/28", "2001:db8:4::1"}}, "If-Match", created.Header.Get("ETag"))
	want(t, set, http.StatusOK, "")
	if got := fmt.Sprint(set.json(t)["egress"]); got != "[203.0.113.0/28 2001:db8:4::1/128]" || set.Header.Get("ETag") == created.Header.Get("ETag") {
		t.Fatalf("after the PATCH: %s, ETag %q", got, set.Header.Get("ETag"))
	}
	upd := e.events(audit.EventBastionUpdated)
	if len(upd) != 1 || upd[0].ResourceID != edgeID || fmt.Sprint(upd[0].Details["fields"]) != "[egress]" ||
		fmt.Sprint(upd[0].Details["egressBefore"]) != "[]" || fmt.Sprint(upd[0].Details["egressAfter"]) != "[203.0.113.0/28 2001:db8:4::1/128]" {
		t.Fatalf("bastion.updated = %+v", upd)
	}
	waitFor(t, "the snapshot of edge's networks", 5*time.Second, func() bool { return len(snap.Egress(edgeID)) == 2 })

	tok, err := r.regs.CreateToken(context.Background(), systemCaller, "edge", bastionmain.TokenRequest{Via: "admin-cli"})
	if err != nil {
		t.Fatal(err)
	}
	h := forwardChain(t, r, snap)
	if got := forward(t, h, "198.51.100.20", tok.Secret); got != "198.51.100.20" {
		t.Errorf("edge's token from partners' network: the client is %s, want the address the request came from", got)
	}
	if got := forward(t, h, "203.0.113.5", tok.Secret); got != "192.0.2.1" {
		t.Errorf("edge's token from its own network: the client is %s, want the forwarded caller", got)
	}
}

// forwardChain is the default endpoint's chain as the composition root builds it for a Bastion's forwards (app.bastionStages): the
// recognition over the replica's real authenticator and the snapshot, and the re-derivation of app.bastionForwarded with the
// networks of the request's own registration. The handler answers the client address the chain resolved.
func forwardChain(t *testing.T, r *replica, snap *bastionmain.RegistrationSnapshot) http.Handler {
	t.Helper()
	resolver, err := httpserver.NewResolver(nil, baseURL, nil)
	if err != nil {
		t.Fatal(err)
	}
	router := httpserver.NewClientRouter()
	router.HandleFunc("GET /api/npm/{projectKey}/{repoKey}/{rest...}", func(w http.ResponseWriter, req *http.Request) {
		_, _ = w.Write([]byte(httpserver.InfoFrom(req.Context()).Client.String()))
	})
	return httpserver.Chain{
		Router: router, Resolver: resolver, Log: quiet,
		Bastion: bastionmain.Recognize(bastionmain.RecognizeOptions{
			Tokens: bastionmain.NewAuthenticator(r.tokens), Egress: snap.Egress,
			Source: func(req *http.Request) (string, string) {
				src := caller.SourceFrom(req.Context())
				return src.ClientAddr, src.UserAgent
			},
			Forwarded: func(req *http.Request) context.Context {
				if rec, _ := bastionmain.RecognitionFrom(req.Context()); rec.FromEgress {
					return httpserver.WithResolved(req.Context(), resolver.AlsoTrusting(snap.Egress(rec.BastionID)).Resolve(req))
				}
				return req.Context()
			},
			Problem: func(w http.ResponseWriter, req *http.Request, err error) { errs.Write(w, req, err, "", nil) },
		}),
	}.Handler()
}

// forward sends a Bastion's forward of a caller at 192.0.2.1 from peer and returns the client address the handler saw.
func forward(t *testing.T, h http.Handler, peer, bst string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/npm/it/npm-all/lodash", nil)
	req.RemoteAddr = peer + ":40000"
	req.Header.Set("X-Forwarded-For", "192.0.2.1")
	req.Header.Set(iface.HeaderAuthorization, "Bearer "+bst)
	req.Header.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("the forward from %s: %d %s", peer, w.Code, w.Body)
	}
	return w.Body.String()
}
