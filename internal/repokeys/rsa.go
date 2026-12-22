package repokeys

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // G505: PBKDF2's PRF of an older PKCS#8 file, which the import reads and never writes
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/asn1"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

// KindRSA is the name of the RSA kind: abuild's raw RSA keys, which apk reads (formats/alpine.md R-APK-010).
const KindRSA = "rsa"

func init() { registerKind(rsaKind{}) }

// The bounds of an RSA key (R-APK-010, Q-REPO-658): a generated key has RSAGenerateBits, an imported one RSAMinBits to RSAMaxBits.
const (
	RSAGenerateBits = 4096
	RSAMinBits      = 2048
	RSAMaxBits      = 8192
)

// maxPBKDF2Iterations bounds the work of opening an encrypted PKCS#8 key: OpenSSL writes 2,048 iterations, the bound is what a person
// still waits for, and a larger count is refused before anything is derived (Q-REPO-658).
const maxPBKDF2Iterations = 1_000_000

// pbkdf2Gate lets one passphrase derivation of an RSA import run at a time in the process, as the openpgp kind's Argon2 gate does: a
// burst of imports costs one derivation's CPU at a time, never one per request.
var pbkdf2Gate = make(chan struct{}, 1)

// rsaAlgorithm is the algorithm number the column holds for an RSA key, the number OpenPGP gives RSA, so that the panel names both
// kinds' RSA keys one way.
const rsaAlgorithm = 1

// rsaKind is the kind rsa (R-REPO-080, Q-REPO-658): a generated key is RSA of 4096 bits; an import is a PEM private key in PKCS#1 (`RSA
// PRIVATE KEY`, what abuild-keygen writes) or PKCS#8 (`PRIVATE KEY`, or `ENCRYPTED PRIVATE KEY` under PBES2 with PBKDF2 and AES-CBC) of
// 2048 to 8192 bits. The fingerprint is the SHA-256 of the SubjectPublicKeyInfo in lower-case hexadecimal (what `openssl pkey -pubin
// -outform DER | sha256sum` prints of the key file), the public part the PEM SubjectPublicKeyInfo apk reads from /etc/apk/keys, and the
// key name `<repository key>-<the first 8 hex digits of the key id>.rsa.pub` (formats/alpine.md Q-APK-5). There is no binding time.
type rsaKind struct{}

var rsaFingerprint = regexp.MustCompile(`^[0-9a-f]{64}$`)

func (rsaKind) Name() string { return KindRSA }

func (rsaKind) ValidFingerprint(text string) bool { return rsaFingerprint.MatchString(text) }

func (rsaKind) Generate(owner Owner, created, _ time.Time) (Material, error) {
	key, err := rsa.GenerateKey(rand.Reader, RSAGenerateBits)
	if err != nil {
		return Material{}, err
	}
	return rsaMaterial(owner, key, created)
}

func (rsaKind) Import(owner Owner, text, passphrase []byte, now time.Time) (Material, error) {
	key, err := parseRSAImport(text, passphrase)
	if err != nil {
		return Material{}, fmt.Errorf("%w: %w", ErrRefused, err)
	}
	return rsaMaterial(owner, key, now)
}

