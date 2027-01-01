package store

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math"
	"math/big"
	"reflect"
	"strings"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
	"github.com/google/uuid"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/qname"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/shipped"
)

// anchorTime is the fixed instant the keys and certificates of these tests are made at.
var anchorTime = time.Date(2030, 6, 1, 12, 0, 0, 0, time.UTC)

func rawMaterial(t *testing.T, m anchors.Material) json.RawMessage {
	t.Helper()
	b, err := encodeMaterial(m)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// caPEM is a self-signed CA certificate.
func caPEM(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	c := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"}, NotBefore: anchorTime, NotAfter: anchorTime.AddDate(1, 0, 0),
		KeyUsage: x509.KeyUsageCertSign, BasicConstraintsValid: true, IsCA: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, c, c, k.Public(), k)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
}

// armored is the armored public certificate of e.
func armored(t *testing.T, e *pgp.Entity) string {
	t.Helper()
	var b bytes.Buffer
	w, err := armor.Encode(&b, pgp.PublicKeyType, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Serialize(w); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.String() + "\n"
}

// pgpPublic is a new OpenPGP certificate twice: as it was made, and with one more user ID, under the same fingerprint.
func pgpPublic(t *testing.T) (made, changed string) {
	t.Helper()
	cfg := &packet.Config{
		Algorithm: packet.PubKeyAlgoEdDSA, Curve: packet.Curve25519, DefaultHash: crypto.SHA512, Time: func() time.Time { return anchorTime },
	}
	e, err := pgp.NewEntity("Release", "", "release@example.com", cfg)
	if err != nil {
		t.Fatal(err)
	}
	made = armored(t, e)
	if err := e.AddUserId("Release two", "", "two@example.com", cfg); err != nil {
		t.Fatal(err)
	}
	return made, armored(t, e)
}

// samples makes the materials of these tests: keys, CA certificates and OpenPGP certificates of its own.
type samples struct {
	t              *testing.T
	k1, k2, k3     anchors.PublicKeyEntry
	c1, c2, c3     string
	p1, p1two, p2  string // p1two is p1 with one more user ID, under the same fingerprint
	root, respelt  json.RawMessage
	unread, member json.RawMessage // material that does not parse, and material with a member no kind has
}

func newSamples(t *testing.T) samples {
	t.Helper()
	k := func() anchors.PublicKeyEntry { return publicKeyMaterial(t).PublicKey.Keys[0] }
	s := samples{t: t, k1: k(), k2: k(), k3: k(), c1: caPEM(t), c2: caPEM(t), c3: caPEM(t), root: shipped.Release().TrustedRoot}
	s.p1, s.p1two = pgpPublic(t)
	s.p2, _ = pgpPublic(t)
	var doc any
	if err := json.Unmarshal(s.root, &doc); err != nil {
		t.Fatal(err)
	}
	s.respelt = mustRaw(t, doc) // the members in another order, as jsonb gives them back
	s.unread = json.RawMessage(`{"publicKey":{"keys":[{"pem":"no key"}]}}`)
	s.member = json.RawMessage(`{"publicKey":{"keys":[` + string(mustRaw(t, s.k1)) + `]},"limit":{"to":"x"}}`)
	return s
}

func (s samples) keys(ks ...anchors.PublicKeyEntry) json.RawMessage {
	return rawMaterial(s.t, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: ks}})
}

func (s samples) ca(certs string, change ...func(*anchors.CAMaterial)) json.RawMessage {
	m := &anchors.CAMaterial{Certificates: certs}
	for _, c := range change {
		c(m)
	}
	return rawMaterial(s.t, anchors.Material{CA: m})
}

func (s samples) gpg(texts ...string) json.RawMessage {
	return rawMaterial(s.t, anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: strings.Join(texts, "")}})
}

func (s samples) sigstore(change func(*anchors.SigstoreMaterial)) json.RawMessage {
	m := &anchors.SigstoreMaterial{Issuer: "https://ci.example.com", Identity: "https://ci.example.com/a", TrustRoot: anchors.TrustRootPublic}
	if change != nil {
		change(m)
	}
	return rawMaterial(s.t, anchors.Material{Sigstore: m})
}

func ownRoot(doc json.RawMessage) func(*anchors.SigstoreMaterial) {
	return func(m *anchors.SigstoreMaterial) { m.TrustRoot, m.TrustedRoot = anchors.TrustRootOwn, doc }
}

func until(e anchors.PublicKeyEntry, years int) anchors.PublicKeyEntry {
	at := anchorTime.AddDate(years, 0, 0)
	e.Expires = &at
	return e
}

func named(e anchors.PublicKeyEntry) anchors.PublicKeyEntry {
	e.KeyID = "SHA256:" + base64.StdEncoding.EncodeToString(make([]byte, 32))
	return e
}

func names(ps ...string) func(*anchors.CAMaterial) {
	return func(m *anchors.CAMaterial) { m.SubjectAltNames = ps }
}

