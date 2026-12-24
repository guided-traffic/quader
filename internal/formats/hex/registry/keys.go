package registry

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/subtle"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"slices"
)

// KeyAlgorithm is a key's algorithm. A value this package does not name is kept as its number, and its key is skipped.
type KeyAlgorithm int32

// The algorithms of hex_pb_signed.proto.
const (
	KeyAlgorithmUnspecified     KeyAlgorithm = 0
	KeyAlgorithmECDSAP256SHA256 KeyAlgorithm = 1
	KeyAlgorithmECDSAP384SHA384 KeyAlgorithm = 2
)

// KeyStatus is a key's status in a key list. An absent or unknown status counts as revoked.
type KeyStatus int32

// The statuses of hex_pb_signed.proto.
const (
	KeyStatusUnspecified KeyStatus = 0
	KeyActive            KeyStatus = 1
	KeyRetiring          KeyStatus = 2 // root keys only: still accepted, a client update is coming
	KeyRevoked           KeyStatus = 3
)

// Key is one key of a key list, or a configured root key.
type Key struct {
	Algorithm KeyAlgorithm
	PublicKey []byte // the DER-encoded SubjectPublicKeyInfo
	Status    KeyStatus
	RetiresAt int64 // Unix seconds when a retiring root key stops signing; 0 when the list names none
	Unknown   []byte
}

// SignedKeys is a key list file: an encoded IntermediateKeys or SigningKeys and its signatures.
type SignedKeys struct {
	Payload    []byte
	Signatures []Signature
	Unknown    []byte
}

// SigningKeys is the signing key list of keys/signing: the keys that sign registry files and the freshness header.
type SigningKeys struct {
	Version       uint64
	ExpiresAt     int64 // Unix seconds
	SigningKeys   []Key
	FreshnessKeys []Key
	Unknown       []byte
}

// IntermediateKeys is the intermediate key list of keys/intermediate: the keys that sign the signing key list, and the
// repository's root keys with their status.
type IntermediateKeys struct {
	Version               uint64
	ExpiresAt             int64 // Unix seconds
	IntermediateKeys      []Key
	RootKeys              []Key
	MinSigningKeysVersion uint64 // 0 when the list names none
	Unknown               []byte
}

// The prefixes of the signed bytes (registry-signing-keys.md, "Signed bytes"): each tier and resource has its own, so a signature
// made for one cannot verify for another.
const (
	prefixIntermediate = "hex-registry-intermediate-keys\n"
	prefixSigning      = "hex-registry-signing-keys\n"
	prefixFreshness    = "hex-registry-freshness\n"
)

// Resource is the kind of a registry file, which names the prefix its signing keys sign it with.
type Resource string

// The registry files this package signs and verifies.
const (
	ResourceNames    Resource = "names"
	ResourceVersions Resource = "versions"
	ResourcePackage  Resource = "package"
)

func (r Resource) prefix() string { return "hex-registry-" + string(r) + "\n" }

// The fixed bytes of a DER-encoded SubjectPublicKeyInfo of a P-256 and a P-384 key up to the coordinates of the uncompressed point:
// a key of an algorithm is accepted in this one encoding, because keys are compared by their bytes (hex_registry.erl's
// P256_PUBLIC_KEY and P384_PUBLIC_KEY).
const (
	p256Prefix = "\x30\x59\x30\x13\x06\x07\x2A\x86\x48\xCE\x3D\x02\x01\x06\x08\x2A\x86\x48\xCE\x3D\x03\x01\x07\x03\x42\x00\x04"
	p384Prefix = "\x30\x76\x30\x10\x06\x07\x2A\x86\x48\xCE\x3D\x02\x01\x06\x05\x2B\x81\x04\x00\x22\x03\x62\x00\x04"
)

// ecPublicKey reads a public key of one of the ECDSA algorithms in the accepted encoding, on its curve.
func ecPublicKey(der []byte) (KeyAlgorithm, *ecdsa.PublicKey, bool) {
	var alg KeyAlgorithm
	var curve elliptic.Curve
	switch {
	case len(der) == len(p256Prefix)+64 && bytes.HasPrefix(der, []byte(p256Prefix)):
		alg, curve = KeyAlgorithmECDSAP256SHA256, elliptic.P256()
	case len(der) == len(p384Prefix)+96 && bytes.HasPrefix(der, []byte(p384Prefix)):
		alg, curve = KeyAlgorithmECDSAP384SHA384, elliptic.P384()
	default:
		return 0, nil, false
	}
	k, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return 0, nil, false
	}
	pub, ok := k.(*ecdsa.PublicKey)
	if !ok || pub.Curve != curve {
		return 0, nil, false
	}
	return alg, pub, true
}

