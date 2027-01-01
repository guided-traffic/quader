//go:build integration

package signatures

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/job"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	"github.com/guided-traffic/quader/internal/signatures/shipped/tuftest"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store"
)

// rootsEnv drives the public root's refreshes, its backup, the replay of their entries and the migrations over one database.
type rootsEnv struct {
	*epochEnv
}

func newRootsEnv(t *testing.T) rootsEnv {
	t.Helper()
	return rootsEnv{newEpochEnv(t, 0)}
}

// migrate is what quader migrate does with a release's anchors and snapshot.
func (e rootsEnv) migrate(snap shipped.Snapshot) {
	e.t.Helper()
	ctx := context.Background()
	if err := e.db.InTx(ctx, func(tx meta.Tx) error {
		if err := e.s.ApplyShipped(ctx, tx, shipped.Anchors()); err != nil {
			return err
		}
		return e.s.ApplyRelease(ctx, tx, snap)
	}); err != nil {
		e.t.Fatal(err)
	}
}

func (e rootsEnv) refresh(r shipped.Refreshed, want bool) {
	e.t.Helper()
	if stored, err := e.s.StoreTrustRoot(context.Background(), r); err != nil || stored != want {
		e.t.Fatalf("the refresh at version %d: stored %v, %v", r.TUFVersion, stored, err)
	}
}

// refused is a refresh that has not reached what the root is held for, the version floor: it changes nothing, the recorded success included.
func (e rootsEnv) refused(r shipped.Refreshed, floor int64) {
	e.t.Helper()
	row := func() string {
		return e.st.Text(`SELECT concat_ws(' ', anchor_epoch, trust_root_checked_at, trusted_root_held_for, npm_keys_held_for, roots_held_at, roots_let_go_at) || ', ' ||
			(SELECT string_agg(name || ' ' || tuf_version_number, ', ' ORDER BY name) FROM signature_trust_roots) FROM signature_settings`)
	}
	before := row()
	stored, err := e.s.StoreTrustRoot(context.Background(), r)
	var back *shipped.RollbackError
	if stored || !errors.As(err, &back) || !back.Held || back.Got != r.TUFVersion || back.Floor != floor {
		e.t.Fatalf("a refresh at version %d while the root is held for %d: stored %v, %v", r.TUFVersion, floor, stored, err)
	}
	if got := row(); got != before {
		e.t.Errorf("the refused refresh left %s, was %s", got, before)
	}
}

// entries are the journaled refreshes in their order.
func (e rootsEnv) entries() []journal.Object {
	e.t.Helper()
	var out []journal.Object
	if err := json.Unmarshal([]byte(e.st.Text(`SELECT COALESCE(jsonb_agg(jsonb_build_object('id', id, 'at', at, 'event', event, 'entry', entry) ORDER BY at, id), '[]')
		FROM revocation_outbox WHERE event = 'signature.trust_root.updated'`)), &out); err != nil {
		e.t.Fatal(err)
	}
	return out
}

