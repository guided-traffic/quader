package store

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_SIG_006_AnAPKRemotesUpstreamKeysAreReadOneByOne: the PEM keys of apk.upstreamKeys reach the integrity check as public keys
// (Q-SIG-515): an Alpine key as SubjectPublicKeyInfo, the same key as PKCS #1, and an OpenWrt-style ECDSA P-256 key, each by the SHA-256
// of its SubjectPublicKeyInfo; a private key's block, a block that does not parse and an empty text name none and leave the others.
// Microseconds; one embedded RSA key and one P-256 key the test makes.
func TestR_SIG_006_AnAPKRemotesUpstreamKeysAreReadOneByOne(t *testing.T) {
	alpine := alpinekeys.Keys()[0].PEM
	block, _ := pem.Decode(alpine)
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	pkcs1 := pem.EncodeToMemory(&pem.Block{Type: "RSA PUBLIC KEY", Bytes: x509.MarshalPKCS1PublicKey(pub.(*rsa.PublicKey))})
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ecDER, err := x509.MarshalPKIXPublicKey(&ec.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join([]string{
		string(alpine),
		string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: []byte("not shown")})),
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: []byte("no key")})),
		string(pkcs1),
		string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ecDER})),
	}, "\n")
	got := pemKeys(text)
	if len(got) != 3 {
		t.Fatalf("%d keys read, want 3 (the RSA key twice, the P-256 key once): %+v", len(got), got)
	}
	if got[0].SHA256 != got[1].SHA256 {
		t.Errorf("the RSA key as PKCS #1 reads as %s, as SubjectPublicKeyInfo as %s", got[1].SHA256, got[0].SHA256)
	}
	if _, ok := got[2].Key.(*ecdsa.PublicKey); !ok {
		t.Errorf("the third key is a %T, want the P-256 key", got[2].Key)
	}
	if got := pemKeys(""); got != nil {
		t.Errorf("an empty apk.upstreamKeys names %+v", got)
	}
}

// TestR_SIG_006_AnRPMRemotesUpstreamKeysAreReadAsDebiansAre: the armored keys of rpm.upstreamKeys, as of deb.upstreamKeys, reach the
// integrity check by the rules of an OpenPGP anchor (Q-SIG-515); a text that does not parse names none. Microseconds; one RSA public key
// of a few kilobytes.
func TestR_SIG_006_AnRPMRemotesUpstreamKeysAreReadAsDebiansAre(t *testing.T) {
	got := armoredKeys(string(openpgptest.RSAPublicArmored(t)))
	if len(got) != 1 || !strings.EqualFold(got[0].Fingerprint, openpgptest.RSAFingerprint) {
		t.Fatalf("keys read: %+v, want the one RSA key %s", got, openpgptest.RSAFingerprint)
	}
	// A key file as it is published (Q-RPM-1870): the text around the block and a key no anchor takes leave the other keys.
	dsa, err := os.ReadFile("../../openpgp/testdata/dsa1024.asc")
	if err != nil {
		t.Fatal(err)
	}
	got = armoredKeys("pub   vendor\n" + string(dsa) + string(openpgptest.RSAPublicArmored(t)))
	if len(got) != 1 || !strings.EqualFold(got[0].Fingerprint, openpgptest.RSAFingerprint) {
		t.Errorf("keys of a published file: %+v, want the one RSA key", got)
	}
	for _, text := range []string{"", "not a key"} {
		if got := armoredKeys(text); got != nil {
			t.Errorf("keys of %q: %+v, want none", text, got)
		}
	}
}
