package repokeys

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

var testOwner = Owner{Project: "team", Key: "alpine-local"}

func rsaKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pkcs1(k *rsa.PrivateKey) []byte {
	return pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(k)})
}

// encryptedPKCS8 writes k as `openssl pkcs8 -topk8 -v2 aes-256-cbc -v2prf hmacWithSHA256` does: PBES2, PBKDF2 with HMAC-SHA-256 and
// AES-256-CBC.
func encryptedPKCS8(t *testing.T, k crypto.PrivateKey, passphrase string, iterations int) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	salt, iv := make([]byte, 16), make([]byte, aes.BlockSize)
	_, _ = rand.Read(salt)
	_, _ = rand.Read(iv)
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, iterations, 32)
	if err != nil {
		t.Fatal(err)
	}
	pad := aes.BlockSize - len(der)%aes.BlockSize
	plain := append(der, []byte(strings.Repeat(string(rune(pad)), pad))...)
	block, _ := aes.NewCipher(key)
	enc := make([]byte, len(plain))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(enc, plain)
	must := func(b []byte, err error) []byte {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	prf := must(asn1.Marshal(algorithmIdentifier{Algorithm: oidOf(oidHMACSHA256), Parameters: asn1.NullRawValue}))
	var prfID algorithmIdentifier
	if _, err := asn1.Unmarshal(prf, &prfID); err != nil {
		t.Fatal(err)
	}
	kdf := must(asn1.Marshal(pbkdf2Params{Salt: salt, Iterations: iterations, KeyLength: 32, PRF: prfID}))
	ivDER := must(asn1.Marshal(iv))
	params := must(asn1.Marshal(pbes2Params{
		KeyDerivation: algorithmIdentifier{Algorithm: oidOf(oidPBKDF2), Parameters: asn1.RawValue{FullBytes: kdf}},
		Encryption:    algorithmIdentifier{Algorithm: oidOf(oidAES256CBC), Parameters: asn1.RawValue{FullBytes: ivDER}},
	}))
	out := must(asn1.Marshal(encryptedPrivateKeyInfo{
		Algorithm: algorithmIdentifier{Algorithm: oidOf(oidPBES2), Parameters: asn1.RawValue{FullBytes: params}}, EncryptedData: enc,
	}))
	return pem.EncodeToMemory(&pem.Block{Type: "ENCRYPTED PRIVATE KEY", Bytes: out})
}

// TestR_APK_010_AGeneratedKeySignsWhatItsPublicPartVerifies generates the key of a repository: RSA of 4096 bits whose stored secret
// signs what the served public key verifies, named and fingerprinted as R-APK-010 and R-APK-011 say.
func TestR_APK_010_AGeneratedKeySignsWhatItsPublicPartVerifies(t *testing.T) {
	kind, ok := KindOf(KindRSA)
	if !ok {
		t.Fatal("the kind rsa is not registered")
	}
	now := time.Now()
	m, err := kind.Generate(testOwner, now.Add(-time.Hour), now)
	if err != nil {
		t.Fatal(err)
	}
	if m.Bits != RSAGenerateBits || m.Algorithm != 1 || !m.BoundSince.IsZero() || !kind.ValidFingerprint(m.Fingerprint) {
		t.Errorf("material %d bits, algorithm %d, bound %v, fingerprint %q", m.Bits, m.Algorithm, m.BoundSince, m.Fingerprint)
	}
	if !regexp.MustCompile(`^alpine-local-[0-9a-f]{8}\.rsa\.pub$`).MatchString(m.KeyName) {
		t.Errorf("key name %q", m.KeyName)
	}
	priv, err := ParseRSASecret(m.Secret)
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode([]byte(m.Public))
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte("an index member"))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	if err := rsa.VerifyPKCS1v15(pub.(*rsa.PublicKey), crypto.SHA256, sum[:], sig); err != nil {
		t.Errorf("the served public key does not verify the stored secret's signature: %v", err)
	}
	spki := sha256.Sum256(block.Bytes)
	if m.Fingerprint != hex.EncodeToString(spki[:]) {
		t.Errorf("fingerprint %s is not the SHA-256 of the SubjectPublicKeyInfo", m.Fingerprint)
	}
	if got, err := kind.PublicBlock([]string{m.Public}); err != nil || string(got) != m.Public {
		t.Errorf("public block %q, %v", got, err)
	}
}