func subject(attr, value string) func(*anchors.CAMaterial) {
	return func(m *anchors.CAMaterial) {
		if m.Subject == nil {
			m.Subject = map[string]string{}
		}
		m.Subject[attr] = value
	}
}

func use(u string) func(*anchors.CAMaterial) { return func(m *anchors.CAMaterial) { m.Use = u } }

func mustRaw(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func switchedOn(m json.RawMessage) AnchorState  { return AnchorState{Enabled: true, Material: m} }
func switchedOff(m json.RawMessage) AnchorState { return AnchorState{Material: m} }

// journaled is the entry the change from before to after writes, false for none. Its event narrows when the anchor was on and there is an
// entry.
func journaled(t *testing.T, kind string, before, after AnchorState) (AnchorUpdatedEntry, bool) {
	t.Helper()
	row := func(s AnchorState) anchorRow {
		return anchorRow{ID: 7, Scope: anchors.ScopeProject, ProjectID: "p-1", Key: "release-key", Kind: kind, Enabled: s.Enabled, Material: s.Material}
	}
	ev := updatedEvent(audit.Actor{}, row(before), row(after), "acme")
	var (
		e   AnchorUpdatedEntry
		doc struct {
			Narrows *bool `json:"narrows"`
		}
	)
	if err := json.Unmarshal(ev.Details, &doc); err != nil || doc.Narrows == nil || *doc.Narrows != (before.Enabled && len(ev.Journal) > 0) {
		t.Errorf("the event of an anchor that was on: %v, with an entry of %d bytes, reads %s, %v", before.Enabled, len(ev.Journal), ev.Details, err)
	}
	if len(ev.Journal) == 0 {
		return e, false
	}
	if err := json.Unmarshal(ev.Journal, &e); err != nil {
		t.Fatal(err)
	}
	if e.Scope != anchors.ScopeProject || e.ProjectID != "p-1" || e.ProjectKey != "acme" {
		t.Errorf("the entry %s does not hold the anchor's scope and project", ev.Journal)
	}
	if e.ID != 7 || e.Key != "release-key" || e.Kind != kind || e.After.Enabled != after.Enabled || !sameJSON(e.After.Material, after.Material) {
		t.Errorf("the entry %s does not hold the state after the change", ev.Journal)
	}
	return e, true
}

// TestR_SIG_039_AChangeIsJournaledUnlessItOnlyAdds: whether the anchor is on or off, a change that takes a piece away, tightens or replaces
// a restriction, or cannot be judged is journaled with the state after it; one that adds, loosens, switches on or renames is not.
func TestR_SIG_039_AChangeIsJournaledUnlessItOnlyAdds(t *testing.T) {
	s := newSamples(t)
	const pub, ca, gpg, sig = anchors.KindPublicKey, anchors.KindCA, anchors.KindOpenPGP, anchors.KindSigstore
	on, off := switchedOn, switchedOff
	for _, c := range []struct {
		name, kind    string
		before, after AnchorState
		want          bool
	}{
		{"switched off", pub, on(s.keys(s.k1)), off(s.keys(s.k1)), true},
		{"switched on", pub, off(s.keys(s.k1)), on(s.keys(s.k1)), false},
		{"a key removed", pub, on(s.keys(s.k1, s.k2)), on(s.keys(s.k1)), true},
		{"a key removed while off", pub, off(s.keys(s.k1, s.k2)), off(s.keys(s.k1)), true},
		{"switched on without one of its keys", pub, off(s.keys(s.k1, s.k2)), on(s.keys(s.k1)), true},
		{"a key added", pub, on(s.keys(s.k1)), on(s.keys(s.k1, s.k2)), false},
		{"a key replaced", pub, on(s.keys(s.k1)), on(s.keys(s.k2)), true},
		{"an expiry set", pub, on(s.keys(s.k1)), on(s.keys(until(s.k1, 1))), true},
		{"an expiry set while off", pub, off(s.keys(s.k1)), off(s.keys(until(s.k1, 1))), true},
		{"an earlier expiry", pub, on(s.keys(until(s.k1, 2))), on(s.keys(until(s.k1, 1))), true},
		{"a later expiry", pub, on(s.keys(until(s.k1, 1))), on(s.keys(until(s.k1, 2))), false},
		{"an expiry cleared", pub, on(s.keys(until(s.k1, 1))), on(s.keys(s.k1)), false},
		{"a key ID set", pub, on(s.keys(s.k1)), on(s.keys(named(s.k1))), true},
		{"names set", ca, on(s.ca(s.c1)), on(s.ca(s.c1, names("a"))), true},
		{"names reduced", ca, on(s.ca(s.c1, names("a", "b"))), on(s.ca(s.c1, names("a"))), true},
		{"names extended", ca, on(s.ca(s.c1, names("a"))), on(s.ca(s.c1, names("a", "b"))), false},
		{"names cleared", ca, on(s.ca(s.c1, names("a"))), on(s.ca(s.c1)), false},
		{"a subject set", ca, on(s.ca(s.c1)), on(s.ca(s.c1, subject("O", "Example"))), true},
		{"a subject changed", ca, on(s.ca(s.c1, subject("O", "Example"))), on(s.ca(s.c1, subject("O", "Other"))), true},
		{"a subject cleared", ca, on(s.ca(s.c1, subject("O", "Example"))), on(s.ca(s.c1)), false},
		{"the use changed", ca, on(s.ca(s.c1)), on(s.ca(s.c1, use(anchors.UseTimestamping))), true},
		{"the use that is the default, spelled out", ca, on(s.ca(s.c1)), on(s.ca(s.c1, use(anchors.UseCodeSigning))), false},
		{"a certificate's content changed", gpg, on(s.gpg(s.p1)), on(s.gpg(s.p1two)), true},
		{"a certificate of several user IDs added to", gpg, on(s.gpg(s.p1two)), on(s.gpg(s.p1two, s.p2)), false},
		{"a Sigstore identity changed", sig, on(s.sigstore(nil)), on(s.sigstore(func(m *anchors.SigstoreMaterial) { m.Identity = "https://ci.example.com/b" })), true},
		{"a Sigstore root in another spelling", sig, on(s.sigstore(ownRoot(s.root))), on(s.sigstore(ownRoot(s.respelt))), false},
		{"a title alone", pub, on(s.keys(s.k1)), on(s.keys(s.k1)), false},
		{"a title alone, of material that does not parse", pub, on(s.unread), on(s.unread), false},
		{"material that did not parse", pub, on(s.unread), on(s.keys(s.k1)), true},
		{"material that does not parse any more", pub, on(s.keys(s.k1)), on(s.member), true},
	} {
		if _, got := journaled(t, c.kind, c.before, c.after); got != c.want {
			t.Errorf("%s: journaled %v, want %v", c.name, got, c.want)
		}
	}
}

// anchorObject is an anchor row the replay's decision writes to.
type anchorObject struct {
	AnchorState
	writes int
}

func (a *anchorObject) replay(kind string, after AnchorState) anchorReplay {
	r := decideAnchor(kind, a.AnchorState, after)
	if r.write != nil {
		a.AnchorState = *r.write
		a.writes++
	}
	return r
}

// TestR_SIG_041_AnAnchorIsCutToWhatBothStatesHold: the replay leaves an anchor what it and the journaled state both hold, on only when
// both are; it stores no piece and no looser restriction the anchor did not store. Where the two cannot be compared the anchor is
// suspended, switched off with its material; one that is off is in effect with a note, and nothing is written. Both are marked and print the
// journaled state. A second pass writes nothing, and an anchor that was switched on again since is suspended again.
func TestR_SIG_041_AnAnchorIsCutToWhatBothStatesHold(t *testing.T) {
	s := newSamples(t)
	const pub, ca, gpg, sig = anchors.KindPublicKey, anchors.KindCA, anchors.KindOpenPGP, anchors.KindSigstore
	inEffect, applied, suspended := journal.AlreadyInEffect, journal.Applied, journal.Suspended
	on, off := switchedOn, switchedOff
	org := subject("O", "Example")
	otherIdentity := func(m *anchors.SigstoreMaterial) { m.Identity = "https://ci.example.com/b" }
	kept := string(readAnchor(gpg, s.gpg(s.p2)).parsed.OpenPGP[0].Armored)

	for _, c := range []struct {
		name, kind    string
		stored, after AnchorState
		want          journal.Outcome
		left          json.RawMessage // the material afterwards; nil: as stored
		note          bool
	}{
		{"off, with a removed key", pub, off(s.keys(s.k1, s.k2)), on(s.keys(s.k1)), applied, s.keys(s.k1), false},
		{"off, within the after-state", pub, off(s.keys(s.k1)), on(s.keys(s.k1, s.k2)), inEffect, nil, false},
		{"off, with another key than the after-state", pub, off(s.keys(s.k1, s.k3)), on(s.keys(s.k1, s.k2)), applied, s.keys(s.k1), false},
		{"on, with another key than the after-state", pub, on(s.keys(s.k1, s.k3)), on(s.keys(s.k1, s.k2)), applied, s.keys(s.k1), false},
		{"on, with no key of the after-state", pub, on(s.keys(s.k1)), on(s.keys(s.k2)), suspended, nil, false},
		{"off, with no key of the after-state", pub, off(s.keys(s.k1)), on(s.keys(s.k2)), inEffect, nil, true},
		{"switched off since", pub, on(s.keys(s.k1)), off(s.keys(s.k1)), applied, nil, false},
		{"switched off since, without a key it had by then", pub, on(s.keys(s.k1)), off(s.keys(s.k1, s.k2)), applied, nil, false},
		{"switched off since, with other keys than it had by then", pub, off(s.keys(s.k1, s.k3)), off(s.keys(s.k1, s.k2)), applied, s.keys(s.k1), false},
		{"switched off since, its names lifted by then", ca, on(s.ca(s.c1, names("a"))), off(s.ca(s.c1)), applied, nil, false},
		{"off, with a removed key and a key whose expiry was set since", pub, off(s.keys(s.k1, s.k2)), on(s.keys(until(s.k1, 1))), applied, s.keys(until(s.k1, 1)), false},
		{"on, a key without the after-state's expiry", pub, on(s.keys(s.k1)), on(s.keys(until(s.k1, 1), s.k2)), applied, s.keys(until(s.k1, 1)), false},
		{"on, a key that expires earlier", pub, on(s.keys(until(s.k1, 1))), on(s.keys(until(s.k1, 2), s.k2)), inEffect, nil, false},
		{"on, a removed key beside one that expires earlier", pub, on(s.keys(until(s.k1, 1), s.k2)), on(s.keys(s.k1)), applied, s.keys(until(s.k1, 1)), false},
		{"on, a key whose key ID changed since", pub, on(s.keys(s.k1, s.k2)), on(s.keys(named(s.k1), s.k2)), applied, s.keys(s.k2), true},
		{"on, a certificate without the after-state's names", ca, on(s.ca(s.c1)), on(s.ca(s.c1+s.c2, names("a"))), applied, s.ca(s.c1, names("a")), false},
		{"on, a certificate with fewer names", ca, on(s.ca(s.c1, names("a"))), on(s.ca(s.c1+s.c2, names("a", "b"))), inEffect, nil, false},
		{"on, a removed certificate and names the after-state lacks", ca, on(s.ca(s.c1+s.c2, names("a"))), on(s.ca(s.c1)), applied, s.ca(s.c1, names("a")), false},
		{"on, names of which one is common", ca, on(s.ca(s.c1, names("a", "b"))), on(s.ca(s.c1, names("b", "c"))), applied, s.ca(s.c1, names("b")), false},
		{"on, names of which none is common", ca, on(s.ca(s.c1, names("a"))), on(s.ca(s.c1, names("b"))), suspended, nil, false},
		{"on, a certificate without the after-state's subject", ca, on(s.ca(s.c1)), on(s.ca(s.c1+s.c2, org)), applied, s.ca(s.c1, org), false},
		{"on, a certificate with a subject the after-state lacks", ca, on(s.ca(s.c1, org)), on(s.ca(s.c1 + s.c2)), inEffect, nil, false},
		{"on, two subjects of different attributes", ca, on(s.ca(s.c1, org)), on(s.ca(s.c1, subject("C", "DE"))), applied, s.ca(s.c1, org, subject("C", "DE")), false},
		{"on, two values of one attribute", ca, on(s.ca(s.c1, org)), on(s.ca(s.c1, subject("O", "Other"))), suspended, nil, false},
		{"on, a certificate of another use", ca, on(s.ca(s.c1)), on(s.ca(s.c1, use(anchors.UseTimestamping))), suspended, nil, false},
		{"on, the use that is the default, spelled out", ca, on(s.ca(s.c1)), on(s.ca(s.c1, use(anchors.UseCodeSigning))), inEffect, nil, false},
		{"on, the one certificate with other content", gpg, on(s.gpg(s.p1)), on(s.gpg(s.p1two, s.p2)), suspended, nil, false},
		{"on, a certificate with other content beside an unchanged one", gpg, on(s.gpg(s.p1, s.p2)), on(s.gpg(s.p1two, s.p2)), applied, s.gpg(kept), true},
		{"on, an unchanged certificate of several user IDs", gpg, on(s.gpg(s.p1two)), on(s.gpg(s.p1two, s.p2)), inEffect, nil, false},
		{"off, another identity", sig, off(s.sigstore(nil)), on(s.sigstore(otherIdentity)), inEffect, nil, true},
		{"on, an own trust root in another spelling", sig, on(s.sigstore(ownRoot(s.respelt))), on(s.sigstore(ownRoot(s.root))), inEffect, nil, false},
		{"on, material that does not parse", pub, on(s.unread), on(s.keys(s.k1)), suspended, nil, false},
		{"off, material that does not parse", pub, off(s.unread), on(s.keys(s.k1)), inEffect, nil, true},
		{"on, an after-state that does not parse", pub, on(s.keys(s.k1)), on(s.unread), suspended, nil, false},
		{"on, neither parses, both alike", pub, on(s.unread), on(s.unread), suspended, nil, false},
		{"on, an after-state with a member that is not known", pub, on(s.keys(s.k1)), on(s.member), suspended, nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := &anchorObject{AnchorState: c.stored}
			r := a.replay(c.kind, c.after)
			if r.outcome != c.want {
				t.Errorf("first pass: %s, want %s", r.outcome, c.want)
			}
			if wrote, want := a.writes > 0, c.want == applied || c.want == suspended && c.stored.Enabled; wrote != want {
				t.Errorf("first pass wrote: %v, want %v", wrote, want)
			}
			noCut := c.want == suspended || c.want == inEffect && c.note
			if (len(r.detail) > 0) != noCut || r.mark != noCut || (r.note != "") != c.note || (r.note == journal.NoteKeepsMore) != (noCut && !c.stored.Enabled) {
				t.Errorf("detail %s, mark %v, note %q", r.detail, r.mark, r.note)
			}
			left := AnchorState{Enabled: c.stored.Enabled && c.after.Enabled && c.want != suspended, Material: c.left}
			if left.Material == nil {
				left.Material = c.stored.Material
			}
			if a.Enabled != left.Enabled || string(a.Material) != string(left.Material) {
				t.Errorf("afterwards on %v with %s, want on %v with %s", a.Enabled, a.Material, left.Enabled, left.Material)
			}
			writes := a.writes
			if got := a.replay(c.kind, c.after); got.outcome != inEffect || (got.note == journal.NoteKeepsMore) != noCut || a.writes != writes {
				t.Errorf("second pass: %s, want %s; note %q, %d writes", got.outcome, inEffect, got.note, a.writes-writes)
			}
			if !noCut {
				return
			}
			a.Enabled = true
			if got := a.replay(c.kind, c.after); got.outcome != suspended || got.note != "" || a.Enabled {
				t.Errorf("switched on again: %s, note %q, on %v; want suspended and off", got.outcome, got.note, a.Enabled)
			}
		})
	}
}