// parseRSAImport reads one PEM private key of an import under the kind's rules.
func parseRSAImport(text, passphrase []byte) (*rsa.PrivateKey, error) {
	block, rest := pem.Decode(text)
	if block == nil {
		return nil, errors.New("the text holds no PEM block")
	}
	if extra, _ := pem.Decode(rest); extra != nil {
		return nil, errors.New("the text holds more than one PEM block")
	}
	if _, encrypted := block.Headers["Proc-Type"]; encrypted {
		return nil, errors.New("a PEM block encrypted with Proc-Type headers is not read; encrypt the key as PKCS#8 (openssl pkcs8 -topk8)")
	}
	var parsed any
	var err error
	switch block.Type {
	case "RSA PRIVATE KEY":
		parsed, err = x509.ParsePKCS1PrivateKey(block.Bytes)
	case "PRIVATE KEY":
		parsed, err = x509.ParsePKCS8PrivateKey(block.Bytes)
	case "ENCRYPTED PRIVATE KEY":
		var der []byte
		if der, err = decryptPKCS8(block.Bytes, passphrase); err == nil {
			parsed, err = x509.ParsePKCS8PrivateKey(der)
			clear(der)
		}
	default:
		return nil, fmt.Errorf("a %q block is no RSA private key; give PKCS#1 (RSA PRIVATE KEY) or PKCS#8 (PRIVATE KEY)", block.Type)
	}
	if err != nil {
		return nil, fmt.Errorf("the private key cannot be read: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("the key is %T, not RSA", parsed)
	}
	if bits := key.N.BitLen(); bits < RSAMinBits || bits > RSAMaxBits {
		return nil, fmt.Errorf("the key has %d bits, outside %d to %d", bits, RSAMinBits, RSAMaxBits)
	}
	if err := key.Validate(); err != nil {
		return nil, fmt.Errorf("the key is inconsistent: %w", err)
	}
	return key, nil
}

// The object identifiers of PBES2 (RFC 8018) that the import reads, in dotted form.
const (
	oidPBES2      = "1.2.840.113549.1.5.13"
	oidPBKDF2     = "1.2.840.113549.1.5.12"
	oidHMACSHA1   = "1.2.840.113549.2.7"
	oidHMACSHA256 = "1.2.840.113549.2.9"
	oidHMACSHA512 = "1.2.840.113549.2.11"
	oidAES128CBC  = "2.16.840.1.101.3.4.1.2"
	oidAES192CBC  = "2.16.840.1.101.3.4.1.22"
	oidAES256CBC  = "2.16.840.1.101.3.4.1.42"
)

type encryptedPrivateKeyInfo struct {
	Algorithm     algorithmIdentifier
	EncryptedData []byte
}

type algorithmIdentifier struct {
	Algorithm  asn1.ObjectIdentifier
	Parameters asn1.RawValue `asn1:"optional"`
}

type pbes2Params struct {
	KeyDerivation algorithmIdentifier
	Encryption    algorithmIdentifier
}

type pbkdf2Params struct {
	Salt       []byte
	Iterations int
	KeyLength  int                 `asn1:"optional"`
	PRF        algorithmIdentifier `asn1:"optional"`
}

// decryptPKCS8 opens an EncryptedPrivateKeyInfo of PBES2 with PBKDF2 (HMAC-SHA-1, -256 or -512) and AES-CBC, what `openssl pkcs8
// -topk8` writes. Any other scheme is refused.
func decryptPKCS8(der, passphrase []byte) ([]byte, error) {
	var info encryptedPrivateKeyInfo
	if rest, err := asn1.Unmarshal(der, &info); err != nil || len(rest) > 0 {
		return nil, errors.New("the encrypted key is no EncryptedPrivateKeyInfo")
	}
	if info.Algorithm.Algorithm.String() != oidPBES2 {
		return nil, errors.New("the key is encrypted with another scheme than PBES2")
	}
	var params pbes2Params
	if _, err := asn1.Unmarshal(info.Algorithm.Parameters.FullBytes, &params); err != nil {
		return nil, errors.New("the PBES2 parameters cannot be read")
	}
	if params.KeyDerivation.Algorithm.String() != oidPBKDF2 {
		return nil, errors.New("the key is derived with another function than PBKDF2")
	}
	var kdf pbkdf2Params
	if _, err := asn1.Unmarshal(params.KeyDerivation.Parameters.FullBytes, &kdf); err != nil {
		return nil, errors.New("the PBKDF2 parameters cannot be read")
	}
	if kdf.Iterations < 1 || kdf.Iterations > maxPBKDF2Iterations {
		return nil, fmt.Errorf("the key asks for %d PBKDF2 iterations, outside 1 to %d", kdf.Iterations, maxPBKDF2Iterations)
	}
	var prf func() hash.Hash
	switch p := kdf.PRF.Algorithm; {
	case len(p) == 0, p.String() == oidHMACSHA1:
		prf = sha1.New
	case p.String() == oidHMACSHA256:
		prf = sha256.New
	case p.String() == oidHMACSHA512:
		prf = sha512.New
	default:
		return nil, errors.New("the key's PBKDF2 uses another hash than SHA-1, SHA-256 or SHA-512")
	}
	var keyLen int
	switch params.Encryption.Algorithm.String() {
	case oidAES128CBC:
		keyLen = 16
	case oidAES192CBC:
		keyLen = 24
	case oidAES256CBC:
		keyLen = 32
	default:
		return nil, errors.New("the key is encrypted with another cipher than AES-CBC")
	}
	var iv []byte
	if _, err := asn1.Unmarshal(params.Encryption.Parameters.FullBytes, &iv); err != nil || len(iv) != aes.BlockSize {
		return nil, errors.New("the AES-CBC parameters cannot be read")
	}
	if len(info.EncryptedData) == 0 || len(info.EncryptedData)%aes.BlockSize != 0 {
		return nil, errors.New("the encrypted key is no whole number of AES blocks")
	}
	pbkdf2Gate <- struct{}{}
	k, err := pbkdf2.Key(prf, string(passphrase), kdf.Salt, kdf.Iterations, keyLen)
	<-pbkdf2Gate
	if err != nil {
		return nil, err
	}
	defer clear(k)
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, err
	}
	out := make([]byte, len(info.EncryptedData))
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(out, info.EncryptedData)
	pad := int(out[len(out)-1])
	if pad < 1 || pad > aes.BlockSize || !bytes.Equal(out[len(out)-pad:], bytes.Repeat([]byte{byte(pad)}, pad)) {
		clear(out)
		return nil, errors.New("the passphrase does not open the key")
	}
	return out[:len(out)-pad], nil
}