// digest is the hash an algorithm signs.
func (a KeyAlgorithm) digest(msg []byte) []byte {
	if a == KeyAlgorithmECDSAP384SHA384 {
		s := sha512.Sum384(msg)
		return s[:]
	}
	s := sha256.Sum256(msg)
	return s[:]
}

// RootKeys are the root keys a repository is configured with: hex.pm's by the preset (Q-HEX-21), or an upstream's of its own.
type RootKeys struct {
	Keys       []Key  // each a P-256 or P-384 key, status KeyActive
	Threshold  int    // how many different trusted root keys must sign the intermediate key list, at least 1
	MinVersion uint64 // the lowest version of the intermediate key list accepted
}

// ParseRootKeys reads every PEM block of text as a root key: a SubjectPublicKeyInfo of a P-256 or a P-384 key in the encoding the
// specification gives, as hex_repo.erl's root_key/1 does. Anything else is an error.
func ParseRootKeys(text []byte) ([]Key, error) {
	var keys []Key
	for {
		var block *pem.Block
		block, text = pem.Decode(text)
		if block == nil {
			break
		}
		alg, _, ok := ecPublicKey(block.Bytes)
		if block.Type != "PUBLIC KEY" || !ok {
			return nil, fmt.Errorf("hex registry: root key %d is no P-256 or P-384 public key", len(keys)+1)
		}
		keys = append(keys, Key{Algorithm: alg, PublicKey: block.Bytes, Status: KeyActive})
	}
	if len(bytes.TrimSpace(text)) > 0 || len(keys) == 0 {
		return nil, errors.New("hex registry: the root keys are no list of PEM public keys")
	}
	return keys, nil
}

// keyID is the SHA-256 of a key's public key, which names it in a signature and a freshness entry.
func keyID(der []byte) []byte {
	s := sha256.Sum256(der)
	return s[:]
}

// validSignature reports whether a signature entry is one of the key over msg (registry-signing-keys.md, "Valid signature entry").
func validSignature(msg []byte, s Signature, k Key) bool {
	if k.Algorithm != KeyAlgorithmECDSAP256SHA256 && k.Algorithm != KeyAlgorithmECDSAP384SHA384 {
		return false
	}
	if !sameBytes(s.KeyID, keyID(k.PublicKey)) {
		return false
	}
	alg, pub, ok := ecPublicKey(k.PublicKey)
	if !ok || alg != k.Algorithm {
		return false
	}
	return ecdsa.VerifyASN1(pub, alg.digest(msg), s.Signature)
}

// signedBy reports whether one of the keys has a valid entry among sigs; a message with more than 16 entries is signed by none.
func signedBy(msg []byte, sigs []Signature, keys []Key) bool {
	if len(sigs) > maxSignatures {
		return false
	}
	for _, k := range keys {
		for _, s := range sigs {
			if validSignature(msg, s, k) {
				return true
			}
		}
	}
	return false
}

// signers counts the different keys among keys with a valid entry among sigs: two entries of one key count once, and so does a
// key listed twice.
func signers(msg []byte, sigs []Signature, keys []Key) int {
	var seen [][]byte
	n := 0
	for _, k := range keys {
		if containsKey(seen, k.PublicKey) {
			continue
		}
		seen = append(seen, k.PublicKey)
		same := slices.DeleteFunc(slices.Clone(keys), func(o Key) bool { return !sameBytes(o.PublicKey, k.PublicKey) })
		if signedBy(msg, sigs, same) {
			n++
		}
	}
	return n
}

// usable returns the keys whose status is KeyActive: an intermediate, signing or freshness key.
func usable(keys []Key) []Key {
	return slices.DeleteFunc(slices.Clone(keys), func(k Key) bool { return k.Status != KeyActive })
}

// usableRoot reports whether a root key's status lets it sign: KeyActive or KeyRetiring.
func usableRoot(k Key) bool { return k.Status == KeyActive || k.Status == KeyRetiring }

func containsKey(keys [][]byte, k []byte) bool {
	return slices.ContainsFunc(keys, func(b []byte) bool { return sameBytes(b, k) })
}

// sameBytes compares key material in constant time. Public keys, key IDs and signatures are no secrets; the comparison costs nothing
// more and keeps one rule for every comparison of a key (identity-and-authentication.md R-AUTH-023).
func sameBytes(a, b []byte) bool { return subtle.ConstantTimeCompare(a, b) == 1 }

// trustedRootKeys returns the configured root keys that the list does not mark unusable (hex_registry:trusted_root_keys/2); with
// no list, every configured key.
func trustedRootKeys(configured []Key, list *IntermediateKeys) []Key {
	if list == nil {
		return configured
	}
	var revoked [][]byte
	for _, k := range list.RootKeys {
		if !usableRoot(k) {
			revoked = append(revoked, k.PublicKey)
		}
	}
	return slices.DeleteFunc(slices.Clone(configured), func(k Key) bool { return containsKey(revoked, k.PublicKey) })
}

