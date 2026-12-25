//go:build integration

package signing

import (
	"crypto/ecdsa"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"testing"

	"github.com/youmark/pkcs8"

	"github.com/guided-traffic/quader/internal/signing/signingtest"
)

// fingerprint is the identity's fingerprint of a leaf: the lower-case hex SHA-256 of its DER.
func fingerprint(c *x509.Certificate) string { return fingerprintDER(c.Raw) }

func fingerprintDER(der []byte) string {
	s := sha256.Sum256(der)
	return hex.EncodeToString(s[:])
}

// rsaPair is a code-signing leaf of the CA for the RSA key of 3072 bits of testdata and the key's PEM in PKCS#1, as cert-manager writes
// an RSA key: a pair R-SIG-045 refuses, whatever the key's size (Q-SIG-53).
func rsaPair(t *testing.T, ca *signingtest.CA) (*x509.Certificate, []byte) {
	t.Helper()
	k := signingtest.TestKey(t, signingtest.KeyRSA3072).(*rsa.PrivateKey)
	leaf, _ := ca.Issue(t, signingtest.Leaf{Public: &k.PublicKey})
	return leaf, pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
}

// encryptedKey is a key as openssl pkcs8 -topk8 -v2 aes-256-cbc writes it.
func encryptedKey(t *testing.T, k *ecdsa.PrivateKey, pass string) []byte {
	t.Helper()
	der, err := pkcs8.MarshalPrivateKey(k, []byte(pass), nil)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: der})
}
