package openpgptest

import (
	"bytes"
	"crypto"
	"testing"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/armor"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// PublicOf makes a signing key with the user ID `name <email>`, created at created and valid for lifetime (0: without an end), and returns its armored
// public key: the key of an upstream that has expired, which no generator of the product makes.
func PublicOf(t testing.TB, name, email string, created time.Time, lifetime time.Duration) string {
	t.Helper()
	e, err := pgp.NewEntity(name, "", email, &packet.Config{
		Algorithm: packet.PubKeyAlgoEdDSA, Curve: packet.Curve25519, DefaultHash: crypto.SHA512,
		Time: func() time.Time { return created }, KeyLifetimeSecs: uint32(lifetime / time.Second), //nolint:gosec // a test's lifetime of days
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, err := armor.Encode(&buf, pgp.PublicKeyType, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.Serialize(w); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.String() + "\n"
}
