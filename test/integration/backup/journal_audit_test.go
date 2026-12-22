//go:build integration

package backup

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/principal"
	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/blob/s3"
	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/journal"
)

func (e *jenv) declaredServices() (*authz.Service, *principal.Manager) {
	e.t.Helper()
	reg := prometheus.NewRegistry()
	caches, err := cache.NewRegistry(e.changes, reg)
	if err != nil {
		e.t.Fatal(err)
	}
	pm, err := principal.NewMetrics(reg)
	if err != nil {
		e.t.Fatal(err)
	}
	svc := authz.NewService(authz.ServiceOptions{
		DB: e.db, Changes: e.changes, Recorder: e.rec,
		Principals: principal.NewStore(principal.StoreOptions{DB: e.db, Cache: caches, Gate: principal.Gate{Bound: time.Second, Metrics: pm}, SafetyTTL: time.Second}),
	})
	return svc, principal.NewManager(principal.ManagerOptions{DB: e.db, Notifier: e.changes, Recorder: e.rec, BreakGlassName: "breakglass"})
}

// TestR_AUTHZ_031_AnUnorderedSettingSuspendsInsteadOfPanicking: a setting the replay has no order for cannot be proven
// narrowing and has no most restrictive value; the entry is suspended and names it, not skipped by a recovered panic (audit
// finding L1).
func TestR_AUTHZ_031_AnUnorderedSettingSuspendsInsteadOfPanicking(t *testing.T) {
	e := newJEnv(t)
	e.stack.Repository("npmjs", "remote", "npm", `{"remote":{"cacheFillAction":"read"}}`)
	repo := e.repoID("npmjs")
	entry := fmt.Sprintf(`{"repositoryId":%q,"before":{"weird":"b","cacheFillAction":"read"},"after":{"weird":"a","cacheFillAction":"read"}}`, repo)
	sum, out := e.replayEvents(ev{"authz.settings.changed", entry})
	e.want(out, journal.Suspended)
	if !strings.Contains(string(sum.Results[0].Detail), "weird") {
		t.Errorf("the output must name the unordered setting: %s", sum.Results[0].Detail)
	}
}