// replay applies an entry as `quader backup restore` does, and answers each line's subject and outcome.
func (e rootsEnv) replay(o journal.Object) string {
	e.t.Helper()
	h, ok := journal.HandlerFor(o.Event)
	if !ok {
		e.t.Fatalf("no replay handler for %s", o.Event)
	}
	ctx := context.Background()
	var res journal.Result
	if err := e.db.InTx(ctx, func(tx meta.Tx) (err error) {
		res, err = h.Apply(ctx, tx, journal.Env{Now: time.Now()}, o)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	out := ""
	for _, r := range res.Flat() {
		out += fmt.Sprintf("%s: %s\n", r.Subject, r.Outcome)
	}
	return out
}

// inUse compares what the scopes hold: the public root's bytes with root, and whether the anchor npmjs is among the anchors with npm.
func (e rootsEnv) inUse(root []byte, npm bool) {
	e.t.Helper()
	m, err := e.s.TrustMaterial(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	if !bytes.Equal(m.PublicRoot, root) {
		e.t.Errorf("the public root in use is %d bytes, want %d", len(m.PublicRoot), len(root))
	}
	has := false
	for _, a := range m.Anchors {
		has = has || (a.Anchor.Scope == anchors.ScopeShipped && a.Anchor.Key == shipped.KeyNPMJS && a.Anchor.Parsed != nil)
	}
	if has != npm {
		e.t.Errorf("the anchor npmjs is in use: %v, want %v", has, npm)
	}
}

func (e rootsEnv) state() string {
	return e.st.Text(`SELECT 'epoch ' || st.anchor_epoch || ', narrowed ' || (SELECT string_agg(a.key, ',' ORDER BY a.key) FILTER (WHERE a.narrowed_epoch = st.anchor_epoch) IS NOT NULL)
		|| ', jobs ' || (SELECT count(*) FROM job WHERE kind = 'signature-trust-root' AND state = 'queued')
		FROM signature_settings st CROSS JOIN LATERAL (SELECT * FROM signature_anchors) a GROUP BY st.anchor_epoch`)
}

func (e rootsEnv) epoch() int64 { return e.st.Number(`SELECT anchor_epoch FROM signature_settings`) }

// hold is the stored hold: the two versions, and whether a let-go is remembered.
func (e rootsEnv) hold() string {
	return e.st.Text(`SELECT trusted_root_held_for || ' ' || npm_keys_held_for || ' ' || (roots_let_go_at IS NOT NULL) FROM signature_settings`)
}

// heldAt compares the stored time of the hold with that of the entry it is for, nil for no hold.
func (e rootsEnv) heldAt(o *journal.Object) {
	e.t.Helper()
	want := "none"
	if o != nil {
		want = o.At.UTC().Format("2006-01-02 15:04:05.000000")
	}
	if got := e.st.Text(`SELECT COALESCE(to_char(roots_held_at AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.US'), 'none') FROM signature_settings`); got != want {
		e.t.Errorf("the documents are held for the refresh of %s, want %s", got, want)
	}
}

// asksAgain runs the job signature-verify over a held root without a queued refresh: it asks for one where the later of the last success and
// the last failure is older than an hour, and for no second one while that waits (R-SIG-017, Q-SIG-109510).
func (e rootsEnv) asksAgain() {
	e.t.Helper()
	ctx := context.Background()
	j, err := job.New(job.Options{
		DB: e.db, Store: e.s, Concurrency: 1, TrustRoot: job.TrustRootOptions{Refresh: true},
		EnqueueTrust: func(context.Context, meta.Tx) error { return nil }, EnqueueTrustRoot: sigstore.WakeTrustRoot,
	})
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.s.TrustRootFailed(ctx, "refresh_failed", "the source does not answer"); err != nil {
		e.t.Fatal(err)
	}
	e.st.Exec(`DELETE FROM job WHERE kind = 'signature-trust-root'`)
	for _, c := range []struct {
		name, checked, failed string
		want                  int64
	}{
		{"a success of two hours ago, a failure of now", "2 hours", "0 hours", 0},
		{"a success of now, a failure of two hours ago", "0 hours", "2 hours", 0},
		{"both two hours ago", "2 hours", "2 hours", 1},
		{"both two hours ago, a refresh queued", "2 hours", "2 hours", 1},
	} {
		e.st.Exec(`UPDATE signature_settings SET trust_root_checked_at = now() - $1::interval, trust_root_error_at = now() - $2::interval`, c.checked, c.failed)
		if err := j.RunVerify(ctx, &result{}); err != nil {
			e.t.Fatal(err)
		}
		if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'signature-trust-root'`); n != c.want {
			e.t.Errorf("%s: %d refreshes queued, want %d", c.name, n, c.want)
		}
	}
}

// backup keeps the stored documents, and restore brings them back.
func (e rootsEnv) backup() {
	e.st.Exec(`CREATE TABLE backup_roots AS SELECT * FROM signature_trust_roots`)
}

func (e rootsEnv) restore() {
	e.st.Exec(`DELETE FROM signature_trust_roots`)
	e.st.Exec(`INSERT INTO signature_trust_roots SELECT * FROM backup_roots`)
}

// TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed: a refresh that takes an entry from the public Sigstore root or from npm's
// keys is journaled, one that only adds is not. Replayed over the documents in use it changes nothing; replayed over the older ones of a
// backup it puts the narrowed document out of use, in one transaction with the epoch, the narrowing of the anchors that read it and a
// queued refresh, and a second pass changes nothing. The scopes then hold no public root, or no anchor npmjs. A refresh below the higher of
// the two versions held for is refused and changes nothing; one that reaches it brings both back. So does the migration to a release that
// ships the journaled version or a later one, document by document, not one that ships an earlier one, unless it was built after the refresh
// held for, whose time stands with the hold and goes with it; while it is held, the job signature-verify asks for a refresh (R-SIG-017, R-SIG-041,
// Q-SIG-8430, Q-SIG-45710, Q-SIG-55600). Integration in process, about a second, the release's two documents.
func TestR_SIG_041_ARestoreHoldsAPublicRootThatARefreshNarrowed(t *testing.T) {
	e, rel := newRootsEnv(t), shipped.Release()

	e.migrate(rel)
	e.refresh(refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1), true)
	if got := e.entries(); len(got) != 0 {
		t.Fatalf("a refresh that takes nothing away is journaled: %s", got[0].Entry)
	}
	e.backup()

	noLog, noKey := dropFirst(t, rel.TrustedRoot, "tlogs"), dropFirst(t, rel.NPMKeys, "keys")
	e.refresh(refreshOf(noLog, rel.NPMKeys, rel.TUFVersion+2), true)
	e.refresh(refreshOf(noLog, noKey, rel.TUFVersion+3), true)
	if got, want := e.st.Text(`SELECT string_agg(COALESCE(details->>'narrowed', '-'), ' ' ORDER BY occurred_at, id) FROM audit_event WHERE action = 'signature.trust_root.updated'`),
		`- ["trusted_root.json"] ["registry.npmjs.org/keys.json"]`; got != want {
		t.Errorf("the events name as narrowed %s, want %s", got, want)
	}
	journaled := e.entries()
	if len(journaled) != 2 {
		t.Fatalf("%d refreshes journaled, want the two that took something away", len(journaled))
	}
	before := e.state()
	for _, o := range journaled {
		if got := e.replay(o); bytes.Contains([]byte(got), []byte("suspended")) || e.state() != before {
			t.Fatalf("over the documents in use: %s%s, was %s", got, e.state(), before)
		}
	}
	e.inUse(noLog, true)

	e.restore()
	if got, want := e.replay(journaled[0]), "public Sigstore root: suspended\n"; got != want {
		t.Fatalf("the first entry over the backup's documents: %q, want %q", got, want)
	}
	e.inUse(nil, true)
	if got, want := e.replay(journaled[1]), "npm registry signing keys: suspended\n"; got != want {
		t.Fatalf("the second entry: %q, want %q", got, want)
	}
	e.inUse(nil, false)
	held := e.state()
	if n := e.st.Number(`SELECT count(*) FROM job WHERE kind = 'signature-trust-root' AND state = 'queued'`); n != 1 {
		t.Errorf("%d refreshes queued, want one", n)
	}
	if got := e.st.Text(`SELECT string_agg(key, ',' ORDER BY key) FROM signature_anchors WHERE narrowed_epoch > $1`,
		e.st.Number(`SELECT anchor_epoch FROM signature_settings`)-2); got != "npmjs,sigstore-public" {
		t.Errorf("narrowed by the replay: %q", got)
	}
	set, err := e.s.Settings(context.Background())
	if err != nil || set.TrustRoot.RootHeldFor != rel.TUFVersion+2 || set.TrustRoot.NPMKeysHeldFor != rel.TUFVersion+3 {
		t.Errorf("the settings say held for %d and %d, %v", set.TrustRoot.RootHeldFor, set.TrustRoot.NPMKeysHeldFor, err)
	}
	for _, o := range journaled {
		e.replay(o)
	}
	if got := e.state(); got != held {
		t.Fatalf("a second pass: %s, was %s", got, held)
	}
	e.heldAt(&journaled[1])
	e.asksAgain()

	at := e.epoch()
	e.refused(refreshOf(rel.TrustedRoot, rel.NPMKeys, rel.TUFVersion+1), rel.TUFVersion+3)
	e.refused(refreshOf(noLog, rel.NPMKeys, rel.TUFVersion+2), rel.TUFVersion+3)
	e.inUse(nil, false)
	e.refresh(refreshOf(noLog, noKey, rel.TUFVersion+3), true)
	e.inUse(noLog, true)
	e.heldAt(nil)
	if e.epoch() != at+1 {
		t.Errorf("the refresh that ended the hold moved the epoch from %d to %d", at, e.epoch())
	}
	e.refresh(refreshOf(noLog, noKey, rel.TUFVersion+3), false)
	if e.epoch() != at+1 {
		t.Errorf("a refresh without a hold moved the epoch from %d to %d", at+1, e.epoch())
	}

	e.restore()
	e.replay(journaled[0])
	e.replay(journaled[1])
	next := rel
	next.TrustedRoot, next.NPMKeys, next.TUFVersion = noLog, rel.NPMKeys, rel.TUFVersion+2
	e.migrate(rel)
	e.inUse(nil, false)
	e.migrate(next)
	e.inUse(noLog, false)
	next.NPMKeys, next.TUFVersion = noKey, rel.TUFVersion+3
	at = e.epoch()
	e.migrate(next)
	e.inUse(noLog, true)
	if e.epoch() != at+1 {
		t.Errorf("the migration that ended the hold moved the epoch from %d to %d", at, e.epoch())
	}
	e.heldAt(nil)

	e.restore()
	e.replay(journaled[0])
	e.heldAt(&journaled[0])
	// Built after the refresh, below its version; without stored targets, the release's are the ones in use.
	next.TUFVersion, next.BuiltAt = rel.TUFVersion+1, journaled[0].At.Add(time.Second)
	e.st.Exec(`DELETE FROM signature_trust_roots WHERE name IN ('trusted_root.json', 'registry.npmjs.org/keys.json')`)
	e.migrate(next)
	e.inUse(noLog, true)
	e.heldAt(nil)
	if codes := e.bad.list(); len(codes) > 0 {
		t.Errorf("statements failed: %v", codes)
	}
}

// TestR_SIG_041_ARestoreHoldsAPublicRootThatAnUpgradeNarrowed: the entry of an upgrade whose release lost a log holds the restored root, with
// the time of that release's snapshot and not of the upgrade, until that release is installed again; replayed where the release itself is in
// use it is in effect (Q-SIG-109500). Integration in process, under a second, the release's two documents.
func TestR_SIG_041_ARestoreHoldsAPublicRootThatAnUpgradeNarrowed(t *testing.T) {
	e, rel := newRootsEnv(t), shipped.Release()
	noLog := dropFirst(t, rel.TrustedRoot, "tlogs")
	before, next := rel, rel
	before.TrustedRoot, before.TUFVersion, before.BuiltAt = tuftest.TrustedRoot(t, "gone with this release"), rel.TUFVersion-1, rel.BuiltAt.AddDate(0, 0, -1)
	next.TrustedRoot, next.TUFVersion, next.BuiltAt = noLog, rel.TUFVersion+1, rel.BuiltAt.AddDate(0, 0, 1)

	e.migrate(before)
	e.migrate(rel)
	e.backup()
	e.migrate(next)
	journaled := e.entries()
	if len(journaled) != 2 {
		t.Fatalf("%d upgrades journaled, want the two that took something away", len(journaled))
	}
	now := e.state()
	for _, o := range journaled {
		if got, want := e.replay(o), "public Sigstore root: already in effect\n"; got != want || e.state() != now {
			t.Errorf("over the documents in use: %q, %s; want %q, %s", got, e.state(), want, now)
		}
	}

	e.restore()
	// The first entry is that of the release this process runs, which is the one in use.
	if got, want := e.replay(journaled[0])+e.replay(journaled[1]), "public Sigstore root: already in effect\npublic Sigstore root: suspended\n"; got != want {
		t.Fatalf("over the backup's documents: %q, want %q", got, want)
	}
	e.inUse(nil, true)
	e.heldAt(&journal.Object{At: next.BuiltAt.Add(-time.Microsecond)})
	e.migrate(rel)
	e.inUse(nil, true)
	e.migrate(next)
	e.inUse(noLog, true)
	e.heldAt(nil)
	if codes := e.bad.list(); len(codes) > 0 {
		t.Errorf("statements failed: %v", codes)
	}
}

// TestR_SIG_041_AHoldAfterAChangeOfTheSnapshotsKeys: a hold for a refresh that let the kept snapshot go ends with a refresh that lets the
// restored one go too and reaches the version, not with one that still serves the metadata of before, whatever its number. A release
// that lets the restored snapshot go leaves the held version and clears the let-go, so that a refresh that reaches the version ends the
// hold; so it is where the replay runs after such a release, whose root is as new as the entry's (R-SIG-041, Q-SIG-45710, Q-SIG-45720).
// Integration in process, about a second, an update repository in memory with documents of a few KB.
func TestR_SIG_041_AHoldAfterAChangeOfTheSnapshotsKeys(t *testing.T) {
	e, rel, floor := newRootsEnv(t), shipped.Release(), shipped.ReleaseVersions()
	noLog := dropFirst(t, rel.TrustedRoot, "tlogs")
	targets := func(root []byte) map[string][]byte {
		return map[string][]byte{shipped.TargetTrustedRoot: root, shipped.TargetNPMKeys: rel.NPMKeys}
	}
	repo := tuftest.New(t, targets(rel.TrustedRoot))
	repo.Delegate()
	start := repo.Root()
	fetch := func(root []byte, snapshot int64) shipped.Refreshed {
		t.Helper()
		repo.PublishAt(targets(root), tuftest.Versions{Snapshot: floor.Snapshot + snapshot, Targets: floor.Targets + 1, NPMRole: floor.NPMRole + 1})
		r, err := shipped.Refresh(context.Background(), shipped.RefreshOptions{URL: repo.URL, Client: repo.Client(), Root: start})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	version := floor.Snapshot + 5
	held, free := fmt.Sprintf("%d 0 true", version), "0 0 false"
	wantHold := func(after, want string) {
		t.Helper()
		if got := e.hold(); got != want {
			t.Fatalf("after %s the hold is %s, want %s", after, got, want)
		}
	}

	before := fetch(rel.TrustedRoot, 900)
	e.migrate(rel)
	e.st.Exec(`DELETE FROM signature_trust_roots`) // the update repository of the test has a root of its own
	e.refresh(before, true)
	e.backup()
	repo.RotateOnlineKey()
	after := fetch(noLog, 5)
	e.refresh(after, true)
	journaled := e.entries()
	if len(journaled) != 1 {
		t.Fatalf("%d refreshes journaled, want one", len(journaled))
	}
	// The entry of a refresh under a root newer than every one the restored installation and its release know.
	var entry sigstore.TrustRootEntry
	if err := json.Unmarshal(journaled[0].Entry, &entry); err != nil || entry.RootVersion != after.Root.Version {
		t.Fatalf("the entry names the root %d, want %d, %v", entry.RootVersion, after.Root.Version, err)
	}
	entry.RootVersion = rel.Metadata.Root.Version + 1
	unknown := journaled[0]
	var err error
	if unknown.Entry, err = json.Marshal(entry); err != nil {
		t.Fatal(err)
	}
	restored := func() {
		t.Helper()
		e.restore()
		if got, want := e.replay(unknown), "public Sigstore root: suspended\n"; got != want {
			t.Fatalf("the replay: %q, want %q", got, want)
		}
		wantHold("the replay", held)
	}

	restored()
	e.refused(before, version)
	e.refused(fetch(noLog, 4), version)
	e.refresh(after, true)
	wantHold("the refresh that let the restored snapshot go", free)

	// The release's own root is the newest known here, and no snapshot of the test's repository verifies under it.
	restored()
	e.migrate(rel)
	wantHold("a release that let the restored snapshot go", fmt.Sprintf("%d 0 false", version))
	e.refused(refreshOf(rel.TrustedRoot, rel.NPMKeys, version-1), version)
	e.refresh(refreshOf(noLog, rel.NPMKeys, version), true)
	wantHold("the refresh that reached the version", free)

	e.restore()
	e.migrate(rel)
	e.replay(journaled[0])
	wantHold("the replay over the release's documents", fmt.Sprintf("%d 0 false", version))
	e.refused(refreshOf(rel.TrustedRoot, rel.NPMKeys, version-1), version)
	e.refresh(refreshOf(noLog, rel.NPMKeys, version), true)
	wantHold("the refresh that reached the version", free)
	e.inUse(noLog, true)
}

// TestR_SIG_041_AReplayAfterRefreshesThatPassedAChangeOfKeys: a refresh that let the kept snapshot go is replayed over a database whose own
// refreshes have passed the same change of keys: one that reached the entry's version is left as it is, one below it is held for the
// version, and the next refresh that reaches it ends the hold (R-SIG-041, Q-SIG-45720). Integration in process, about a second, an update
// repository in memory with documents of a few KB, whose root is newer than the release's.
func TestR_SIG_041_AReplayAfterRefreshesThatPassedAChangeOfKeys(t *testing.T) {
	e, rel, floor := newRootsEnv(t), shipped.Release(), shipped.ReleaseVersions()
	noLog, added := dropFirst(t, rel.TrustedRoot, "tlogs"), tuftest.TrustedRoot(t, "added later")
	targets := func(root []byte) map[string][]byte {
		return map[string][]byte{shipped.TargetTrustedRoot: root, shipped.TargetNPMKeys: rel.NPMKeys}
	}
	repo := tuftest.New(t, targets(rel.TrustedRoot))
	repo.Delegate()
	start := repo.Root()
	for range rel.Metadata.Root.Version {
		start = repo.RotateOnlineKey()
	}
	fetch := func(root []byte, snapshot int64) shipped.Refreshed {
		t.Helper()
		repo.PublishAt(targets(root), tuftest.Versions{Snapshot: snapshot, Targets: 1, NPMRole: 1})
		r, err := shipped.Refresh(context.Background(), shipped.RefreshOptions{URL: repo.URL, Client: repo.Client(), Root: start})
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	e.migrate(rel)
	e.refresh(fetch(rel.TrustedRoot, floor.Snapshot+900), true)
	e.backup()
	repo.RotateOnlineKey()
	e.refresh(fetch(noLog, 5), true)
	journaled := e.entries()
	if len(journaled) != 2 {
		t.Fatalf("%d refreshes journaled, want the first, which let the release's snapshot go, and the second", len(journaled))
	}
	entry := journaled[1]

	e.restore()
	e.refresh(fetch(added, 6), true)
	before := e.state()
	if got, want := e.replay(entry), "public Sigstore root: already in effect\n"; got != want || e.hold() != "0 0 false" || e.state() != before {
		t.Fatalf("the replay over a later state: %q, the hold %s, %s, was %s", got, e.hold(), e.state(), before)
	}
	e.inUse(added, true)

	e.restore()
	e.refresh(fetch(rel.TrustedRoot, 4), true)
	if got, want := e.replay(entry), "public Sigstore root: suspended\n"; got != want || e.hold() != "5 0 false" {
		t.Fatalf("the replay over a state between the change of keys and the entry: %q, the hold %s", got, e.hold())
	}
	e.refresh(fetch(noLog, 5), true)
	if e.hold() != "0 0 false" {
		t.Fatalf("the refresh that reached the version left the hold %s", e.hold())
	}
	e.inUse(noLog, true)
}
