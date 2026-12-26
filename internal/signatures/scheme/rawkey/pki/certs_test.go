package pki

import (
	"crypto"
	"crypto/dsa" //nolint:staticcheck // a DSA key is refused as weak
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"math/big"
	"testing"

	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
)

// TestR_SIG_006_AKeyIsWeakOnlyWhenItIsAndElseNamed: a short RSA key and DSA are weak_algorithm, a curve or a kind Quader does not read is
// version_unsupported and named, the keys it takes have no refusal. Unit, milliseconds, no RSA key is generated.
func TestR_SIG_006_AKeyIsWeakOnlyWhenItIsAndElseNamed(t *testing.T) {
	curve := func(c elliptic.Curve) crypto.PublicKey {
		k, err := ecdsa.GenerateKey(c, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return k.Public()
	}
	modulus := func(bits uint) crypto.PublicKey {
		return &rsa.PublicKey{N: new(big.Int).Lsh(big.NewInt(1), bits-1), E: 65537}
	}
	ml, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	x, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ed, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name           string
		key            crypto.PublicKey
		reason, detail string
	}{
		{"P-256", curve(elliptic.P256()), "", ""},
		{"P-384", curve(elliptic.P384()), "", ""},
		{"P-521", curve(elliptic.P521()), "", ""},
		{"Ed25519", ed, "", ""},
		{"RSA 2048", modulus(2048), "", ""},
		{"RSA 1024", modulus(1024), signatures.ReasonWeakAlgorithm, "an RSA key of 1024 bits is below 2048"},
		{"RSA 16384", modulus(16384), signatures.ReasonLimitsExceeded, "an RSA key of 16384 bits is above 8192"},
		{"DSA", &dsa.PublicKey{}, signatures.ReasonWeakAlgorithm, "a DSA key"},
		{"P-224", curve(elliptic.P224()), signatures.ReasonVersionUnsupported, "an ECDSA key on the curve P-224, which Quader does not read"},
		{"ML-DSA-65", ml.PublicKey(), signatures.ReasonVersionUnsupported, "a key of a kind Quader does not read (ML-DSA-65)"},
		{"X25519", x.PublicKey(), signatures.ReasonVersionUnsupported, "a key of a kind Quader does not read (X25519)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := CheckKey(tc.key, scheme.DefaultLimits())
			var r *Refusal
			if tc.reason == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			if !errors.As(err, &r) || r.Reason != tc.reason || r.Detail != tc.detail {
				t.Fatalf("%v, want %s: %s", err, tc.reason, tc.detail)
			}
		})
	}
}
