package repokeys

import (
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
)

// signer is an opened key as a format's code may hold it (R-REPO-080, Q-ARCH-1503): it shows its public part and signs, and nothing
// else. It is no key type, so no type assertion of the crypto.Signer a port hands out reaches the private numbers, and the key itself
// lives only in the closure, which reflection does not open either.
type signer struct {
	public crypto.PublicKey
	sign   func(rand io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error)
}

// Public is the key's public part.
func (s *signer) Public() crypto.PublicKey { return s.public }

// Sign signs digest as the key's own Sign does.
func (s *signer) Sign(rand io.Reader, digest []byte, opts crypto.SignerOpts) ([]byte, error) {
	return s.sign(rand, digest, opts)
}

// Opaque wraps an opened key so that its holder can sign with it and read its public part, and nothing else (Q-ARCH-1503): the value a
// data port hands to a format whose own writer takes a crypto.Signer (apk's indexes). The result is no *rsa.PrivateKey,
// *ecdsa.PrivateKey or ed25519.PrivateKey, whatever k is. A nil k is nil.
func Opaque(k crypto.Signer) crypto.Signer {
	if k == nil {
		return nil
	}
	return &signer{public: k.Public(), sign: k.Sign}
}

// OpenRSASigner reads the secret of an RSA key as the custody gives it to a build (SigningKey.Secret) and returns it as an [Opaque]
// signer. The secret is cleared, whatever the outcome.
func OpenRSASigner(secret []byte) (crypto.Signer, error) {
	defer clear(secret)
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
	return Opaque(key), nil
}