// TestR_SIG_041_ASwitchedOffAnchorKeepsNoRemovedKey: a key removed while its anchor is off stays removed after a restore to a point before
// the removal, whether the anchor was on or off there and although it was switched on again later. A second pass finds every entry in
// effect.
func TestR_SIG_041_ASwitchedOffAnchorKeepsNoRemovedKey(t *testing.T) {
	s := newSamples(t)
	both, one := s.keys(s.k1, s.k2), s.keys(s.k1)
	for name, c := range map[string]struct {
		states  []AnchorState
		entries int
	}{
		"on at the restore point":  {[]AnchorState{switchedOn(both), switchedOff(both), switchedOff(one), switchedOn(one)}, 2},
		"off at the restore point": {[]AnchorState{switchedOff(both), switchedOff(one), switchedOn(one)}, 1},
	} {
		var entries []AnchorUpdatedEntry
		for i := 1; i < len(c.states); i++ {
			if e, ok := journaled(t, anchors.KindPublicKey, c.states[i-1], c.states[i]); ok {
				entries = append(entries, e)
			}
		}
		if len(entries) != c.entries {
			t.Errorf("%s: %d entries, want %d", name, len(entries), c.entries)
		}
		a := &anchorObject{AnchorState: c.states[0]}
		for pass, want := range []journal.Outcome{journal.Applied, journal.AlreadyInEffect} {
			for i, e := range entries {
				if got := a.replay(e.Kind, e.After).outcome; got != want {
					t.Errorf("%s: pass %d, entry %d: %s, want %s", name, pass+1, i+1, got, want)
				}
			}
			if a.Enabled || string(a.Material) != string(one) {
				t.Errorf("%s: pass %d: on %v with %s, want off with the key that was kept", name, pass+1, a.Enabled, a.Material)
			}
		}
	}
}

