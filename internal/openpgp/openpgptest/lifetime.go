package openpgptest

import (
	"bytes"
	"crypto"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/clearsign"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// Signer is an upstream's signing key of a test with a lifetime of its own: one that has expired, which no generator of the product makes. It
// signs at any time the test names, also one its key was not valid at.
type Signer struct {
	// Public is the armored public key.
	Public string
	entity *pgp.Entity
}

// SignerOf makes a signing key with the user ID `name <email>`, created at created and valid for lifetime (0: without an end).
func SignerOf(t testing.TB, name, email string, created time.Time, lifetime time.Duration) Signer {
	t.Helper()
	e, err := pgp.NewEntity(name, "", email, &packet.Config{
		Algorithm: packet.PubKeyAlgoEdDSA, Curve: packet.Curve25519, DefaultHash: crypto.SHA512,
		Time: func() time.Time { return created }, KeyLifetimeSecs: uint32(lifetime / time.Second), //nolint:gosec // a test's lifetime of days
	})
	if err != nil {
		t.Fatal(err)
	}
	return Signer{Public: armored(t, pgp.PublicKeyType, func(w *bytes.Buffer) error { return e.Serialize(w) }), entity: e}
}

// PublicOf is the public key of SignerOf alone.
func PublicOf(t testing.TB, name, email string, created time.Time, lifetime time.Duration) string {
	t.Helper()
	return SignerOf(t, name, email, created, lifetime).Public
}

// Detached signs data at a time: an armored detached signature, as a Release.gpg or a repomd.xml.asc.
func (s Signer) Detached(t testing.TB, data []byte, at time.Time) []byte {
	t.Helper()
	pub := s.entity.PrimaryKey
	sig := &packet.Signature{
		Version: 4, SigType: packet.SigTypeBinary, PubKeyAlgo: pub.PubKeyAlgo, Hash: crypto.SHA512, CreationTime: at,
		IssuerKeyId: &pub.KeyId, IssuerFingerprint: pub.Fingerprint,
	}
	h := crypto.SHA512.New()
	_, _ = h.Write(data)
	if err := sig.Sign(h, s.entity.PrivateKey, nil); err != nil {
		t.Fatal(err)
	}
	return []byte(armored(t, pgp.SignatureType, func(w *bytes.Buffer) error { return sig.Serialize(w) }))
}

// Clear signs text at a time as a cleartext message, as an InRelease.
func (s Signer) Clear(t testing.TB, text []byte, at time.Time) []byte {
	t.Helper()
	var buf bytes.Buffer
	w, err := clearsign.Encode(&buf, s.entity.PrivateKey, &packet.Config{DefaultHash: crypto.SHA512, Time: func() time.Time { return at }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(text); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func armored(t testing.TB, kind string, write func(*bytes.Buffer) error) string {
	t.Helper()
	var body, out bytes.Buffer
	if err := write(&body); err != nil {
		t.Fatal(err)
	}
	w, err := armor.Encode(&out, kind, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(body.Bytes()); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return out.String() + "\n"
}