// TestR_HA_054_TheReplayStartsAtTheNewestAuditEventWhenTheRestorePointLiesLater: --restored-to later than the restored database
// must not skip the revocations in between (audit finding L2).
func TestR_HA_054_TheReplayStartsAtTheNewestAuditEventWhenTheRestorePointLiesLater(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	alice := e.stack.User("alice")
	id := e.tokenID(e.stack.Token(alice, scope.Default()))
	if _, err := e.tokens.Revoke(ctx, principal.Caller{Actor: audit.Actor{Kind: "admin-cli", Name: "test"}}, id, token.ReasonAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := e.shipper.Ship(ctx); err != nil {
		t.Fatal(err)
	}
	e.unrevoke(id)
	// The operator names a restore point an hour after everything the database holds.
	sum, out := e.replayAt(e.replayer(e.store, nil), time.Now().Add(time.Hour))
	if sum.Counts[journal.Applied] != 1 || !strings.Contains(out, "replaying from it") || !e.revokedAt(id) {
		t.Fatalf("replay = %v\n%s\nwant the revocation replayed from the newest audit event", sum.Counts, out)
	}
}

// TestR_HA_054_AForgedEntryIsNotAppliedAndTheEntryItReplacedIs: the holder of the runtime credential overwrites the entry of a revoked
// token and plants one that would revoke another. With object versions the replay finds the signed entry under the forged one and applies
// it, also below a delete marker; without them the forgery is still reported, as one with no signed entry under its key. Integration:
// PostgreSQL and the stack's versioned bucket, four objects of a few hundred bytes, about 5 s with its environment.
func TestR_HA_054_AForgedEntryIsNotAppliedAndTheEntryItReplacedIs(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	alice, bob := e.stack.User("alice"), e.stack.User("bob")
	revoked, other := e.tokenID(e.stack.Token(alice, scope.Default())), e.tokenID(e.stack.Token(bob, scope.Default()))
	restorePoint := time.Now().Add(-30 * time.Minute)
	e.stack.Exec(`INSERT INTO secret_key_canary (key_id, ciphertext) VALUES ('2026-10', 'canary') ON CONFLICT DO NOTHING`)
	if _, err := e.tokens.Revoke(ctx, principal.Caller{Actor: audit.Actor{Kind: "admin-cli", Name: "test"}}, revoked, token.ReasonAdmin); err != nil {
		t.Fatal(err)
	}
	rows, err := e.outbox.Claim(ctx, "", 10)
	if err != nil || len(rows) != 1 {
		t.Fatalf("Claim = %v, %v", rows, err)
	}
	if _, err := e.shipper.Ship(ctx); err != nil {
		t.Fatal(err)
	}
	// The key ring's status knows until when the key signed (R-ARCH-021, Q-HA-590).
	if n := e.stack.Text(`SELECT count(*)::text FROM secret_key_canary WHERE key_id = '2026-10' AND journal_signed_until = $1`, rows[0].At); n != "1" {
		t.Error("the shipper did not record the time of the newest entry the key signed")
	}

	genuine := journal.NewObject(rows[0])
	planted := journal.Object{ID: "0192f0c4-0000-4000-8000-0000000000bb", At: genuine.At}
	forge := func(o journal.Object, tokenID string) {
		body := fmt.Sprintf(`{"v":2,"id":%q,"at":%q,"event":"token.revoked","entry":{"tokenId":%q,"reason":"admin"}}`, o.ID, o.At.Format(time.RFC3339Nano), tokenID)
		if err := e.store.Put(ctx, journal.Key(e.prefix, o), []byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	forge(genuine, other)
	forge(planted, other)

	for _, c := range []struct {
		name          string
		store         journal.Store
		deleted       bool
		applied, lost int
	}{
		{"listed without versions", e.store, false, 0, 2},
		{"listed with versions", s3.NewJournalStore(e.client, true), false, 1, 1},
		{"deleted and listed with versions", s3.NewJournalStore(e.client, true), true, 1, 1},
	} {
		t.Run("R-HA-054 "+c.name, func(t *testing.T) {
			e := e.at(t)
			if c.deleted {
				for _, o := range []journal.Object{genuine, planted} {
					if err := e.client.Delete(ctx, journal.Key(e.prefix, o)); err != nil {
						t.Fatal(err)
					}
				}
			}
			e.unrevoke(revoked)
			sum, out := e.replayAt(e.replayer(c.store, e.rec), restorePoint)
			if sum.Counts[journal.Applied] != c.applied || e.revokedAt(revoked) != (c.applied == 1) {
				t.Errorf("applied %d, the token revoked %v; want %d applied", sum.Counts[journal.Applied], e.revokedAt(revoked), c.applied)
			}
			if e.revokedAt(other) {
				t.Error("a forged entry revoked a token")
			}
			if got := journal.Refusals(sum.Unreadable); len(got) != 1 || got[journal.RefusedUnsigned] != 2 {
				t.Errorf("refused = %v, want 2 unsigned", got)
			}
			if !strings.Contains(out, fmt.Sprintf("For %d no signed entry was found", c.lost)) {
				t.Errorf("the closing warning does not say that %d forgeries hide what they replaced:\n%s", c.lost, out)
			}
		})
	}
}

// TestR_HA_054_AnUnencodableRowIsQuarantinedInTheDatabase: an outbox row that is no journal entry leaves the queue, stays
// recorded in system_state and does not hold back the next revocation (audit finding L4).
func TestR_HA_054_AnUnencodableRowIsQuarantinedInTheDatabase(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	e.stack.Exec(`INSERT INTO revocation_outbox (id, at, event, entry) VALUES ('0192f0c4-0000-7000-8000-0000000000aa', now() - interval '1 minute', 'token.revoked', '[1]'::jsonb)`)
	alice := e.stack.User("alice")
	id := e.tokenID(e.stack.Token(alice, scope.Default()))
	if _, err := e.tokens.Revoke(ctx, principal.Caller{Actor: audit.Actor{Kind: "admin-cli", Name: "test"}}, id, token.ReasonAdmin); err != nil {
		t.Fatal(err)
	}
	var quarantined int
	sh := e.shipperWith(func(journal.OutboxRow, error) { quarantined++ })
	n, err := sh.Ship(ctx)
	if err != nil || n != 1 || quarantined != 1 {
		t.Fatalf("Ship = %d, %v, quarantined %d; want the good row shipped and the bad one set aside", n, err, quarantined)
	}
	if p := pending(t, e); p != 0 {
		t.Errorf("%d rows remain in the outbox", p)
	}
	if got := e.count(`SELECT jsonb_array_length(value)::text FROM system_state WHERE key = 'journal_quarantined'`); got != "1" {
		t.Errorf("journal_quarantined holds %s entries, want 1", got)
	}
}
