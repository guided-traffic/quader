//go:build integration

package backup

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
	sigstore "github.com/guided-traffic/quader/internal/signatures/store" // the replay handlers of the signatures
)

// sigEntry is a journal entry of the signatures in the producers' shape.
func sigEntry(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// publicKeyEntry is a new public key as an anchor's material holds it.
func publicKeyEntry(t *testing.T) anchors.PublicKeyEntry {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(k.Public())
	if err != nil {
		t.Fatal(err)
	}
	return anchors.PublicKeyEntry{PEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))}
}

// TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore: a database restored to a point before an anchor was removed, another one lost a
// key, a signer was blocked, project anchors were switched off and a release of a repository's gate was withdrawn gets all five again from
// the revocation journal; the public Sigstore root that a refresh narrowed since is out of use, and the refresh is queued; a refresh
// that only let a kept version go is in effect with a note (Q-SIG-8430). The anchor epoch rises so that the trust job recomputes, and the narrowed anchor and the block carry the epoch of
// their write, by which the gate leaves older trust rows out (R-SIG-066). A second replay changes nothing, and the replay writes no audit
// event (R-SIG-041, R-SIG-076, Q-SIG-42, R-HA-054). Integration, about 2 s, rows and two public keys.
func TestR_SIG_041_WhatNarrowedTrustIsReplayedIntoARestore(t *testing.T) {
	tw := newTwin(t)
	db := tw.open(tw.src)
	db.exec(`UPDATE signature_settings SET project_anchors = true`)
	id := db.number(`INSERT INTO signature_anchors (scope, key, title, kind, material)
		VALUES ('installation', 'release-key', 'Release key', 'openpgp', '{"openpgp":{"keys":"x"}}'::jsonb) RETURNING id`)
	kept, removed := publicKeyEntry(t), publicKeyEntry(t)
	material := func(ks ...anchors.PublicKeyEntry) string {
		return string(sigEntry(t, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: ks}}))
	}
	build := db.number(`INSERT INTO signature_anchors (scope, key, title, kind, material)
		VALUES ('installation', 'build-keys', 'Build keys', 'public-key', $1::jsonb) RETURNING id`, material(kept, removed))
	db.exec("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'web', 'web')")
	repo := db.number(`INSERT INTO repositories (key, class, format, config, project_id)
		SELECT 'files-internal', 'local', 'generic', '{}'::jsonb, id FROM project WHERE key = 'web' RETURNING id`)
	db.exec(`INSERT INTO signature_releases (repo_id, subject_sha256, reason, refused_reason) VALUES ($1, decode(repeat('cd', 32), 'hex'), 'urgent', 'missing')`, repo)
	epoch := db.number(`SELECT anchor_epoch FROM signature_settings`)
	eventsBefore := db.number(`SELECT count(*) FROM audit_event`)

	store := newMemStore()
	ids := map[string]string{
		"removed": handWritten(t, store, audit.EventSignatureAnchorRemoved, sigEntry(t, sigstore.AnchorRemovedEntry{ID: id, Scope: "installation", Key: "release-key"})),
		"narrowed": handWritten(t, store, audit.EventSignatureAnchorUpdated, sigEntry(t, sigstore.AnchorUpdatedEntry{
			ID: build, Scope: anchors.ScopeInstallation, Key: "build-keys", Kind: anchors.KindPublicKey,
			After: sigstore.AnchorState{Enabled: true, Material: json.RawMessage(material(kept))},
		})),
		"blocked": handWritten(t, store, audit.EventSignatureSignerBlocked, sigEntry(t, sigstore.BlockEntry{
			Kind: "fingerprint", Value: "C1F3B6A07D4E", Reason: "the key left the build machine",
		})),
		"off": handWritten(t, store, audit.EventSignatureSettingsChanged, sigEntry(t, sigstore.SettingsEntry{ProjectAnchors: false})),
		"withdrawn": handWritten(t, store, audit.EventSignatureReleaseWithdrawn, sigEntry(t, sigstore.ReleaseWithdrawnEntry{
			RepoID: repo, Repository: "web/files-internal", SHA256: strings.Repeat("cd", 32),
		})),
	}
	newest := shipped.Release().TUFVersion + 1
	refreshed := handWritten(t, store, audit.EventSignatureTrustRootUpdated, sigEntry(t, sigstore.TrustRootEntry{
		TUFVersion: newest, TrustedRoot: sigstore.TrustRootFile{Narrowed: true, SHA256: strings.Repeat("ab", 32)},
	}))
	letGo := handWritten(t, store, audit.EventSignatureTrustRootUpdated, sigEntry(t, sigstore.TrustRootEntry{TUFVersion: newest, LetGo: true}))
	sum, printed := db.replay(store, time.Now().Add(-time.Minute), nil)
	outcome, note := map[string]journal.Outcome{}, map[string]string{}
	for _, r := range sum.Results {
		outcome[r.ID], note[r.ID] = r.Outcome, r.Note
	}
	for what, id := range ids {
		if outcome[id] != journal.Applied {
			t.Errorf("%s: %s, want applied\n%s", what, outcome[id], printed)
		}
	}
	if outcome[refreshed] != journal.Suspended {
		t.Errorf("the refresh: %s, want suspended\n%s", outcome[refreshed], printed)
	}
	if outcome[letGo] != journal.AlreadyInEffect || sum.Counts[journal.Skipped] != 0 ||
		note[letGo] != "The refresh let a kept version go and took nothing from the root or the keys." {
		t.Errorf("the refresh that only let a version go: %s, note %q, %d skipped\n%s", outcome[letGo], note[letGo], sum.Counts[journal.Skipped], printed)
	}
	if n := db.number(`SELECT trusted_root_held_for FROM signature_settings WHERE npm_keys_held_for = 0`); n != newest {
		t.Errorf("the public root is held for version %d, want %d", n, newest)
	}
	if n := db.number(`SELECT count(*) FROM job WHERE kind = $1`, sigstore.KindTrustRoot); n != 1 {
		t.Errorf("%d refreshes queued, want one", n)
	}
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE key = 'release-key'`); n != 0 {
		t.Errorf("the removed anchor is back: %d", n)
	}
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE id = $1 AND enabled AND material = $2::jsonb`, build, material(kept)); n != 1 {
		t.Error("the narrowed anchor is not on with the one key that was kept")
	}
	narrowed, blocked := db.number(`SELECT narrowed_epoch FROM signature_anchors WHERE id = $1`, build), db.number(`SELECT anchor_epoch FROM signature_blocks`)
	if raised := db.number(`SELECT anchor_epoch FROM signature_settings`); narrowed <= epoch || blocked <= epoch || narrowed == blocked || narrowed > raised || blocked > raised {
		t.Errorf("the anchor carries the epoch %d and the block %d; the replay raised %d to %d", narrowed, blocked, epoch, raised)
	}
	if got := db.text(`SELECT kind || ' ' || value || ' ' || reason FROM signature_blocks`); got != "fingerprint C1F3B6A07D4E the key left the build machine" {
		t.Errorf("the block reads %q", got)
	}
	if n := db.number(`SELECT count(*) FROM signature_releases`); n != 0 {
		t.Errorf("the withdrawn release is back: %d", n)
	}
	if got := db.text(`SELECT project_anchors::text FROM signature_settings`); got != "false" {
		t.Errorf("project anchors are %s, want off", got)
	}
	if after := db.number(`SELECT anchor_epoch FROM signature_settings`); after <= epoch {
		t.Errorf("the anchor epoch is %d, was %d: the trust job would not recompute", after, epoch)
	}
	if n := db.number(`SELECT count(*) FROM audit_event`) - eventsBefore; n != 0 {
		t.Errorf("%d audit events written by the replay", n)
	}
	raised := db.number(`SELECT anchor_epoch FROM signature_settings`)
	again, _ := db.replay(store, time.Now().Add(-time.Minute), nil)
	for _, r := range again.Results {
		if r.Outcome == journal.Applied || r.Outcome == journal.Suspended {
			t.Errorf("second pass changed %s", r.Line())
		}
	}
	if after := db.number(`SELECT anchor_epoch FROM signature_settings`); after != raised {
		t.Errorf("the second pass raised the anchor epoch from %d to %d", raised, after)
	}
}