// rsaMaterial is what the custody stores of an RSA key: the secret as PKCS#8 PEM, the public part as PEM SubjectPublicKeyInfo.
func rsaMaterial(owner Owner, key *rsa.PrivateKey, created time.Time) (Material, error) {
	spki, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return Material{}, err
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return Material{}, err
	}
	defer clear(der)
	sum := sha256.Sum256(spki)
	return Material{
		Fingerprint: hex.EncodeToString(sum[:]), KeyName: RSAKeyName(owner.Key, &key.PublicKey), Algorithm: rsaAlgorithm,
		Bits: key.N.BitLen(), Created: created.UTC(),
		Public: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spki})),
		Secret: pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}),
	}, nil
}

// RSAKeyID is the key id apk's v3 signature block names (formats/alpine.md R-APK-008, R-APK-010): the first 16 bytes of SHA-512 over the
// PKCS#1 RSAPublicKey.
func RSAKeyID(pub *rsa.PublicKey) [16]byte {
	sum := sha512.Sum512(x509.MarshalPKCS1PublicKey(pub))
	var id [16]byte
	copy(id[:], sum[:16])
	return id
}

// RSAKeyName is the file name of a repository's public key (formats/alpine.md R-APK-011, Q-APK-5): `<repository key>-<the first 8 hex
// digits of the key id>.rsa.pub`, at most 81 characters.
func RSAKeyName(repoKey string, pub *rsa.PublicKey) string {
	id := RSAKeyID(pub)
	return repoKey + "-" + hex.EncodeToString(id[:4]) + ".rsa.pub"
}

// RSAKeyIDOf is the key id of a stored RSA public key (PEM SubjectPublicKeyInfo) in lower-case hexadecimal, as the key list shows it
// (R-APK-010); "" for a text that holds no RSA public key.
func RSAKeyIDOf(public string) string {
	block, _ := pem.Decode([]byte(public))
	if block == nil || block.Type != "PUBLIC KEY" {
		return ""
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return ""
	}
	pub, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return ""
	}
	id := RSAKeyID(pub)
	return hex.EncodeToString(id[:])
}

// RSASSHFingerprintOf is the fingerprint of a PEM SubjectPublicKeyInfo as OpenSSH and `mix hex.repo show` print it (formats/hex.md
// R-HEX-006): "SHA256:" and the unpadded Base64 of the SHA-256 of the key's SSH encoding; "" for a text that is no RSA public key.
func RSASSHFingerprintOf(public string) string {
	block, _ := pem.Decode([]byte(public))
	if block == nil || block.Type != "PUBLIC KEY" {
		return ""
	}
	parsed, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return ""
	}
	pub, ok := parsed.(*rsa.PublicKey)
	if !ok {
		return ""
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		return ""
	}
	return ssh.FingerprintSHA256(key)
}

// ParseRSASecret reads the secret of an RSA key as the custody gives it to a build (SigningKey.Secret).
func ParseRSASecret(secret []byte) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode(secret)
	if block == nil || block.Type != "PRIVATE KEY" {
		return nil, errors.New("repokeys: the secret of an RSA key is no PKCS#8 PEM block")
	}
	defer clear(block.Bytes)
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("repokeys: the secret of an RSA key: %w", err)
	}
	key, ok := parsed.(*rsa.PrivateKey)
	if !ok {
		return nil, errors.New("repokeys: the secret of an RSA key holds another key")
	}
	return key, nil
}

// PublicBlock is the served keys' PEM blocks, primary first; apk reads one key per file, which the format serves from each key's
// public part.
func (rsaKind) PublicBlock(publics []string) ([]byte, error) {
	var b strings.Builder
	for _, p := range publics {
		block, _ := pem.Decode([]byte(p))
		if block == nil || block.Type != "PUBLIC KEY" {
			return nil, errors.New("repokeys: a stored RSA public key is no PEM SubjectPublicKeyInfo")
		}
		b.WriteString(p)
	}
	return []byte(b.String()), nil
}
