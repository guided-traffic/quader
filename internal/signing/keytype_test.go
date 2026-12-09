package signing_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/signing"
	"github.com/guided-traffic/quader/internal/signing/signingtest"
)

// rsaPublic is an RSA public key of the given size, without a private key: a type is read from the modulus's length alone.
func rsaPublic(bits int) *rsa.PublicKey {
	return &rsa.PublicKey{N: new(big.Int).SetBit(big.NewInt(1), bits-1, 1), E: 65537}
}

// TestR_SIG_045_TheKeyTypesAreTheOnesSigstoresVerifierTakes: ECDSA P-256 and P-384 and RSA of 2048, 3072 and 4096 bits are read as their
// type with the hash sigstore's verifier takes for it (SHA-384 for P-384, SHA-256 for the rest, sigstore v1.11.1
// GetDefaultPublicKeyDetails); npm signs with P-256 alone; RSA of 1024 bits, P-521, Ed25519 and no key are refused with the list of the
// accepted types (Q-SIG-427). The type of the stored DER is the same. Unit, milliseconds, the keys of signingtest's testdata.
func TestR_SIG_045_TheKeyTypesAreTheOnesSigstoresVerifierTakes(t *testing.T) {
	p521, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		pub       crypto.PublicKey
		want      signing.KeyType
		hash      crypto.Hash
		algorithm string
	}{
		{signingtest.Key(t).Public(), signing.KeyECDSAP256, crypto.SHA256, "ECDSA P-256"},
		{signingtest.TestKey(t, signingtest.KeyP384).Public(), signing.KeyECDSAP384, crypto.SHA384, "ECDSA P-384"},
		{rsaPublic(2048), signing.KeyRSA2048, crypto.SHA256, "RSA 2048"},
		{signingtest.TestKey(t, signingtest.KeyRSA3072).Public(), signing.KeyRSA3072, crypto.SHA256, "RSA 3072"},
		{rsaPublic(4096), signing.KeyRSA4096, crypto.SHA256, "RSA 4096"},
	} {
		got, err := signing.KeyTypeOf(c.pub)
		if err != nil || got != c.want || got.Hash() != c.hash || got.Algorithm() != c.algorithm || got.SignsNPM() != (c.want == signing.KeyECDSAP256) {
			t.Errorf("%s: %q %v", c.want, got, err)
		}
		der, err := x509.MarshalPKIXPublicKey(c.pub)
		if err != nil || signing.KeyTypeOfDER(der) != c.want {
			t.Errorf("%s: the DER reads as %q (%v)", c.want, signing.KeyTypeOfDER(der), err)
		}
	}
	for name, pub := range map[string]crypto.PublicKey{
		"RSA of 1024 bits": signingtest.TestKey(t, signingtest.KeyRSA1024).Public(),
		"RSA of 8192 bits": rsaPublic(8192),
		"P-521":            p521.Public(),
		"Ed25519":          signingtest.TestKey(t, signingtest.KeyEd25519).Public(),
		"no key":           nil,
	} {
		_, err := signing.KeyTypeOf(pub)
		r := signing.RefusalOf(err)
		if r == nil || r.Check != signing.CheckKeyType {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if pub != nil && !strings.Contains(r.Detail, "ECDSA P-256 or P-384, or RSA of 2048, 3072 or 4096 bits") {
			t.Errorf("%s: the refusal does not list the accepted types: %s", name, r.Detail)
		}
	}
}

// TestR_SIG_047_AKeyRequestPerTypeAsksForItsKey: a request for each type a request makes (Q-SIG-425) parses, is signed with the hash of
// the key's type, and the CA's certificate for it passes R-SIG-045 with that type; the request's type defaults to P-256, and a type a
// request does not make (RSA of 2048 or 4096 bits, Q-SIG-426) is refused. Unit, milliseconds: P-256 is made, P-384 and RSA 3072 are the
// keys of signingtest's testdata.
func TestR_SIG_047_AKeyRequestPerTypeAsksForItsKey(t *testing.T) {
	p256, err := signing.NewKey(signing.KeyECDSAP256)
	if err != nil {
		t.Fatal(err)
	}
	ca := signingtest.NewCA(t, "Example")
	for _, c := range []struct {
		key  crypto.Signer
		want signing.KeyType
		alg  x509.SignatureAlgorithm
	}{
		{p256, signing.KeyECDSAP256, x509.ECDSAWithSHA256},
		{signingtest.TestKey(t, signingtest.KeyP384), signing.KeyECDSAP384, x509.ECDSAWithSHA384},
		{signingtest.TestKey(t, signingtest.KeyRSA3072), signing.KeyRSA3072, x509.SHA256WithRSA},
	} {
		req, err := signing.KeyRequest{KeyType: c.want}.Normalized("https://quader.example.com")
		if err != nil || req.KeyType != c.want {
			t.Fatalf("%s: %v %q", c.want, err, req.KeyType)
		}
		csrPEM, err := signing.CertificateRequest(c.key, req)
		if err != nil {
			t.Fatalf("%s: %v", c.want, err)
		}
		b, _ := pem.Decode([]byte(csrPEM))
		csr, err := x509.ParseCertificateRequest(b.Bytes)
		if err != nil || csr.CheckSignature() != nil || csr.SignatureAlgorithm != c.alg {
			t.Errorf("%s: the request %v, signed with %v", c.want, err, csr.SignatureAlgorithm)
			continue
		}
		chain, err := signing.ParseChain(ca.ChainPEM(ca.IssueRequest(t, csrPEM)), ca.RootPEM())
		if err != nil {
			t.Fatal(err)
		}
		if checked, err := chain.Check(c.key.Public(), time.Now()); err != nil || checked.KeyType != c.want {
			t.Errorf("%s: the CA's certificate %v, the type %q", c.want, err, checked.KeyType)
		}
	}
	for _, s := range []string{"rsa-2048", "rsa-4096", "ed25519"} {
		if _, ok := signing.ParseKeyType(s); ok {
			t.Errorf("a request makes %s", s)
		}
		if _, err := signing.NewKey(signing.KeyType(s)); err == nil {
			t.Errorf("NewKey made %s", s)
		}
	}
	if kt, ok := signing.ParseKeyType(""); !ok || kt != signing.KeyECDSAP256 {
		t.Errorf("the default type is %q", kt)
	}
}