// TestR_SIG_041_ASuspendedAnchorIsMarked: an anchor whose journaled change shares no key with the restored one is switched off and carries
// the time, one that was off gets it too, and one the replay cut has none. A later entry of the same anchor and a second pass leave the
// first time. Integration, area backup, under a second, three rows and five public keys.
func TestR_SIG_041_ASuspendedAnchorIsMarked(t *testing.T) {
	tw := newTwin(t)
	db := tw.open(tw.src)
	stored, spare, other := publicKeyEntry(t), publicKeyEntry(t), publicKeyEntry(t)
	material := func(ks ...anchors.PublicKeyEntry) string {
		return string(sigEntry(t, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: ks}}))
	}
	store, start := newMemStore(), time.Now()
	for _, a := range []struct {
		key     string
		enabled bool
		after   []string
	}{
		{"was-on", true, []string{material(other), material(stored)}},
		{"was-off", false, []string{material(other)}},
		{"cut", true, []string{material(stored)}},
	} {
		id := db.number(`INSERT INTO signature_anchors (scope, key, title, kind, material, enabled)
			VALUES ('installation', $1, $1, 'public-key', $2::jsonb, $3) RETURNING id`, a.key, material(stored, spare), a.enabled)
		for i, after := range a.after {
			handWrittenAt(t, store, audit.EventSignatureAnchorUpdated, sigEntry(t, sigstore.AnchorUpdatedEntry{
				ID: id, Scope: anchors.ScopeInstallation, Key: a.key, Kind: anchors.KindPublicKey, After: sigstore.AnchorState{Enabled: true, Material: json.RawMessage(after)},
			}), start.Add(time.Duration(i)*time.Second))
		}
	}
	marks := func() string {
		return db.text(`SELECT string_agg(key || ' ' || enabled || ' ' || COALESCE(suspended_at::text, 'none'), E'\n' ORDER BY key) FROM signature_anchors
			WHERE scope = 'installation'`)
	}
	_, printed := db.replay(store, time.Now().Add(-time.Minute), nil)
	if !strings.Contains(printed, `"signature anchor was-off (installation)"`) || !strings.Contains(printed, "  warning: "+journal.NoteKeepsMore+"\n"+`  {"enabled":true,"kind":"public-key"`) ||
		strings.Contains(printed, "BEGIN") {
		t.Errorf("the anchor that was off has no line with its scope, the note and the journaled fingerprints, or a key is printed:\n%s", printed)
	}
	first := marks()
	if got := db.text(`SELECT string_agg(key || ' ' || enabled || ' ' || (suspended_at IS NOT NULL), ', ' ORDER BY key) FROM signature_anchors
		WHERE scope = 'installation'`); got != "cut true false, was-off false true, was-on false true" {
		t.Fatalf("the anchors after the replay (key, on, marked): %s\n%s", got, printed)
	}
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE key = 'was-on' AND material = $1::jsonb`, material(stored)); n != 1 {
		t.Error("the later entry did not cut the suspended anchor")
	}
	second, _ := db.replay(store, time.Now().Add(-time.Minute), nil)
	if n := second.Counts[journal.Applied] + second.Counts[journal.Suspended]; n != 0 {
		t.Errorf("the second pass changed %d anchors", n)
	}
	if again := marks(); again != first {
		t.Errorf("the marks after a second pass:\n%s\nwant\n%s", again, first)
	}
}

// TestR_SIG_041_AShippedAnchorStaysSwitchedOff: a shipped anchor that an administrator switched off after the restore point is off after the
// restore, whether the replay or the release's migration runs first, and holds the release's title and keys. A second replay writes nothing, a
// release that does not ship the anchor removes it, and no entry switches one on, adds an anchor of another scope or of a key this release
// does not ship, or brings in a title or a key. Integration, area backup, about a second, one row and one public key beside the release's.
func TestR_SIG_041_AShippedAnchorStaysSwitchedOff(t *testing.T) {
	ctx := context.Background()
	tw := newTwin(t)
	tw.snapshot() // t: the restored database holds no shipped anchor
	src := tw.open(tw.src)
	older := anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{publicKeyEntry(t)}}}
	migrate := func(s *twinSide, list []shipped.Anchor) {
		t.Helper()
		st := sigstore.New(sigstore.Options{Runner: s.db, Audit: s.rec})
		if err := s.db.InTx(ctx, func(tx meta.Tx) error { return st.ApplyShipped(ctx, tx, list) }); err != nil {
			t.Fatal(err)
		}
	}
	migrate(src, []shipped.Anchor{{Key: shipped.KeyNPMJS, Title: "The keys of an older release", Kind: anchors.KindPublicKey, Material: older}})
	id := src.number(`SELECT id FROM signature_anchors WHERE key = 'npmjs'`)
	off := false
	if _, err := sigstore.New(sigstore.Options{Runner: src.db, Audit: src.rec}).UpdateAnchor(ctx, audit.Actor{Kind: "system", Name: "system:signatures"}, id, signatures.AnchorPatch{Enabled: &off}, 0); err != nil {
		t.Fatal(err)
	}
	store := newMemStore()
	if n := src.ship(store); n != 1 {
		t.Fatalf("%d entries shipped, want the one of the switch", n)
	}
	src.close()

	db := tw.open(tw.restored)
	release := slices.DeleteFunc(shipped.Anchors(), func(a shipped.Anchor) bool { return a.Key != shipped.KeyNPMJS })
	replay := func(store journal.Store, want journal.Outcome) string {
		t.Helper()
		sum, printed := db.replay(store, tw.copied, nil)
		if len(sum.Results) != 1 || sum.Results[0].Outcome != want {
			t.Errorf("the replay printed, want %s:\n%s", want, printed)
		}
		return printed
	}
	epoch := func() int64 { t.Helper(); return db.number(`SELECT anchor_epoch FROM signature_settings`) }
	// The anchor with the release's title and key, off.
	isOff := func(when string) {
		t.Helper()
		if n := db.number(`SELECT count(*) FROM signature_anchors WHERE scope = 'shipped' AND key = 'npmjs' AND NOT enabled AND title = $1 AND material = $2::jsonb`,
			release[0].Title, string(sigEntry(t, release[0].Material))); n != 1 {
			t.Errorf("%s: the anchor is not off with the release's title and key", when)
		}
	}

	if printed := replay(store, journal.Applied); !strings.Contains(printed, `"signature anchor npmjs (shipped)"`) || !strings.Contains(printed, "warning: Quader's release ships this anchor") {
		t.Errorf("the line does not name the shipped anchor, or has no note:\n%s", printed)
	}
	isOff("the replay alone")
	raised := epoch()
	replay(store, journal.AlreadyInEffect)
	if now := epoch(); now != raised {
		t.Errorf("the second replay raised the anchor epoch from %d to %d", raised, now)
	}
	migrate(db, release)
	isOff("the replay before the migration")

	migrate(db, nil)
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE key = 'npmjs'`); n != 0 {
		t.Error("a release that does not ship the anchor left it")
	}

	migrate(db, release)
	if stored := db.number(`SELECT id FROM signature_anchors WHERE key = 'npmjs' AND enabled`); stored == id {
		t.Fatal("the restored anchor has the entry's ID, which this case needs to differ")
	}
	replay(store, journal.Applied)
	isOff("the migration before the replay")
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE key = 'npmjs' AND narrowed_epoch = $1`, epoch()); n != 1 {
		t.Error("the switched-off anchor does not carry the epoch of the write")
	}

	// No entry switches a shipped anchor on, and only the switch-off of one this release ships is stored where no anchor stands.
	entry := func(scope, key string, on bool) journal.Store {
		s := newMemStore()
		handWritten(t, s, audit.EventSignatureAnchorUpdated, sigEntry(t, sigstore.AnchorUpdatedEntry{
			ID: id + 1000, Scope: scope, Key: key, Kind: anchors.KindPublicKey, After: sigstore.AnchorState{Enabled: on, Material: sigEntry(t, release[0].Material)},
		}))
		return s
	}
	replay(entry(anchors.ScopeShipped, shipped.KeyNPMJS, true), journal.AlreadyInEffect)
	isOff("an entry whose state is on")
	replay(entry(anchors.ScopeShipped, "other-keys", true), journal.AlreadyInEffect)
	replay(entry(anchors.ScopeShipped, "other-keys", false), journal.AlreadyInEffect)
	replay(entry(anchors.ScopeInstallation, "other-keys", false), journal.SubjectUnknown)
	replay(entry(anchors.ScopeShipped, "no key", false), journal.Skipped)
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE key <> 'npmjs'`); n != 0 {
		t.Errorf("the replay stored %d anchors", n)
	}
}

