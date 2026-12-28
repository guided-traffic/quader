package store

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/journal"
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
	text := func() string {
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
	made = text()
	if err := e.AddUserId("Release two", "", "two@example.com", cfg); err != nil {
		t.Fatal(err)
	}
	return made, text()
}

// anchorObject is an anchor row the replay's decision writes to.
type anchorObject struct {
	AnchorState
	writes int
}

func (a *anchorObject) replay(t *testing.T, kind string, before, after AnchorState) journal.Outcome {
	t.Helper()
	out, detail, err := decideAnchor(a.AnchorState, AnchorUpdatedEntry{Kind: kind, Before: before, After: after}, func(on bool, m json.RawMessage) error {
		a.Enabled, a.Material = on, m
		a.writes++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if (len(detail) > 0) != (out == journal.Suspended) {
		t.Errorf("%s with the detail %s: the after-state is printed for a suspended anchor alone", out, detail)
	}
	return out
}

// TestR_SIG_041_AnAnchorIsInEffectOnlyWithItsMaterial: a journaled update is already in effect for an anchor whose stored material, with
// every member, is within the after-state; an anchor that is off and holds pieces the change removed loses them; every other one is
// suspended. The second pass says what the first left.
func TestR_SIG_041_AnAnchorIsInEffectOnlyWithItsMaterial(t *testing.T) {
	keys := func(ks ...anchors.PublicKeyEntry) json.RawMessage {
		return rawMaterial(t, anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: ks}})
	}
	k := func() anchors.PublicKeyEntry { return publicKeyMaterial(t).PublicKey.Keys[0] }
	until := func(e anchors.PublicKeyEntry, years int) anchors.PublicKeyEntry {
		at := anchorTime.AddDate(years, 0, 0)
		e.Expires = &at
		return e
	}
	k1, k2, k3 := k(), k(), k()
	c1, c2, c3 := caPEM(t), caPEM(t), caPEM(t)
	ca := func(certs string, change func(*anchors.CAMaterial)) json.RawMessage {
		m := &anchors.CAMaterial{Certificates: certs}
		if change != nil {
			change(m)
		}
		return rawMaterial(t, anchors.Material{CA: m})
	}
	names := func(ps ...string) func(*anchors.CAMaterial) {
		return func(m *anchors.CAMaterial) { m.SubjectAltNames = ps }
	}
	org := func(m *anchors.CAMaterial) { m.Subject = map[string]string{"O": "Example"} }
	p1, p1changed := pgpPublic(t)
	p2, _ := pgpPublic(t)
	p3, _ := pgpPublic(t)
	gpg := func(text string) json.RawMessage {
		return rawMaterial(t, anchors.Material{OpenPGP: &anchors.OpenPGPMaterial{Keys: text}})
	}
	root := json.RawMessage(shipped.Release().TrustedRoot)
	var doc any
	if err := json.Unmarshal(root, &doc); err != nil {
		t.Fatal(err)
	}
	spelled := mustRaw(t, doc) // the members in another order, as jsonb gives them back
	identity := func(who string, own json.RawMessage) json.RawMessage {
		m := &anchors.SigstoreMaterial{Issuer: "https://ci.example.com", Identity: who, TrustRoot: anchors.TrustRootPublic}
		if own != nil {
			m.TrustRoot, m.TrustedRoot = anchors.TrustRootOwn, own
		}
		return rawMaterial(t, anchors.Material{Sigstore: m})
	}
	const pub, caKind, pgpKind = anchors.KindPublicKey, anchors.KindCA, anchors.KindOpenPGP
	inEffect, applied, suspended := journal.AlreadyInEffect, journal.Applied, journal.Suspended
	unread := json.RawMessage(`{"publicKey":{"keys":[{"pem":"no key"}]}}`)
	unknown := json.RawMessage(`{"publicKey":{"keys":[` + string(mustRaw(t, k1)) + `]},"limit":{"to":"x"}}`)

	for _, c := range []struct {
		name          string
		kind          string
		on            bool
		stored        json.RawMessage
		before, after json.RawMessage // the entry's, both switched on
		first, second journal.Outcome
		left          json.RawMessage // the material afterwards; nil: as stored
	}{
		{"off, with a removed key", pub, false, keys(k1, k2), keys(k1, k2), keys(k1), applied, inEffect, keys(k1)},
		{"off, within the after-state", pub, false, keys(k1), keys(k1, k2, k3), keys(k1, k2), inEffect, inEffect, nil},
		{"off, with another key than the after-state", pub, false, keys(k1, k3), keys(k1, k2, k3), keys(k1, k2), suspended, suspended, nil},
		{"on, with another key than the after-state", pub, true, keys(k1, k3), keys(k1, k2, k3), keys(k1, k2), suspended, suspended, nil},
		{"off, with a removed key and a key whose expiry was set since", pub, false, keys(k1, k2), keys(k1, k2), keys(until(k1, 1)), suspended, suspended, nil},
		{"on, a key without the after-state's expiry", pub, true, keys(k1), keys(until(k1, 1), k2, k3), keys(until(k1, 1), k2), suspended, suspended, nil},
		{"on, a key that expires earlier", pub, true, keys(until(k1, 1)), keys(until(k1, 2), k2, k3), keys(until(k1, 2), k2), inEffect, inEffect, nil},
		{"on, a certificate without the after-state's names", caKind, true, ca(c1, nil), ca(c1+c2+c3, names("a", "b")), ca(c1+c2, names("a")), suspended, suspended, nil},
		{"on, a certificate with fewer names", caKind, true, ca(c1, names("a")), ca(c1+c2+c3, names("a", "b")), ca(c1+c2, names("a", "b")), inEffect, inEffect, nil},
		{"on, a certificate without the after-state's subject", caKind, true, ca(c1, nil), ca(c1+c2+c3, org), ca(c1+c2, org), suspended, suspended, nil},
		{"on, a certificate with a subject the after-state lacks", caKind, true, ca(c1, org), ca(c1+c2+c3, nil), ca(c1+c2, nil), inEffect, inEffect, nil},
		{"on, a certificate of another use", caKind, true, ca(c1, nil), ca(c1+c2+c3, use(anchors.UseTimestamping)), ca(c1+c2, use(anchors.UseTimestamping)), suspended, suspended, nil},
		{"on, the use that is the default, spelled out", caKind, true, ca(c1, nil), ca(c1+c2+c3, use(anchors.UseCodeSigning)), ca(c1+c2, use(anchors.UseCodeSigning)), inEffect, inEffect, nil},
		{"on, a certificate whose content changed since", pgpKind, true, gpg(p1), gpg(p1changed + p2 + p3), gpg(p1changed + p2), suspended, suspended, nil},
		{"on, an unchanged certificate", pgpKind, true, gpg(p1), gpg(p1 + p2 + p3), gpg(p1 + p2), inEffect, inEffect, nil},
		{"off, another identity", anchors.KindSigstore, false, identity("https://ci.example.com/a", nil), identity("https://ci.example.com/b", root), identity("https://ci.example.com/b", nil), suspended, suspended, nil},
		{"on, an own trust root in another spelling", anchors.KindSigstore, true, identity("https://ci.example.com/a", spelled), identity("https://ci.example.com/a", nil), identity("https://ci.example.com/a", root), inEffect, inEffect, nil},
		{"on, material that does not parse", pub, true, unread, keys(k1, k2, k3), keys(k1, k2), suspended, suspended, nil},
		{"off, material that does not parse", pub, false, unread, keys(k1, k2, k3), keys(k1, k2), suspended, suspended, nil},
		{"on, an after-state that does not parse", pub, true, keys(k1), keys(k1, k2), unread, suspended, suspended, nil},
		{"on, neither parses, both alike", pub, true, unread, keys(k1), unread, suspended, suspended, nil},
		{"on, an after-state with a member that is not known", pub, true, keys(k1), keys(k1, k2), unknown, suspended, suspended, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			before, after := AnchorState{Enabled: true, Material: c.before}, AnchorState{Enabled: true, Material: c.after}
			a := &anchorObject{AnchorState: AnchorState{Enabled: c.on, Material: c.stored}}
			if got := a.replay(t, c.kind, before, after); got != c.first {
				t.Errorf("first pass: %s, want %s", got, c.first)
			}
			if wrote := a.writes > 0; wrote != (c.first != inEffect) {
				t.Errorf("first pass wrote: %v", wrote)
			}
			left := c.left
			if left == nil {
				left = c.stored
			}
			if string(a.Material) != string(left) || a.Enabled != (c.on && c.first == inEffect) {
				t.Errorf("afterwards on %v with %s, want the material %s", a.Enabled, a.Material, left)
			}
			if got := a.replay(t, c.kind, before, after); got != c.second {
				t.Errorf("second pass: %s, want %s", got, c.second)
			}
			if string(a.Material) != string(left) {
				t.Errorf("after the second pass %s, want %s", a.Material, left)
			}
		})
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

// TestR_SIG_041_ASwitchedOffAnchorKeepsNoRemovedKey: an anchor switched off and one of its keys removed later are two entries. After both
// the anchor is off with what the last one left, and a second pass finds both in effect.
func TestR_SIG_041_ASwitchedOffAnchorKeepsNoRemovedKey(t *testing.T) {
	one, two := publicKeyMaterial(t), publicKeyMaterial(t)
	both := anchors.Material{PublicKey: &anchors.PublicKeyMaterial{Keys: append(append([]anchors.PublicKeyEntry{}, one.PublicKey.Keys...), two.PublicKey.Keys...)}}
	state := func(on bool, m anchors.Material) AnchorState {
		return AnchorState{Enabled: on, Material: rawMaterial(t, m)}
	}
	entries := [][2]AnchorState{{state(true, both), state(false, both)}, {state(true, both), state(true, one)}}
	a := &anchorObject{AnchorState: state(true, both)}
	for pass, want := range []journal.Outcome{journal.Applied, journal.AlreadyInEffect} {
		for i, e := range entries {
			if got := a.replay(t, anchors.KindPublicKey, e[0], e[1]); got != want {
				t.Errorf("pass %d, entry %d: %s, want %s", pass+1, i+1, got, want)
			}
		}
		if a.Enabled || string(a.Material) != string(rawMaterial(t, one)) {
			t.Errorf("pass %d: on %v with %s, want off with the key that was kept", pass+1, a.Enabled, a.Material)
		}
	}
}
