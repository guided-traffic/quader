//go:build integration

package signatures

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed: a refresh that takes an entry from the public Sigstore root or from npm's
// keys is journaled, one that only adds is not. Replayed over the documents in use it changes nothing; replayed over the older ones of a
// backup it puts the narrowed document out of use, in one transaction with the epoch, the narrowing of the anchors that read it and a
// queued refresh, and a second pass changes nothing. The scopes then hold no public root, or no anchor npmjs. The next refresh that
// succeeds brings it back, also one that stores nothing newer, and so does the migration to a release that ships the journaled version or
// a later one, not one that ships an earlier one (R-SIG-017, R-SIG-041, Q-SIG-8430). Integration in process, about a second, the
// release's two documents.
func TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed(t *testing.T) {
	e := newEpochEnv(t, 0)
	ctx := context.Background()
	rec, err := audit.New(audit.Options{DB: e.db, Replica: "sigepoch"})
	if err != nil {
		t.Fatal(err)
	}
	s := sigstore.New(sigstore.Options{Runner: e.db, Audit: rec})
	rel := shipped.Release()
	migrate := func(snap shipped.Snapshot) {
		t.Helper()
		if err := e.db.InTx(ctx, func(tx meta.Tx) error {
			if err := s.ApplyShipped(ctx, tx, shipped.Anchors()); err != nil {
				return err
			}
			return s.ApplyRelease(ctx, tx, snap)
		}); err != nil {
			t.Fatal(err)
		}
	}
	refresh := func(r shipped.Refreshed, want bool) {
		t.Helper()
		if stored, err := s.StoreTrustRoot(ctx, r); err != nil || stored != want {
			t.Fatalf("the refresh at version %d: stored %v, %v", r.TUFVersion, stored, err)
		}
	}
	entries := func() []journal.Object {
		t.Helper()
		var out []journal.Object
		if err := json.Unmarshal([]byte(e.st.Text(`SELECT COALESCE(jsonb_agg(jsonb_build_object('id', id, 'at', at, 'event', event, 'entry', entry) ORDER BY at, id), '[]')
			FROM revocation_outbox WHERE event = 'signature.trust_root.updated'`)), &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	// replay applies an entry as `quader backup restore` does, and answers each line's subject and outcome.
	replay := func(o journal.Object) string {
		t.Helper()
		h, ok := journal.HandlerFor(o.Event)
		if !ok {
			t.Fatalf("no replay handler for %s", o.Event)
		}
		var res journal.Result
		if err := e.db.InTx(ctx, func(tx meta.Tx) (err error) {
			res, err = h.Apply(ctx, tx, journal.Env{Now: time.Now()}, o)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, r := range res.Flat() {
			out += fmt.Sprintf("%s: %s\n", r.Subject, r.Outcome)
		}
		return out
	}
	// inUse is what the scopes hold: the public root's bytes against want, and whether the anchor npmjs is among the anchors.
	inUse := func(root []byte, npm bool) {
		t.Helper()
		m, err := s.TrustMaterial(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(m.PublicRoot, root) {
			t.Errorf("the public root in use is %d bytes, want %d", len(m.PublicRoot), len(root))
		}
		has := false
		for _, a := range m.Anchors {
			has = has || (a.Anchor.Scope == anchors.ScopeShipped && a.Anchor.Key == shipped.KeyNPMJS && a.Anchor.Parsed != nil)
		}
		if has != npm {
			t.Errorf("the anchor npmjs is in use: %v, want %v", has, npm)
		}
	}
	state := func() string {
		return e.st.Text(`SELECT 'epoch ' || st.anchor_epoch || ', narrowed ' || (SELECT string_agg(a.key, ',' ORDER BY a.key) FILTER (WHERE a.narrowed_epoch = st.anchor_epoch) IS NOT NULL)
			|| ', jobs ' || (SELECT count(*) FROM job WHERE kind = 'signature-trust-root' AND state = 'queued')
			FROM signature_settings st CROSS JOIN LATERAL (SELECT * FROM signature_anchors) a GROUP BY st.anchor_epoch`)
	}
	restore := func() {
		e.st.Exec(`DELETE FROM signature_trust_roots`)
		e.st.Exec(`INSERT INTO signature_trust_roots SELECT * FROM backup_roots`)
	}

	migrate(rel)
	refresh(refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1), true)
	if got := entries(); len(got) != 0 {
		t.Fatalf("a refresh that takes nothing away is journaled: %s", got[0].Entry)
	}
	e.st.Exec(`CREATE TABLE backup_roots AS SELECT * FROM signature_trust_roots`)

	noLog, noKey := dropFirst(t, rel.TrustedRoot, "tlogs"), dropFirst(t, rel.NPMKeys, "keys")
	refresh(refreshOf(noLog, rel.NPMKeys, rel.TUFVersion+2), true)
	refresh(refreshOf(noLog, noKey, rel.TUFVersion+3), true)
	if got, want := e.st.Text(`SELECT string_agg(COALESCE(details->>'narrowed', '-'), ' ' ORDER BY occurred_at, id) FROM audit_event WHERE action = 'signature.trust_root.updated'`),
		`- ["trusted_root.json"] ["registry.npmjs.org/keys.json"]`; got != want {
		t.Errorf("the events name as narrowed %s, want %s", got, want)
	}
	journaled := entries()
	if len(journaled) != 2 {
		t.Fatalf("%d refreshes journaled, want the two that took something away", len(journaled))
	}
	before := state()
	for _, o := range journaled {
		if got := replay(o); bytes.Contains([]byte(got), []byte("suspended")) || state() != before {
			t.Fatalf("over the documents in use: %s%s, was %s", got, state(), before)
		}
	}
	inUse(noLog, true)

	restore()
	if got, want := replay(journaled[0]), "public Sigstore root: suspended\n"; got != want {
		t.Fatalf("the first entry over the backup's documents: %q, want %q", got, want)
	}
	inUse(nil, true)
	if got, want := replay(journaled[1]), "npm registry signing keys: suspended\n"; got != want {
		t.Fatalf("the second entry: %q, want %q", got, want)
	}
	inUse(nil, false)
	held := state()
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'signature-trust-root' AND state = 'queued'`); n != 1 {
		t.Errorf("%d refreshes queued, want one", n)
	}
	if got := e.st.Text(`SELECT string_agg(key, ',' ORDER BY key) FROM signature_anchors WHERE narrowed_epoch > $1`,
		e.st.Number(`SELECT anchor_epoch FROM signature_settings`)-2); got != "npmjs,sigstore-public" {
		t.Errorf("narrowed by the replay: %q", got)
	}
	set, err := s.Settings(ctx)
	if err != nil || set.TrustRoot.RootHeldFor != rel.TUFVersion+2 || set.TrustRoot.NPMKeysHeldFor != rel.TUFVersion+3 {
		t.Errorf("the settings say held for %d and %d, %v", set.TrustRoot.RootHeldFor, set.TrustRoot.NPMKeysHeldFor, err)
	}
	for _, o := range journaled {
		replay(o)
	}
	if got := state(); got != held {
		t.Fatalf("a second pass: %s, was %s", got, held)
	}

	epoch := func() int64 { return e.st.Number(`SELECT anchor_epoch FROM signature_settings`) }
	at := epoch()
	refresh(refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1), false)
	inUse(rel.TrustedRoot, true)
	if epoch() != at+1 {
		t.Errorf("the refresh that ended the hold moved the epoch from %d to %d", at, epoch())
	}
	refresh(refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1), false)
	if epoch() != at+1 {
		t.Errorf("a refresh without a hold moved the epoch from %d to %d", at+1, epoch())
	}

	replay(journaled[0])
	replay(journaled[1])
	next := rel
	next.TrustedRoot, next.NPMKeys, next.TUFVersion = noLog, rel.NPMKeys, rel.TUFVersion+2
	migrate(rel)
	inUse(nil, false)
	migrate(next)
	inUse(noLog, false)
	next.NPMKeys, next.TUFVersion = noKey, rel.TUFVersion+3
	at = epoch()
	migrate(next)
	inUse(noLog, true)
	if epoch() != at+1 {
		t.Errorf("the migration that ended the hold moved the epoch from %d to %d", at, epoch())
	}
	if codes := e.bad.list(); len(codes) > 0 {
		t.Errorf("statements failed: %v", codes)
	}
}