// TestR_SIG_041_AnEntryNamesTheAnchorOfItsProject: a restored database gives out again the IDs it gave after the backup, so an entry whose ID
// belongs to another project's anchor of the same key and kind leaves that anchor as it is. Integration, area backup, under a second, one
// anchor and one public key.
func TestR_SIG_041_AnEntryNamesTheAnchorOfItsProject(t *testing.T) {
	tw := newTwin(t)
	db := tw.open(tw.src)
	project := func(key string) string {
		return db.text("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), $1, $1) RETURNING id::text", key)
	}
	acme, web := project("acme"), project("web")
	material := sigEntry(t, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: []anchors.PublicKeyEntry{publicKeyEntry(t)}}})
	id := db.number(`INSERT INTO signature_anchors (scope, project_id, key, title, kind, material)
		VALUES ('project', $1::uuid, 'release', 'Release', 'public-key', $2::jsonb) RETURNING id`, web, string(material))
	replay := func(event string, entry any, want journal.Outcome) {
		t.Helper()
		store := newMemStore()
		handWritten(t, store, event, sigEntry(t, entry))
		sum, printed := db.replay(store, time.Now().Add(-time.Minute), nil)
		if len(sum.Results) != 1 || sum.Results[0].Outcome != want {
			t.Errorf("%s, want %s:\n%s", event, want, printed)
		}
		if n := db.number(`SELECT count(*) FROM signature_anchors WHERE id = $1 AND enabled`, id); n != 1 {
			t.Errorf("%s of another project's anchor: %d anchors left on, want the one", event, n)
		}
	}
	replay(audit.EventSignatureAnchorUpdated, sigstore.AnchorUpdatedEntry{
		ID: id, Scope: anchors.ScopeProject, Key: "release", ProjectID: acme, ProjectKey: "acme", Kind: anchors.KindPublicKey,
		After: sigstore.AnchorState{Material: material},
	}, journal.SubjectUnknown)
	replay(audit.EventSignatureAnchorRemoved, sigstore.AnchorRemovedEntry{
		ID: id, Scope: anchors.ScopeProject, Key: "release", ProjectID: acme, ProjectKey: "acme",
	}, journal.AlreadyInEffect)
}

