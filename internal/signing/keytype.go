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

// The key types an identity may have (Q-SIG-53).
const (
	KeyECDSAP256 KeyType = "ecdsa-p256"
	KeyECDSAP384 KeyType = "ecdsa-p384"
)

// KeyTypes are the types an identity's key may have, brought or made by a key request (Q-SIG-425), the default first.
func KeyTypes() []KeyType { return []KeyType{KeyECDSAP256, KeyECDSAP384} }

// What a refusal of a key type says (Q-SIG-427): the accepted types, and for an RSA key that the rule is not the CA's.
const (
	acceptedText = "an identity's key is ECDSA P-256 or P-384"
	caMayBeRSA   = ", and only this key: the CA that issues its certificate may have an RSA key"
)

// Algorithm is the type as a signature's signer names it ("ECDSA P-256").
func (t KeyType) Algorithm() string {
	switch t {
	case KeyECDSAP256:
		return "ECDSA P-256"
	case KeyECDSAP384:
		return "ECDSA P-384"
	}
	return ""
}

// Hash is the hash a signature with the type is made over: SHA-384 for P-384, SHA-256 for P-256.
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
		return "", refuse(CheckKeyType, "the key is RSA of %d bits; %s%s", k.N.BitLen(), acceptedText, caMayBeRSA)
	case nil:
		return "", refuse(CheckKeyType, "no key")
	}
	return "", refuse(CheckKeyType, "the key is %s; %s", keyName(pub), acceptedText)
}

// KeyTypeOfDER answers the type of a DER SubjectPublicKeyInfo as signing_identities.public_key holds it, "" for one that does not
// parse or is of no accepted type.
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

// ParseKeyType reads a key request's type (Q-SIG-425): "" is P-256; another value must be one of KeyTypes.
func ParseKeyType(s string) (KeyType, bool) {
	if s == "" {
		return KeyECDSAP256, true
	}
	for _, t := range KeyTypes() {
		if string(t) == s {
			return t, true
		}
	}
	return "", false
}

// NewKey makes an identity's key of one of KeyTypes (R-SIG-047, Q-SIG-425).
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
	default:
		return nil, fmt.Errorf("make the signing key: Quader makes no key of the type %q", t)
	}
	if err != nil {
		return nil, fmt.Errorf("make the signing key: %w", err)
	}
	return k, nil
}

// Digest is the hash of message with the type's hash, what Sign of the key's crypto.Signer signs with the type's Hash as its options, as
// DER.
func Digest(t KeyType, message []byte) []byte {
	h := t.Hash().New()
	h.Write(message)
	return h.Sum(nil)
}
