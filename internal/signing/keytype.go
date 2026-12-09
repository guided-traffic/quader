package signing

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	_ "crypto/sha256" // the hashes Digest takes through crypto.Hash
	_ "crypto/sha512"
	"crypto/x509"
	"fmt"
)

// KeyType is the type of an identity's key (R-SIG-045, Q-SIG-53): the types sigstore's verifier takes for a certificate's key, each with
// the hash it verifies with (github.com/sigstore/sigstore pkg/signature GetDefaultPublicKeyDetails, which sigstore-go's verifier loads).
type KeyType string

// The key types an identity may have (Q-SIG-53, Q-SIG-426).
const (
	KeyECDSAP256 KeyType = "ecdsa-p256"
	KeyECDSAP384 KeyType = "ecdsa-p384"
	KeyRSA2048   KeyType = "rsa-2048"
	KeyRSA3072   KeyType = "rsa-3072"
	KeyRSA4096   KeyType = "rsa-4096"
)

// KeyTypes are the accepted types, in the order a refusal lists them.
func KeyTypes() []KeyType {
	return []KeyType{KeyECDSAP256, KeyECDSAP384, KeyRSA2048, KeyRSA3072, KeyRSA4096}
}

// RequestKeyTypes are the types a key request makes (Q-SIG-425): P-256 by default, P-384 and RSA of 3072 bits behind More options.
func RequestKeyTypes() []KeyType {
	return []KeyType{KeyECDSAP256, KeyECDSAP384, KeyRSA3072}
}

// acceptedText is the list a refusal of a key type names (Q-SIG-427).
const acceptedText = "an identity's key is ECDSA P-256 or P-384, or RSA of 2048, 3072 or 4096 bits"

// Algorithm is the type as a signature's signer names it ("ECDSA P-256", "RSA 3072").
func (t KeyType) Algorithm() string {
	switch t {
	case KeyECDSAP256:
		return "ECDSA P-256"
	case KeyECDSAP384:
		return "ECDSA P-384"
	case KeyRSA2048:
		return "RSA 2048"
	case KeyRSA3072:
		return "RSA 3072"
	case KeyRSA4096:
		return "RSA 4096"
	}
	return ""
}

// Hash is the hash a signature with the type is made over: SHA-384 for P-384, SHA-256 for the rest (RSA with PKCS#1 v1.5).
func (t KeyType) Hash() crypto.Hash {
	if t == KeyECDSAP384 {
		return crypto.SHA384
	}
	return crypto.SHA256
}

// HashName is the hash as a signature's signer names it ("SHA-256").
func (t KeyType) HashName() string {
	if t.Hash() == crypto.SHA384 {
		return "SHA-384"
	}
	return "SHA-256"
}

// SignsNPM reports whether npm's registry signature is made with the type (R-SIG-050): npm's client takes ecdsa-sha2-nistp256 alone.
func (t KeyType) SignsNPM() bool { return t == KeyECDSAP256 }

// Valid reports whether the type is one of KeyTypes.
func (t KeyType) Valid() bool { return t.Algorithm() != "" }

// KeyTypeOf answers the type of a public key, or the refusal of R-SIG-045's first row that names the accepted types (Q-SIG-427).
func KeyTypeOf(pub crypto.PublicKey) (KeyType, error) {
	switch k := pub.(type) {
	case *ecdsa.PublicKey:
		if k == nil {
			return "", refuse(CheckKeyType, "no key")
		}
		switch k.Curve {
		case elliptic.P256():
			return KeyECDSAP256, nil
		case elliptic.P384():
			return KeyECDSAP384, nil
		}
		return "", refuse(CheckKeyType, "the key is ECDSA on %s; %s", k.Curve.Params().Name, acceptedText)
	case *rsa.PublicKey:
		if k == nil {
			return "", refuse(CheckKeyType, "no key")
		}
		switch bits := k.N.BitLen(); bits {
		case 2048:
			return KeyRSA2048, nil
		case 3072:
			return KeyRSA3072, nil
		case 4096:
			return KeyRSA4096, nil
		default:
			return "", refuse(CheckKeyType, "the key is RSA of %d bits; %s", bits, acceptedText)
		}
	case nil:
		return "", refuse(CheckKeyType, "no key")
	}
	return "", refuse(CheckKeyType, "the key is %s; %s", keyName(pub), acceptedText)
}

// KeyTypeOfDER answers the type of a DER SubjectPublicKeyInfo as signing_identities.public_key holds it, "" for one that does not
// parse or is of no accepted type (a row written before the check could not hold one).
func KeyTypeOfDER(der []byte) KeyType {
	pub, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return ""
	}
	t, err := KeyTypeOf(pub)
	if err != nil {
		return ""
	}
	return t
}

// ParseKeyType reads a key request's type (Q-SIG-425): "" is P-256; another value must be one of RequestKeyTypes.
func ParseKeyType(s string) (KeyType, bool) {
	if s == "" {
		return KeyECDSAP256, true
	}
	for _, t := range RequestKeyTypes() {
		if string(t) == s {
			return t, true
		}
	}
	return "", false
}

// NewKey makes an identity's key of a type a request makes (R-SIG-047, Q-SIG-425).
func NewKey(t KeyType) (crypto.Signer, error) {
	var (
		k   crypto.Signer
		err error
	)
	switch t {
	case KeyECDSAP256:
		k, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case KeyECDSAP384:
		k, err = ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	case KeyRSA3072:
		k, err = rsa.GenerateKey(rand.Reader, 3072)
	default:
		return nil, fmt.Errorf("make the signing key: a request makes no key of the type %q", t)
	}
	if err != nil {
		return nil, fmt.Errorf("make the signing key: %w", err)
	}
	return k, nil
}

// Digest is the hash of message with the type's hash, what Sign of the key's crypto.Signer signs with the type's Hash as its options:
// ECDSA as DER, RSA as PKCS#1 v1.5.
func Digest(t KeyType, message []byte) []byte {
	h := t.Hash().New()
	h.Write(message)
	return h.Sum(nil)
}