// TestR_SIG_041_WhatTheReplayTakesFromAnAnchorAsksAgainForInvalidVerdicts: an anchor of the installation the replay removes, cuts or switches
// off makes the invalid verdicts due that its material may have decided, as the change itself did (R-SIG-016); an entry that changes nothing
// and one of a project's anchor make none due. No job is queued: the task signature-verify takes the due row. Integration, area backup, under
// a second, five anchors, two public keys and one signature as rows.
func TestR_SIG_041_WhatTheReplayTakesFromAnAnchorAsksAgainForInvalidVerdicts(t *testing.T) {
	tw := newTwin(t)
	db := tw.open(tw.src)
	web := db.text("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), 'web', 'web') RETURNING id::text")
	db.exec(`INSERT INTO signature_objects (sha256, scheme, raw, size) VALUES (sha256('bundle'::bytea), 'sigstore-bundle', 'bundle'::bytea, 6)`)
	db.exec(`INSERT INTO signatures (object_sha256, subject_sha256, role, state, reason, due)
		VALUES (sha256('bundle'::bytea), sha256('file'::bytea), 'attestation', 'invalid', 'signature_mismatch', false)`)
	kept, gone := publicKeyEntry(t), publicKeyEntry(t)
	material := func(ks ...anchors.PublicKeyEntry) json.RawMessage {
		return sigEntry(t, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: ks}})
	}
	anchor := func(scope, project, key string) int64 {
		return db.number(`INSERT INTO signature_anchors (scope, project_id, key, title, kind, material)
			VALUES ($1, NULLIF($2, '')::uuid, $3, $3, 'public-key', $4::jsonb) RETURNING id`, scope, project, key, string(material(kept, gone)))
	}
	removed := func(scope, project, key string) []byte {
		return sigEntry(t, sigstore.AnchorRemovedEntry{ID: anchor(scope, project, key), Scope: scope, ProjectID: project, Key: key})
	}
	updated := func(scope, project, key string, after sigstore.AnchorState) []byte {
		return sigEntry(t, sigstore.AnchorUpdatedEntry{
			ID: anchor(scope, project, key), Scope: scope, ProjectID: project, Key: key, Kind: anchors.KindPublicKey, After: after,
		})
	}
	cut, off := sigstore.AnchorState{Enabled: true, Material: material(kept)}, sigstore.AnchorState{Material: material(kept, gone)}
	for _, c := range []struct {
		name, event string
		entry       []byte
		due         int64
	}{
		{"a project's anchor removed", audit.EventSignatureAnchorRemoved, removed(anchors.ScopeProject, web, "removed"), 0},
		{"a project's anchor cut", audit.EventSignatureAnchorUpdated, updated(anchors.ScopeProject, web, "cut", cut), 0},
		{"an anchor removed", audit.EventSignatureAnchorRemoved, removed(anchors.ScopeInstallation, "", "removed"), 1},
		{"an anchor cut", audit.EventSignatureAnchorUpdated, updated(anchors.ScopeInstallation, "", "cut", cut), 1},
		{"a shipped anchor switched off", audit.EventSignatureAnchorUpdated, updated(anchors.ScopeShipped, "", shipped.KeyNPMJS, off), 1},
	} {
		store := newMemStore()
		handWritten(t, store, c.event, c.entry)
		for _, pass := range []struct {
			outcome journal.Outcome
			due     int64
		}{{journal.Applied, c.due}, {journal.AlreadyInEffect, 0}} {
			db.exec(`UPDATE signatures SET due = false, attempts = 3`)
			sum, printed := db.replay(store, time.Now().Add(-time.Minute), nil)
			if len(sum.Results) != 1 || sum.Results[0].Outcome != pass.outcome {
				t.Errorf("%s: want %s\n%s", c.name, pass.outcome, printed)
			}
			if n := db.number(`SELECT count(*) FROM signatures WHERE due AND state = 'invalid' AND attempts = 0`); n != pass.due {
				t.Errorf("%s, %s: %d invalid verdicts due, want %d", c.name, pass.outcome, n, pass.due)
			}
		}
	}
	if n := db.number(`SELECT count(*) FROM job WHERE kind LIKE 'signature-%'`); n != 0 {
		t.Errorf("%d jobs queued by the replay", n)
	}
}
