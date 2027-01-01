package adb

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"strings"
	"testing"
)

// TestR_APK_016_TheUpstreamKeysAreCheckedOnSave: a set of upstream keys parses when each block is an RSA key of 2048 to 8192 bits or an
// ECDSA P-256 key, as SubjectPublicKeyInfo or PKCS #1, and every other text is refused with its reason: a private key, a block of
// another type, another curve or kind, a short or a long RSA key, text around the blocks, a key twice, no key. Only the short key is an
// [ErrWeakKey]. Milliseconds; one generated key per kind.
func TestR_APK_016_TheUpstreamKeysAreCheckedOnSave(t *testing.T) {
	read := func(name string) string {
		b, err := os.ReadFile("testdata/" + name)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	rsaPEM, ecPEM, owrt := read("test-rsa.pub"), read("test-ecdsa.pub"), read("openwrt-25.12.pem")
	keys, err := ParsePublicKeys([]byte(rsaPEM + "\n" + ecPEM + owrt))
	if err != nil || len(keys) != 3 {
		t.Fatalf("three valid keys: %d keys, %v", len(keys), err)
	}
	if keys[0].Algorithm != AlgorithmRSA || keys[1].Algorithm != AlgorithmECDSA256 || keys[1].Bits != 256 {
		t.Errorf("the kinds = %s %d, %s %d", keys[0].Algorithm, keys[0].Bits, keys[1].Algorithm, keys[1].Bits)
	}
	// The key ids the fixtures' signature blocks name (testdata/keyids.txt).
	if a, b := hex.EncodeToString(keys[0].ID[:]), hex.EncodeToString(keys[1].ID[:]); a != "a5356d6ca9a7e09f7aaf78b099e71f49" || b != "6d9974b30b55bf793765891027b7c7a7" {
		t.Errorf("the key ids = %s, %s", a, b)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 1024) //nolint:gosec // G403: the short key the check refuses
	if err != nil {
		t.Fatal(err)
	}
	p384, _ := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	edPub, _, _ := ed25519.GenerateKey(rand.Reader)
	pkix := func(k any) string {
		der, err := x509.MarshalPKIXPublicKey(k)
		if err != nil {
			t.Fatal(err)
		}
		return string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der}))
	}
	pkcs1 := string(pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(&rsaKey.PublicKey)}))
	private := string(pem.EncodeToMemory(&pem.Block{Type: "RSA " + "PRIVATE KEY", Bytes: []byte{1}}))
	// ofBits is an RSA key of that many bits: only the size is judged, no key here signs.
	ofBits := func(bits int) *rsa.PublicKey {
		return &rsa.PublicKey{N: new(big.Int).SetBit(big.NewInt(1), bits-1, 1), E: 65537}
	}
	if k, err := ParsePublicKeys([]byte(pkix(ofBits(8192)))); err != nil || k[0].Bits != 8192 {
		t.Errorf("an RSA key of 8192 bits: %v", err)
	}
	for name, c := range map[string]struct{ text, reason string }{
		"no key":            {"", "no key"},
		"a private key":     {private, "private key"},
		"a certificate":     {string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte{1}})), "is no public key"},
		"a short RSA key":   {pkcs1, "1024 bits"},
		"a long RSA key":    {pkix(ofBits(8193)), "an RSA key of 8193 bits; 2048 to 8192 bits are taken"},
		"a P-384 key":       {pkix(&p384.PublicKey), "P-384"},
		"an Ed25519 key":    {pkix(edPub), "ed25519"},
		"text before":       {"keys:\n" + rsaPEM, "text stands before block 1"},
		"text after":        {rsaPEM + "trailing", "block 2 is no PEM block"},
		"a key twice":       {rsaPEM + rsaPEM, "listed twice"},
		"more than 256 KiB": {strings.Repeat(" ", MaxKeysBytes+1), "at most"},
	} {
		if _, err := ParsePublicKeys([]byte(c.text)); err == nil || !strings.Contains(err.Error(), c.reason) {
			t.Errorf("%s: %v, want an error naming %q", name, err, c.reason)
		} else if weak := name == "a short RSA key"; errors.Is(err, ErrWeakKey) != weak {
			t.Errorf("%s: %v, a weak key: want %v", name, err, weak)
		}
	}
}
