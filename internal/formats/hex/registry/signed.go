package registry

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The messages of hex_core 0.22.0's proto/hex_pb_signed.proto.

// Signed is a registry file: the payload, the RSA signature of a repository with one key, and the signatures of the signing keys
// of a repository with root keys.
type Signed struct {
	Payload    []byte
	Signature  []byte // nil when the file carries none
	Signatures []Signature
	Unknown    []byte
}

// Signature is one signature of a key named by the SHA-256 of its DER-encoded SubjectPublicKeyInfo.
type Signature struct {
	KeyID     []byte
	Signature []byte // the DER-encoded Ecdsa-Sig-Value for the ECDSA algorithms
	Unknown   []byte
}

// DecodeSigned reads a decompressed registry file. A file with more than 16 signatures entries is ErrMalformed before any is
// read (hex_registry.erl's check_signature_entries).
func DecodeSigned(b []byte, lim Limits) (*Signed, error) {
	if countEntries(b, 3, maxSignatures) > maxSignatures {
		return nil, ErrMalformed
	}
	budget := lim.budget()
	m := &Signed{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Payload, err = r.bytesOnce(f)
		case 2:
			m.Signature, err = r.bytesOnce(f)
		case 3:
			m.Signatures, err = appendMessage(f, budget, m.Signatures, decodeSignature)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1)
}

func decodeSignature(b []byte, budget *budget) (*Signature, error) {
	m := &Signature{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.KeyID, err = r.bytesOnce(f)
		case 2:
			m.Signature, err = r.bytesOnce(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1, 2)
}

// Marshal writes the message in hex_core's field order.
func (m *Signed) Marshal() []byte {
	b := putBytes(nil, 1, m.Payload)
	if m.Signature != nil {
		b = putBytes(b, 2, m.Signature)
	}
	for i := range m.Signatures {
		b = putBytes(b, 3, m.Signatures[i].marshal())
	}
	return append(b, m.Unknown...)
}

func (m *Signature) marshal() []byte {
	b := putBytes(nil, 1, m.KeyID)
	b = putBytes(b, 2, m.Signature)
	return append(b, m.Unknown...)
}

// Unpack decompresses a registry file within lim.Bytes and decodes its Signed message.
func Unpack(file []byte, lim Limits) (*Signed, error) {
	b, err := gunzip(file, lim)
	if err != nil {
		return nil, err
	}
	return DecodeSigned(b, lim)
}

// Build writes a registry file of one key (Q-HEX-3): the payload, its RSA signature by key, gzipped. It is what a client
// configured with the key's public part verifies (R-HEX-004, R-HEX-006).
func Build(payload []byte, key crypto.Signer) ([]byte, error) {
	sig, err := SignRSA(payload, key)
	if err != nil {
		return nil, err
	}
	return File(payload, sig), nil
}

// File writes a registry file of one key from the payload and its RSA signature (SignRSA), gzipped: what Build writes, for a caller
// whose signature the data port made (Q-ARCH-1503).
func File(payload, sig []byte) []byte {
	return Gzip((&Signed{Payload: payload, Signature: sig}).Marshal())
}

// SignRSA signs the payload's SHA-512 with RSA PKCS#1 v1.5, as hex_registry:sign/2 does with public_key:sign(Payload, sha512, Key).
// The key must be an RSA key.
func SignRSA(payload []byte, key crypto.Signer) ([]byte, error) {
	if _, ok := key.Public().(*rsa.PublicKey); !ok {
		return nil, errors.New("hex registry: the signing key is no RSA key")
	}
	sum := sha512.Sum512(payload)
	sig, err := key.Sign(rand.Reader, sum[:], crypto.SHA512)
	if err != nil {
		return nil, fmt.Errorf("hex registry: signing: %w", err)
	}
	return sig, nil
}

// VerifyRSA checks the file's RSA signature with a repository's one public key and returns its payload. A file without a
// signature, or with one of another key or payload, is ErrBadSignature. Its signatures entries are not read: a client configured
// with one key reads only this field (registry-v2.md, "Signing").
func (m *Signed) VerifyRSA(pub *rsa.PublicKey) ([]byte, error) {
	if m.Signature == nil {
		return nil, ErrBadSignature
	}
	sum := sha512.Sum512(m.Payload)
	if rsa.VerifyPKCS1v15(pub, crypto.SHA512, sum[:], m.Signature) != nil {
		return nil, ErrBadSignature
	}
	return m.Payload, nil
}

// OpenRSA unpacks a registry file of a repository with one key and returns its verified payload. A file that is no gzip stream or
// does not decode is ErrBadSignature, as a client reports it; a file past lim.Bytes keeps untrusted's TooLarge error, and
// the refusal of lim.Charge is answered as it is.
func OpenRSA(file []byte, pub *rsa.PublicKey, lim Limits) ([]byte, error) {
	b, err := gunzip(file, lim)
	if err != nil {
		if untrusted.IsTooLarge(err) || lim.Refused() != nil {
			return nil, err
		}
		return nil, ErrBadSignature
	}
	m, err := DecodeSigned(b, lim)
	if err != nil {
		if refused := lim.Refused(); refused != nil {
			return nil, refused
		}
		return nil, ErrBadSignature
	}
	return m.VerifyRSA(pub)
}

// ParseRSAPublicKey reads a repository's public key as Mix's --public-key and rebar3's repo_public_key take it: one PEM block, a
// SubjectPublicKeyInfo (PUBLIC KEY) or a PKCS#1 key (RSA PUBLIC KEY).
func ParseRSAPublicKey(text []byte) (*rsa.PublicKey, error) {
	block, _ := pem.Decode(text)
	if block == nil {
		return nil, errors.New("hex registry: the public key is no PEM block")
	}
	switch block.Type {
	case "PUBLIC KEY":
		k, err := x509.ParsePKIXPublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("hex registry: the public key: %w", err)
		}
		pub, ok := k.(*rsa.PublicKey)
		if !ok {
			return nil, errors.New("hex registry: the public key is no RSA key")
		}
		return pub, nil
	case "RSA PUBLIC KEY":
		pub, err := x509.ParsePKCS1PublicKey(block.Bytes)
		if err != nil {
			return nil, fmt.Errorf("hex registry: the public key: %w", err)
		}
		return pub, nil
	}
	return nil, fmt.Errorf("hex registry: a PEM block %q is no public key", block.Type)
}
