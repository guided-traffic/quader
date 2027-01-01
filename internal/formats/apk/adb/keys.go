package adb

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"strings"
)

// The bounds of a set of upstream keys (formats/alpine.md R-APK-016): 1 to 32 keys in at most 256 KiB of PEM, RSA keys of 2048
// to 8192 bits.
const (
	MaxKeys      = 32
	MaxKeysBytes = 256 << 10
	MinRSABits   = 2048
	// maxRSABits bounds the work of a verification with a pasted key; apk's own keys are 4096 bits.
	maxRSABits = 8192
)

// ErrWeakKey is the error of [ParsePublicKeys] for an RSA key below MinRSABits: a key too weak to trust.
var ErrWeakKey = errors.New("too weak to trust")

// The algorithms a key of the set is shown with.
const (
	AlgorithmRSA      = "RSA"
	AlgorithmECDSA256 = "ECDSA P-256"
)

// PublicKey is one key of a set of upstream keys: the key, its key id (KeyID), its algorithm and its size in bits.
type PublicKey struct {
	Key       crypto.PublicKey
	ID        [16]byte
	Algorithm string
	Bits      int
}

// ParsePublicKeys reads a set of upstream keys (R-APK-016, Q-APK-23): PEM blocks `PUBLIC KEY` (SubjectPublicKeyInfo) or `RSA PUBLIC
// KEY` (PKCS#1), 1 to MaxKeys of them in at most MaxKeysBytes, each RSA of MinRSABits to maxRSABits or ECDSA P-256, nothing but white space
// between and around them. A private key, a block of another type, a key of another kind or curve, or a key twice is an error whose
// text names the block and the reason, in words for the 422 invalid_value of a save; a key too weak to trust is an [ErrWeakKey].
func ParsePublicKeys(text []byte) ([]PublicKey, error) {
	if len(text) > MaxKeysBytes {
		return nil, fmt.Errorf("the keys are %d bytes; at most %d", len(text), MaxKeysBytes)
	}
	var out []PublicKey
	rest := text
	for n := 1; ; n++ {
		block, after := pem.Decode(rest)
		if block == nil {
			if len(bytes.TrimSpace(rest)) > 0 {
				return nil, fmt.Errorf("block %d is no PEM block", n)
			}
			break
		}
		if pre := rest[:len(rest)-len(after)]; !bytes.HasPrefix(bytes.TrimLeft(pre, " \t\r\n"), []byte("-----BEGIN ")) {
			return nil, fmt.Errorf("text stands before block %d", n)
		}
		rest = after
		if len(out) == MaxKeys {
			return nil, fmt.Errorf("more than %d keys", MaxKeys)
		}
		k, err := parseBlock(block)
		if err != nil {
			return nil, fmt.Errorf("block %d: %w", n, err)
		}
		for _, have := range out {
			if have.ID == k.ID {
				return nil, fmt.Errorf("block %d: the key is listed twice", n)
			}
		}
		out = append(out, k)
	}
	if len(out) == 0 {
		return nil, errors.New("no key: paste the upstream's public keys as PEM")
	}
	return out, nil
}

func parseBlock(b *pem.Block) (PublicKey, error) {
	var pub crypto.PublicKey
	switch {
	case strings.Contains(b.Type, "PRIVATE KEY"):
		return PublicKey{}, errors.New("it is a private key; paste the public key only, and replace the private key if it was shared")
	case b.Type == "PUBLIC KEY":
		k, err := x509.ParsePKIXPublicKey(b.Bytes)
		if err != nil {
			return PublicKey{}, errors.New("it is no SubjectPublicKeyInfo")
		}
		pub = k
	case b.Type == "RSA PUBLIC KEY":
		k, err := x509.ParsePKCS1PublicKey(b.Bytes)
		if err != nil {
			return PublicKey{}, errors.New("it is no PKCS #1 RSA public key")
		}
		pub = k
	default:
		return PublicKey{}, fmt.Errorf("a PEM block %q is no public key", b.Type)
	}
	out := PublicKey{Key: pub}
	switch k := pub.(type) {
	case *rsa.PublicKey:
		out.Algorithm, out.Bits = AlgorithmRSA, k.N.BitLen()
		switch {
		case out.Bits < MinRSABits:
			return PublicKey{}, fmt.Errorf("an RSA key of %d bits is %w; 2048 to 8192 bits are taken", out.Bits, ErrWeakKey)
		case out.Bits > maxRSABits:
			return PublicKey{}, fmt.Errorf("an RSA key of %d bits; 2048 to 8192 bits are taken", out.Bits)
		}
	case *ecdsa.PublicKey:
		if k.Curve != elliptic.P256() {
			return PublicKey{}, errors.New("an ECDSA key of the curve " + k.Curve.Params().Name + "; only P-256 is taken")
		}
		out.Algorithm, out.Bits = AlgorithmECDSA256, 256
	default:
		return PublicKey{}, fmt.Errorf("a key of the kind %T; RSA and ECDSA P-256 are taken", pub)
	}
	id, err := KeyID(pub)
	if err != nil {
		return PublicKey{}, err
	}
	out.ID = id
	return out, nil
}
