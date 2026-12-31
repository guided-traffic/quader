//go:build integration

package backup

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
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
			ID: build, Key: "build-keys", Kind: anchors.KindPublicKey,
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
				ID: id, Key: a.key, Kind: anchors.KindPublicKey, After: sigstore.AnchorState{Enabled: true, Material: json.RawMessage(after)},
			}), start.Add(time.Duration(i)*time.Second))
		}
	}
	marks := func() string {
		return db.text(`SELECT string_agg(key || ' ' || enabled || ' ' || COALESCE(suspended_at::text, 'none'), E'\n' ORDER BY key) FROM signature_anchors
			WHERE scope = 'installation'`)
	}
	_, printed := db.replay(store, time.Now().Add(-time.Minute), nil)
	first := marks()
	if got := db.text(`SELECT string_agg(key || ' ' || enabled || ' ' || (suspended_at IS NOT NULL), ', ' ORDER BY key) FROM signature_anchors
		WHERE scope = 'installation'`); got != "cut true false, was-off false true, was-on false true" {
		t.Fatalf("the anchors after the replay (key, on, marked): %s\n%s", got, printed)
	}
	if n := db.number(`SELECT count(*) FROM signature_anchors WHERE key = 'was-on' AND material = $1::jsonb`, material(stored)); n != 1 {
		t.Error("the later entry did not cut the suspended anchor")
	}
	db.replay(store, time.Now().Add(-time.Minute), nil)
	if again := marks(); again != first {
		t.Errorf("the marks after a second pass:\n%s\nwant\n%s", again, first)
	}
}