// TestR_SIG_041_TheWriterAndTheReplayAgree: over every pair of materials of a kind, the cut is within both sides and cutting it again
// changes nothing; a change the writer does not journal is in effect when it is replayed; whatever is replayed, a second pass writes
// nothing. The switch is the same for every kind, so its four changes run over the public keys, whose material is the cheapest to read.
func TestR_SIG_041_TheWriterAndTheReplayAgree(t *testing.T) {
	s := newSamples(t)
	org, de := subject("O", "Example"), subject("C", "DE")
	for kind, list := range map[string][]json.RawMessage{
		anchors.KindPublicKey: {
			s.keys(s.k1), s.keys(s.k2, s.k1, s.k3), s.keys(until(s.k1, 1)), s.keys(until(s.k1, 2), s.k2), s.keys(named(s.k1), s.k1),
			s.keys(until(s.k1, 1), until(s.k1, 2)), s.unread,
		},
		anchors.KindCA: {
			s.ca(s.c1), s.ca(s.c1+s.c2, names("a", "b")), s.ca(s.c1, names("b", "c")), s.ca(s.c1, org), s.ca(s.c1, org, de, names("b")),
			s.ca(s.c1, subject("O", "Other")), s.ca(s.c1, use(anchors.UseTimestamping)),
		},
		anchors.KindOpenPGP:  {s.gpg(s.p1), s.gpg(s.p1two), s.gpg(s.p2, s.p1two)},
		anchors.KindSigstore: {s.sigstore(nil), s.sigstore(ownRoot(s.root)), s.sigstore(ownRoot(s.respelt))},
	} {
		read := make([]*anchorContent, len(list))
		for i, raw := range list {
			read[i] = readAnchor(kind, raw)
		}
		switches := [][2]bool{{true, true}}
		if kind == anchors.KindPublicKey {
			switches = append(switches, [2]bool{true, false}, [2]bool{false, true}, [2]bool{false, false})
		}
		for i, c := range read {
			for j, o := range read {
				if cut := c.cut(o); cut != nil {
					left := readAnchor(kind, cut.material)
					if !left.within(c) || !left.within(o) {
						t.Errorf("%s %d with %d: the cut is not within both", kind, i, j)
					}
					if again := left.cut(o); again == nil || again.narrower || string(again.material) != string(cut.material) {
						t.Errorf("%s %d with %d: the cut of the cut is another", kind, i, j)
					}
				}
				for _, on := range switches {
					before, after := AnchorState{Enabled: on[0], Material: list[i]}, AnchorState{Enabled: on[1], Material: list[j]}
					a := &anchorObject{AnchorState: before}
					first := a.replay(kind, after).outcome
					if c != nil && first != journal.AlreadyInEffect && onlyAdds(kind, before, after) {
						t.Errorf("%s %d to %d, on %v: not journaled, but %s when replayed", kind, i, j, on, first)
					}
					writes := a.writes
					if again := a.replay(kind, after).outcome; again != journal.AlreadyInEffect || a.writes != writes {
						t.Errorf("%s %d to %d, on %v: the second pass is %s", kind, i, j, on, again)
					}
				}
			}
		}
	}
}