// DecodeSignedKeys reads a decompressed key list file. A file with more than 16 signatures entries is ErrMalformed.
func DecodeSignedKeys(b []byte, lim Limits) (*SignedKeys, error) {
	if countEntries(b, 2, maxSignatures) > maxSignatures {
		return nil, ErrMalformed
	}
	budget := lim.budget()
	m := &SignedKeys{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Payload, err = r.bytesOnce(f)
		case 2:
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

// Marshal writes the message in hex_core's field order.
func (m *SignedKeys) Marshal() []byte {
	b := putBytes(nil, 1, m.Payload)
	for i := range m.Signatures {
		b = putBytes(b, 2, m.Signatures[i].marshal())
	}
	return append(b, m.Unknown...)
}

// DecodeSigningKeys reads a SigningKeys payload.
func DecodeSigningKeys(b []byte, lim Limits) (*SigningKeys, error) {
	budget := lim.budget()
	m := &SigningKeys{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Version, err = r.varintOnce(f)
		case 2:
			var v uint64
			v, err = r.varintOnce(f)
			m.ExpiresAt = int64(v) //nolint:gosec // protobuf's int64 is the varint's 64 bits
		case 3:
			m.SigningKeys, err = appendMessage(f, budget, m.SigningKeys, decodeKey)
		case 4:
			m.FreshnessKeys, err = appendMessage(f, budget, m.FreshnessKeys, decodeKey)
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

// Marshal writes the payload in hex_core's field order.
func (m *SigningKeys) Marshal() []byte {
	b := putVarint(nil, 1, m.Version)
	b = putInt(b, 2, m.ExpiresAt)
	for i := range m.SigningKeys {
		b = putBytes(b, 3, m.SigningKeys[i].marshal())
	}
	for i := range m.FreshnessKeys {
		b = putBytes(b, 4, m.FreshnessKeys[i].marshal())
	}
	return append(b, m.Unknown...)
}

// DecodeIntermediateKeys reads an IntermediateKeys payload.
func DecodeIntermediateKeys(b []byte, lim Limits) (*IntermediateKeys, error) {
	budget := lim.budget()
	m := &IntermediateKeys{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Version, err = r.varintOnce(f)
		case 2:
			var v uint64
			v, err = r.varintOnce(f)
			m.ExpiresAt = int64(v) //nolint:gosec // protobuf's int64 is the varint's 64 bits
		case 3:
			m.IntermediateKeys, err = appendMessage(f, budget, m.IntermediateKeys, decodeKey)
		case 4:
			m.RootKeys, err = appendMessage(f, budget, m.RootKeys, decodeKey)
		case 5:
			m.MinSigningKeysVersion, err = r.varintOnce(f)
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

// Marshal writes the payload in hex_core's field order.
func (m *IntermediateKeys) Marshal() []byte {
	b := putVarint(nil, 1, m.Version)
	b = putInt(b, 2, m.ExpiresAt)
	for i := range m.IntermediateKeys {
		b = putBytes(b, 3, m.IntermediateKeys[i].marshal())
	}
	for i := range m.RootKeys {
		b = putBytes(b, 4, m.RootKeys[i].marshal())
	}
	if m.MinSigningKeysVersion != 0 {
		b = putVarint(b, 5, m.MinSigningKeysVersion)
	}
	return append(b, m.Unknown...)
}

func decodeKey(b []byte, budget *budget) (*Key, error) {
	m := &Key{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		var v uint64
		switch f.num {
		case 1:
			v, err = r.varintOnce(f)
			m.Algorithm = KeyAlgorithm(int32(int64(v))) //nolint:gosec // an enum is the low 32 bits of the varint
		case 2:
			m.PublicKey, err = r.bytesOnce(f)
		case 3:
			v, err = r.varintOnce(f)
			m.Status = KeyStatus(int32(int64(v))) //nolint:gosec // an enum is the low 32 bits of the varint
		case 4:
			v, err = r.varintOnce(f)
			m.RetiresAt = int64(v) //nolint:gosec // protobuf's int64 is the varint's 64 bits
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(2)
}

func (m *Key) marshal() []byte {
	var b []byte
	if m.Algorithm != KeyAlgorithmUnspecified {
		b = putInt(b, 1, int64(m.Algorithm))
	}
	b = putBytes(b, 2, m.PublicKey)
	if m.Status != KeyStatusUnspecified {
		b = putInt(b, 3, int64(m.Status))
	}
	if m.RetiresAt != 0 {
		b = putInt(b, 4, m.RetiresAt)
	}
	return append(b, m.Unknown...)
}
