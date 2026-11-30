package signing_test

import (
	"crypto"
	"crypto/x509/pkix"
	"encoding/asn1"
	"encoding/pem"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/youmark/pkcs8"

	"github.com/guided-traffic/quader/internal/signing"
	"github.com/guided-traffic/quader/internal/signing/signingtest"
)

// The ASN.1 of an encrypted PKCS#8 key, for the test to rewrite the cost its derivation names.
type (
	testKeyInfo struct {
		Algorithm pkix.AlgorithmIdentifier
		Data      []byte
	}
	testPBES2 struct {
		KDF    pkix.AlgorithmIdentifier
		Scheme pkix.AlgorithmIdentifier
	}
	testPBKDF2 struct {
		Salt       []byte
		Iterations int
		PRF        pkix.AlgorithmIdentifier `asn1:"optional"`
	}
	testScrypt struct {
		Salt    []byte
		N, R, P int
	}
)

// withDerivation rewrites the parameters of an encrypted PKCS#8 key's derivation with edit, which receives a pointer to them.
func withDerivation[P any](t *testing.T, pemKey []byte, edit func(*P)) []byte {
	t.Helper()
	b, _ := pem.Decode(pemKey)
	var info testKeyInfo
	var p2 testPBES2
	var kdf P
	if _, err := asn1.Unmarshal(b.Bytes, &info); err != nil {
		t.Fatal(err)
	}
	if _, err := asn1.Unmarshal(info.Algorithm.Parameters.FullBytes, &p2); err != nil {
		t.Fatal(err)
	}
	if _, err := asn1.Unmarshal(p2.KDF.Parameters.FullBytes, &kdf); err != nil {
		t.Fatal(err)
	}
	edit(&kdf)
	raw, err := asn1.Marshal(kdf)
	if err != nil {
		t.Fatal(err)
	}
	p2.KDF.Parameters = asn1.RawValue{FullBytes: raw}
	if raw, err = asn1.Marshal(p2); err != nil {
		t.Fatal(err)
	}
	info.Algorithm.Parameters = asn1.RawValue{FullBytes: raw}
	der, err := asn1.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: der})
}

// TestR_SIG_047_AnEncryptedKeyWhoseDerivationCostsMoreThanTheBoundsIsRefusedBeforeItRuns: an encrypted PKCS#8 key names its own
// derivation cost; PBKDF2 and scrypt within the bounds open with the passphrase, a cost above them is refused with the reason before
// the derivation runs, even with the right passphrase.
func TestR_SIG_047_AnEncryptedKeyWhoseDerivationCostsMoreThanTheBoundsIsRefusedBeforeItRuns(t *testing.T) {
	k := signingtest.Key(t)
	pbkdf2Key, err := pkcs8.MarshalPrivateKey(k, []byte("pass"), &pkcs8.Opts{
		Cipher: pkcs8.AES256CBC, KDFOpts: pkcs8.PBKDF2Opts{SaltSize: 8, IterationCount: 2048, HMACHash: crypto.SHA256},
	})
	if err != nil {
		t.Fatal(err)
	}
	scryptKey, err := pkcs8.MarshalPrivateKey(k, []byte("pass"), &pkcs8.Opts{
		Cipher: pkcs8.AES256CBC, KDFOpts: pkcs8.ScryptOpts{SaltSize: 16, CostParameter: 1 << 10, BlockSize: 8, ParallelizationParameter: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	pbkdf2PEM := pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: pbkdf2Key})
	scryptPEM := pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: scryptKey})
	for name, in := range map[string][]byte{"PBKDF2": pbkdf2PEM, "scrypt": scryptPEM} {
		if _, err := signing.ParseKey(in, []byte("pass")); err != nil {
			t.Errorf("%s within the bounds: %v", name, err)
		}
	}
	for name, c := range map[string]struct {
		in   []byte
		want string
	}{
		"2^31-1 PBKDF2 iterations": {withDerivation(t, pbkdf2PEM, func(p *testPBKDF2) { p.Iterations = 1<<31 - 1 }), "2147483647 PBKDF2 iterations"},
		"scrypt of 16 GiB":         {withDerivation(t, scryptPEM, func(p *testScrypt) { p.N = 1 << 24 }), "N 16777216, r 8"},
		"scrypt with r 2^30":       {withDerivation(t, scryptPEM, func(p *testScrypt) { p.R = 1 << 30 }), "r 1073741824"},
		"scrypt with p 64":         {withDerivation(t, scryptPEM, func(p *testScrypt) { p.P = 64 }), "p 64"},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		start := time.Now()
		_, err := signing.ParseKey(c.in, []byte("pass"))
		took := time.Since(start)
		runtime.ReadMemStats(&after)
		r := signing.RefusalOf(err)
		if r == nil || r.Check != signing.CheckMalformed || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
		if grown := after.TotalAlloc - before.TotalAlloc; grown > 16<<20 || took > 5*time.Second {
			t.Errorf("%s: the refusal allocated %d bytes and took %s", name, grown, took)
		}
	}
}