// TestR_SIG_041_TheCutKnowsEveryMemberOfTheMaterial: two materials that differ in one member alone are not within each other in both
// directions, for every member of anchors.Material. A member added to a kind fails here until the cut compares it.
func TestR_SIG_041_TheCutKnowsEveryMemberOfTheMaterial(t *testing.T) {
	s := newSamples(t)
	pattern := func(p string) json.RawMessage {
		return s.sigstore(func(m *anchors.SigstoreMaterial) { m.Identity, m.IdentityPattern = "", p })
	}
	differ := map[string][2]json.RawMessage{
		"CA.Certificates":          {s.ca(s.c1), s.ca(s.c2)},
		"CA.Use":                   {s.ca(s.c1), s.ca(s.c1, use(anchors.UseTimestamping))},
		"CA.Subject":               {s.ca(s.c1), s.ca(s.c1, subject("O", "Example"))},
		"CA.SubjectAltNames":       {s.ca(s.c1), s.ca(s.c1, names("a"))},
		"OpenPGP.Keys":             {s.gpg(s.p1), s.gpg(s.p1two)},
		"PublicKey.Keys.PEM":       {s.keys(s.k1), s.keys(s.k2)},
		"PublicKey.Keys.KeyID":     {s.keys(s.k1), s.keys(named(s.k1))},
		"PublicKey.Keys.Expires":   {s.keys(s.k1), s.keys(until(s.k1, 1))},
		"Sigstore.Issuer":          {s.sigstore(nil), s.sigstore(func(m *anchors.SigstoreMaterial) { m.Issuer = "https://other.example.com" })},
		"Sigstore.Identity":        {s.sigstore(nil), s.sigstore(func(m *anchors.SigstoreMaterial) { m.Identity = "https://ci.example.com/b" })},
		"Sigstore.IdentityPattern": {pattern("a"), pattern("b")},
		"Sigstore.TrustRoot":       {s.sigstore(nil), s.sigstore(ownRoot(s.root))},
		"Sigstore.TrustedRoot":     {s.sigstore(ownRoot(s.root)), s.sigstore(ownRoot(withoutFirst(t, s.root, "tlogs")))},
	}
	kinds := map[string]string{
		"CA": anchors.KindCA, "OpenPGP": anchors.KindOpenPGP, "PublicKey": anchors.KindPublicKey, "Sigstore": anchors.KindSigstore,
	}
	members := 0
	for _, path := range membersOf(reflect.TypeFor[anchors.Material](), "") {
		members++
		two, ok := differ[path]
		if !ok {
			t.Errorf("anchors.Material has the member %s, which the cut and this test do not know", path)
			continue
		}
		kind, _, _ := strings.Cut(path, ".")
		a, b := readAnchor(kinds[kind], two[0]), readAnchor(kinds[kind], two[1])
		if a == nil || b == nil {
			t.Errorf("%s: the materials do not read", path)
		} else if a.within(b) && b.within(a) {
			t.Errorf("%s: a difference in it is not seen", path)
		}
	}
	if members != len(differ) {
		t.Errorf("%d members, %d known here", members, len(differ))
	}
}

