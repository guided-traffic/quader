package registry

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The writers of a repository that signs with root keys: what the stub of an upstream like hex.pm (R-HEX-027) and this package's
// tests sign with. Quader's own repositories sign with one RSA key (Build).

// NewKey describes an ECDSA P-256 or P-384 signer as a key of a key list with the status given.
func NewKey(signer crypto.Signer, status KeyStatus) (Key, error) {
	pub, ok := signer.Public().(*ecdsa.PublicKey)
	if !ok {
		return Key{}, errors.New("hex registry: a key of a key list is an ECDSA key")
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		return Key{}, fmt.Errorf("hex registry: %w", err)
	}
	alg, _, ok := ecPublicKey(der)
	if !ok {
		return Key{}, errors.New("hex registry: a key of a key list is a P-256 or a P-384 key")
	}
	return Key{Algorithm: alg, PublicKey: der, Status: status}, nil
}

// sign makes one signatures entry of an ECDSA signer over msg.
func sign(msg []byte, signer crypto.Signer) (Signature, error) {
	k, err := NewKey(signer, KeyActive)
	if err != nil {
		return Signature{}, err
	}
	h := crypto.SHA256
	if k.Algorithm == KeyAlgorithmECDSAP384SHA384 {
		h = crypto.SHA384
	}
	sig, err := signer.Sign(rand.Reader, k.Algorithm.digest(msg), h)
	if err != nil {
		return Signature{}, fmt.Errorf("hex registry: signing: %w", err)
	}
	return Signature{KeyID: keyID(k.PublicKey), Signature: sig}, nil
}

func signAll(msg []byte, signers []crypto.Signer) ([]Signature, error) {
	var out []Signature
	for _, s := range signers {
		sig, err := sign(msg, s)
		if err != nil {
			return nil, err
		}
		out = append(out, sig)
	}
	return out, nil
}

func buildKeyList(prefix string, payload []byte, signers []crypto.Signer) ([]byte, error) {
	sigs, err := signAll(append([]byte(prefix), payload...), signers)
	if err != nil {
		return nil, err
	}
	return Gzip((&SignedKeys{Payload: payload, Signatures: sigs}).Marshal()), nil
}

// Build writes the file keys/intermediate: the list signed by the root keys given.
func (m *IntermediateKeys) Build(roots []crypto.Signer) ([]byte, error) {
	return buildKeyList(prefixIntermediate, m.Marshal(), roots)
}

// Build writes the file keys/signing: the list signed by the intermediate keys given.
func (m *SigningKeys) Build(intermediates []crypto.Signer) ([]byte, error) {
	return buildKeyList(prefixSigning, m.Marshal(), intermediates)
}

// BuildSigned writes a registry file signed by the signing keys given with the resource's prefix and, when rsaKey is not nil, by the
// RSA key in its signature field, as hex.pm signs its files for clients of both kinds.
func BuildSigned(r Resource, payload []byte, rsaKey crypto.Signer, signing []crypto.Signer) ([]byte, error) {
	sigs, err := signAll(append([]byte(r.prefix()), payload...), signing)
	if err != nil {
		return nil, err
	}
	m := &Signed{Payload: payload, Signatures: sigs}
	if rsaKey != nil {
		if m.Signature, err = SignRSA(payload, rsaKey); err != nil {
			return nil, err
		}
	}
	return Gzip(m.Marshal()), nil
}

// BuildFreshness writes the value of the x-hex-freshness header for a payload's hash: one entry per freshness key, each expiring at
// expires (Unix seconds).
func BuildFreshness(hash [32]byte, expires int64, keys []crypto.Signer) (string, error) {
	var entries []string
	for _, k := range keys {
		sig, err := sign(freshnessMessage(expires, hash), k)
		if err != nil {
			return "", err
		}
		entries = append(entries, "expires="+strconv.FormatInt(expires, 10)+"; key="+hex.EncodeToString(sig.KeyID)+
			"; sig="+base64.StdEncoding.EncodeToString(sig.Signature))
	}
	return strings.Join(entries, ", "), nil
}