// TestR_APK_010_TheImportTakesRSAKeysOfTheRulesAndRefusesTheRest imports keys as a person gives them: PKCS#1, PKCS#8 and encrypted
// PKCS#8 RSA keys of 2048 bits are taken; a DSA key, an EC key, a 1024-bit RSA key, a wrong passphrase and an unbounded PBKDF2 count
// are refused with ErrRefused.
func TestR_APK_010_TheImportTakesRSAKeysOfTheRulesAndRefusesTheRest(t *testing.T) {
	kind, _ := KindOf(KindRSA)
	k := rsaKey(t, 2048)
	plain8, err := x509.MarshalPKCS8PrivateKey(k)
	if err != nil {
		t.Fatal(err)
	}
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ec8, err := x509.MarshalPKCS8PrivateKey(ec)
	if err != nil {
		t.Fatal(err)
	}
	passphrase := "pass" + "phrase-of-the-test"
	taken := map[string]struct {
		text       []byte
		passphrase string
	}{
		"PKCS#1":           {pkcs1(k), ""},
		"PKCS#8":           {pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: plain8}), ""},
		"encrypted PKCS#8": {encryptedPKCS8(t, k, passphrase, 2048), passphrase},
	}
	for name, c := range taken {
		m, err := kind.Import(testOwner, c.text, []byte(c.passphrase), time.Now())
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if m.Bits != 2048 || m.KeyName != RSAKeyName(testOwner.Key, &k.PublicKey) {
			t.Errorf("%s: %d bits, key name %q", name, m.Bits, m.KeyName)
		}
	}
	refused := map[string]struct {
		text       []byte
		passphrase string
	}{
		"a DSA key":             {pem.EncodeToMemory(&pem.Block{Type: "DSA PRIVATE KEY", Bytes: []byte{0x30, 0}}), ""},
		"an EC key":             {pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: ec8}), ""},
		"a 1024-bit RSA key":    {pkcs1(rsaKey(t, 1024)), ""},
		"a wrong passphrase":    {encryptedPKCS8(t, k, passphrase, 2048), "another"},
		"an unbounded PBKDF2":   {encryptedPKCS8(t, k, passphrase, maxPBKDF2Iterations+1), passphrase},
		"two PEM blocks":        {append(pkcs1(k), pkcs1(k)...), ""},
		"no PEM block":          {[]byte("not a key"), ""},
		"a Proc-Type PEM block": {pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Headers: map[string]string{"Proc-Type": "4,ENCRYPTED"}, Bytes: []byte{0}}), ""},
	}
	for name, c := range refused {
		if _, err := kind.Import(testOwner, c.text, []byte(c.passphrase), time.Now()); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: %v, want ErrRefused", name, err)
		}
	}
}

// TestR_APK_010_TheKeyIDIsTheOneApkPrints reads the test key of the v3 index fixture: its key id is the one `apk adbdump` printed for
// the fixture's signature (internal/formats/apk/adb/testdata/keyids.txt), also as the key list reads it from the stored PEM, and a
// repository key of 64 characters gives a key file name of 81 characters.
func TestR_APK_010_TheKeyIDIsTheOneApkPrints(t *testing.T) {
	raw, err := os.ReadFile("../formats/apk/adb/testdata/test-rsa.pub")
	if err != nil {
		t.Fatal(err)
	}
	ids, err := os.ReadFile("../formats/apk/adb/testdata/keyids.txt")
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(raw)
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	id := RSAKeyID(pub.(*rsa.PublicKey))
	if want := hex.EncodeToString(id[:]); !strings.Contains(string(ids), "rsa: # sig v00 h04 "+want) {
		t.Errorf("key id %s is not the one apk printed:\n%s", want, ids)
	}
	if name := RSAKeyName(strings.Repeat("a", 64), pub.(*rsa.PublicKey)); len(name) != 81 {
		t.Errorf("key name of a 64-character repository key: %d characters", len(name))
	}
	// The key list shows the same id of the stored public key (Q-API-610); a text that is no RSA public key has none.
	if got := RSAKeyIDOf(string(raw)); got != hex.EncodeToString(id[:]) {
		t.Errorf("RSAKeyIDOf = %q, want %x", got, id)
	}
	if got := RSAKeyIDOf("not a key"); got != "" {
		t.Errorf("RSAKeyIDOf of no key = %q", got)
	}
}

// oidOf parses a dotted object identifier of rsa.go.
func oidOf(dotted string) asn1.ObjectIdentifier {
	var id asn1.ObjectIdentifier
	for part := range strings.SplitSeq(dotted, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			panic(err)
		}
		id = append(id, n)
	}
	return id
}

// TestR_HEX_006_TheFingerprintIsTheOneMixPrints: the fingerprint of hex.pm's public key (internal/formats/hex/registry/testdata) in the
// form `mix hex.repo show` prints, which is OpenSSH's: the value `ssh-keygen -lf` printed of the same key on 2026-12-22, OpenSSH 10.
// A text that is no RSA public key has none. Microseconds.
func TestR_HEX_006_TheFingerprintIsTheOneMixPrints(t *testing.T) {
	raw, err := os.ReadFile("../formats/hex/registry/testdata/public_key.pem")
	if err != nil {
		t.Fatal(err)
	}
	if got, want := RSASSHFingerprintOf(string(raw)), "SHA256:O1LOYhHFW4kcrblKAxROaDEzLD8bn1seWbe5tq8TRsk"; got != want {
		t.Errorf("RSASSHFingerprintOf = %q, want %q", got, want)
	}
	if got := RSASSHFingerprintOf("not a key"); got != "" {
		t.Errorf("RSASSHFingerprintOf of no key = %q", got)
	}
}