// membersOf are the paths of the members of a material that hold a value, through its structs and lists of structs.
func membersOf(t reflect.Type, prefix string) []string {
	var out []string
	for i := range t.NumField() {
		f := t.Field(i)
		ft := f.Type
		if ft.Kind() == reflect.Pointer || ft.Kind() == reflect.Slice {
			ft = ft.Elem()
		}
		if ft.Kind() == reflect.Struct && ft != reflect.TypeFor[time.Time]() {
			out = append(out, membersOf(ft, prefix+f.Name+".")...)
			continue
		}
		out = append(out, prefix+f.Name)
	}
	return out
}

// withoutFirst is a document without the first entry of one of its lists.
func withoutFirst(t *testing.T, doc json.RawMessage, list string) json.RawMessage {
	t.Helper()
	var m map[string]json.RawMessage
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatal(err)
	}
	var l []json.RawMessage
	if err := json.Unmarshal(m[list], &l); err != nil || len(l) < 2 {
		t.Fatalf("%s: %d entries, %v", list, len(l), err)
	}
	m[list] = mustRaw(t, l[1:])
	return mustRaw(t, m)
}

// TestR_SIG_015_EveryStoredMaterialFitsAJournalEntry: the largest material that is accepted makes an entry the journal takes, one byte more
// is refused at the kind's member, and every way material is saved asks. One document of a megabyte, in memory.
func TestR_SIG_015_EveryStoredMaterialFitsAJournalEntry(t *testing.T) {
	zeros := func(n int64) json.RawMessage { return json.RawMessage(`"` + strings.Repeat("0", int(n)-2) + `"`) }
	f := entryFits("release-key", anchors.KindSigstore, zeros(audit.MaxDocument))
	if f == nil || f.Pointer != "/sigstore" || f.Code != errs.FieldOutOfRange || f.Max == nil {
		t.Fatalf("a material of the bound's size answered %+v", f)
	}
	largest := zeros(*f.Max)
	if f := entryFits("release-key", anchors.KindSigstore, largest); f != nil {
		t.Errorf("the largest material answered %+v", f)
	}
	if entryFits("release-key", anchors.KindSigstore, zeros(*f.Max+1)) == nil {
		t.Error("one byte more is accepted")
	}
	longest := "a" + strings.Repeat("b", maxProjectKey-1)
	if !qname.ValidProjectKey(longest) || qname.ValidProjectKey(longest+"b") {
		t.Errorf("the longest project key does not have %d bytes", maxProjectKey)
	}
	entry := details(AnchorUpdatedEntry{
		ID: math.MaxInt64, Scope: anchors.ScopeProject, Key: "release-key", ProjectID: uuid.Max.String(), ProjectKey: longest,
		Kind: anchors.KindSigstore, After: switchedOff(largest),
	})
	if len(entry) != audit.MaxDocument {
		t.Errorf("its entry has %d bytes, the journal takes %d", len(entry), audit.MaxDocument)
	}

	// A trusted root within its own bound (Q-SIG-66880) whose entry is larger, because JSON writes each "<" of it with six characters.
	s := newSamples(t)
	var m map[string]any
	if err := json.Unmarshal(s.root, &m); err != nil {
		t.Fatal(err)
	}
	m["certificateAuthorities"].([]any)[0].(map[string]any)["uri"] = strings.Repeat("<", audit.MaxDocument/6)
	big := json.RawMessage(strings.ReplaceAll(string(s.sigstore(ownRoot(mustRaw(t, m)))), `\u003c`, "<"))
	st := New(Options{})
	_, err := st.CreateAnchor(t.Context(), audit.Actor{}, signatures.AnchorInput{
		Scope: anchors.ScopeInstallation, Key: "k", Title: "K", Kind: anchors.KindSigstore, Material: big,
	})
	_, patch := st.patched(anchorRow{Key: "k", Kind: anchors.KindSigstore}, signatures.AnchorPatch{Material: big})
	for what, err := range map[string]error{"create": err, "update": patch} {
		if fe := fields(t, err); len(fe) != 1 || fe[0].Pointer != "/sigstore" || fe[0].Code != errs.FieldOutOfRange {
			t.Errorf("%s answered %+v", what, fe)
		}
	}
	if _, err := st.checkDeclarations([]Declaration{{Key: "k", Title: "K", Kind: anchors.KindSigstore, Material: storedMaterial(big)}}); err == nil ||
		!strings.Contains(err.Error(), "/sigstore") {
		t.Errorf("a declaration answered %v", err)
	}
}

