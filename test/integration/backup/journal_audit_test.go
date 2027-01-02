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
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/repository"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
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

// TestR_HA_054_TheRestoreItselfDoesNotMoveTheStartOfTheReplay: the upgrade that runs the replay migrates first, and the migration, the
// clean-up and an interrupted replay write audit events of their own into the restored database. None of them counts as its newest event,
// so a --restored-to that lies too late still skips no revocation. Integration: PostgreSQL and the stack's bucket, one token and one
// journal entry a case, about 5 s with its environment.
func TestR_HA_054_TheRestoreItselfDoesNotMoveTheStartOfTheReplay(t *testing.T) {
	e := newJEnv(t)
	ctx := context.Background()
	record := func(a audit.Actor) func() error {
		return func() error {
			return e.db.InTx(ctx, func(tx meta.Tx) error {
				return e.rec.RecordTx(ctx, tx, audit.Event{
					Type: audit.EventRestored, Outcome: audit.Success, Actor: a,
					Details: []byte(`{"source":"pitr","journal":"replayed","snapshotAt":"2026-10-28T12:00:00Z"}`),
				})
			})
		}
	}
	for i, c := range []struct {
		name  string
		actor audit.Actor
		write func() error
	}{
		{"the migration applies a declared role binding", authz.ConfigurationActor(), func() error {
			return e.stack.Declare(config.AuthzRoleBinding{Role: "auditor", Group: "auditors"})
		}},
		{"the migration follows the catalog", repository.CatalogActor(), record(repository.CatalogActor())},
		{"the migration brings the shipped anchors", sigstore.SystemActor(), record(sigstore.SystemActor())},
		{"the clean-up switches the download links off", audit.Actor{Kind: "system", Name: "post-restore"}, record(audit.Actor{Kind: "system", Name: "post-restore"})},
		{"an interrupted replay is resumed", audit.Actor{Kind: "system", Name: "restore"}, record(audit.Actor{Kind: "system", Name: "restore"})},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := e.at(t)
			id := e.revoked(fmt.Sprintf("alice-%d", i))
			if err := c.write(); err != nil {
				t.Fatal(err)
			}
			// The writer's events lie ten seconds after the revocation and the margin is five: the entry is read only when they do not count.
			// A revocation of its own keeps each case clear of what the stack's replica writes during the ones before it.
			if n := e.stack.Text(`WITH moved AS (UPDATE audit_event SET occurred_at = occurred_at + interval '10 seconds'
				WHERE actor_type = $1 AND actor_name = $2 RETURNING 1) SELECT count(*)::text FROM moved`, c.actor.Kind, c.actor.Name); n == "0" {
				t.Fatalf("setup: no audit event of %s:%s", c.actor.Kind, c.actor.Name)
			}
			var out stringsBuilder
			if _, err := e.replayer(e.store, nil).Replay(ctx, journal.ReplayOptions{RestoredTo: time.Now().Add(time.Hour), Margin: 5 * time.Second, Out: &out}); err != nil {
				t.Fatal(err)
			}
			if !e.revokedAt(id) {
				t.Errorf("the revocation was skipped:\n%s\nthe newest audit events: %s", out.String(), e.stack.Text(`SELECT string_agg(line, '; ') FROM (
					SELECT occurred_at::text || ' ' || action || ' ' || actor_type || ':' || COALESCE(actor_name, '') AS line
					  FROM audit_event ORDER BY occurred_at DESC LIMIT 8) newest`))
			}
		})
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