// TestR_SIG_041_TheLineNamesTheAnchor: an anchor's key is unique in a scope and a project, so the line of the replay says both.
func TestR_SIG_041_TheLineNamesTheAnchor(t *testing.T) {
	seen := map[string]bool{}
	for _, c := range []struct{ scope, project, want string }{
		{anchors.ScopeProject, "acme", "signature anchor acme/release"},
		{anchors.ScopeProject, "web", "signature anchor web/release"},
		{anchors.ScopeInstallation, "", "signature anchor release (installation)"},
		{anchors.ScopeConfiguration, "", "signature anchor release (configuration)"},
		{anchors.ScopeShipped, "", "signature anchor release (shipped)"},
	} {
		got := anchorSubject(c.scope, c.project, "release")
		if got != c.want || seen[got] {
			t.Errorf("scope %s, project %q: %q, want %q", c.scope, c.project, got, c.want)
		}
		seen[got] = true
	}
	// The registry takes a removal without an entry, which is a shipped anchor's alone: every other scope's carries one (Q-SIG-109500).
	for _, scope := range []string{anchors.ScopeInstallation, anchors.ScopeConfiguration, anchors.ScopeProject} {
		if ev := removedEvent(audit.Actor{}, anchorRow{ID: 7, Scope: scope, Key: "release", Kind: anchors.KindPublicKey}, ""); len(ev.Journal) == 0 {
			t.Errorf("the removal of an anchor of the scope %s carries no journal entry", scope)
		}
	}
	var e AnchorRemovedEntry
	ev := removedEvent(audit.Actor{}, anchorRow{ID: 7, Scope: anchors.ScopeProject, ProjectID: "p-1", Key: "release", Kind: anchors.KindPublicKey}, "acme")
	if err := json.Unmarshal(ev.Journal, &e); err != nil || e.ProjectKey != "acme" || e.ProjectID != "p-1" {
		t.Errorf("the entry of a removal %s, %v: want the project's ID and key", ev.Journal, err)
	}
}

// TestR_SIG_041_TheDetailOfASuspendedAnchorIsOneShortLine: the switch, the first fingerprints with their count and the restrictions of the
// journaled state, never a certificate or a key, in at most 2 KiB.
func TestR_SIG_041_TheDetailOfASuspendedAnchorIsOneShortLine(t *testing.T) {
	s := newSamples(t)
	detail := func(kind string, raw json.RawMessage, on bool) (suspendedAnchor, string) {
		t.Helper()
		line := string(suspendedDetail(readAnchor(kind, raw), on))
		if len(line) > maxDetailBytes || strings.ContainsAny(line, "\r\n") || strings.Contains(line, "BEGIN") {
			t.Errorf("the detail has %d bytes: %s", len(line), line)
		}
		var d suspendedAnchor
		if err := json.Unmarshal([]byte(line), &d); err != nil {
			t.Fatal(err)
		}
		return d, line
	}

	many := make([]anchors.PublicKeyEntry, 32)
	for i := range many {
		many[i] = until(named(publicKeyMaterial(t).PublicKey.Keys[0]), 1)
	}
	raw := s.keys(many...)
	d, line := detail(anchors.KindPublicKey, raw, true)
	if !d.Enabled || d.Kind != anchors.KindPublicKey || len(d.Fingerprints) != 8 || d.FingerprintCount != 32 {
		t.Errorf("32 keys: %s", line)
	}
	first := readAnchor(anchors.KindPublicKey, raw).parsed.Describes[0]
	if f := d.Fingerprints[0]; f.Kind != first.Kind || f.Value != first.Value || f.KeyID != many[0].KeyID || !f.Expires.Equal(*many[0].Expires) {
		t.Errorf("the first key reads %+v", f)
	}

	d, line = detail(anchors.KindCA, s.ca(s.c1, subject("O", "Example"), names("build.example.com")), false)
	if d.Enabled || d.FingerprintCount != 1 || d.Use != anchors.UseCodeSigning || d.Subject["O"] != "Example" ||
		len(d.SubjectAltNames) != 1 || d.SubjectAltNames[0] != "build.example.com" {
		t.Errorf("a CA: %s", line)
	}
	if d, line = detail(anchors.KindSigstore, s.sigstore(nil), true); d.Issuer != "https://ci.example.com" || d.Identity != "https://ci.example.com/a" {
		t.Errorf("a Sigstore identity: %s", line)
	}
	if _, line = detail(anchors.KindPublicKey, s.unread, true); line != `{"enabled":true,"unreadable":true}` {
		t.Errorf("material that does not read: %s", line)
	}

	// A restriction that is longer than the line is cut, at a whole character.
	long := readAnchor(anchors.KindSigstore, s.sigstore(nil))
	long.material.Sigstore.Identity = "https://ci.example.com/" + strings.Repeat("ä", maxDetailBytes)
	cut := suspendedDetail(long, true)
	d = suspendedAnchor{}
	if err := json.Unmarshal(cut, &d); err != nil || len(cut) > maxDetailBytes {
		t.Fatalf("%d bytes, %v", len(cut), err)
	}
	if kept, ok := strings.CutSuffix(d.Identity, "…"); !ok || !strings.HasPrefix(long.material.Sigstore.Identity, kept) || d.Issuer != "https://ci.example.com" {
		t.Errorf("a long identity reads %q of %q", d.Identity, d.Issuer)
	}
}
