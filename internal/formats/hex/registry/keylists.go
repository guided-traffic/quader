package registry

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"time"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The longest a key list may stay valid from the time it is checked, and so the longest a freshness entry may (registry-signing-keys.md,
// "Too far ahead").
const (
	signingKeysMaxValidity      = 60 * 24 * 60 * 60
	intermediateKeysMaxValidity = 400 * 24 * 60 * 60
	freshnessMaxValidity        = signingKeysMaxValidity
	// listsMaxAge is how long stored key lists are used before they are fetched again (registry-signing-keys.md, "Verifying a
	// registry file").
	listsMaxAge = 24 * time.Hour
)

// KeyListFiles are the files keys/intermediate and keys/signing as the repository serves them, gzipped.
type KeyListFiles struct {
	Intermediate []byte
	Signing      []byte
}

// KeyLists are a repository's key lists, checked from the root keys down: what a registry file and its freshness are verified with.
type KeyLists struct {
	Files        KeyListFiles // the files as served: what a caller stores and hands to UpdateKeyLists and LoadKeyLists again
	Intermediate *IntermediateKeys
	Signing      *SigningKeys
}

// UpdateInfo is what an update learned beside the lists.
type UpdateInfo struct {
	// Revoked is set when a key usable in the stored lists is not usable in the new ones: files cached under the old lists are
	// dropped.
	Revoked bool
	// RootKeysRetiring is set when the new intermediate key list marks no configured root key KeyActive: the configured keys
	// need a replacement.
	RootKeysRetiring bool
	// RetiresAt is the latest RetiresAt of the configured root keys the list marks KeyRetiring, or 0.
	RetiresAt int64
}

// keyList is a key list file decoded.
type keyList struct {
	payload      []byte
	signatures   []Signature
	intermediate *IntermediateKeys // for keys/intermediate
	signing      *SigningKeys      // for keys/signing
}

func (l *keyList) version() uint64 {
	if l.intermediate != nil {
		return l.intermediate.Version
	}
	return l.signing.Version
}

func (l *keyList) expiresAt() int64 {
	if l.intermediate != nil {
		return l.intermediate.ExpiresAt
	}
	return l.signing.ExpiresAt
}

// decodeKeyList reads a key list file within its 64 KiB. A file that cannot be read, or whose intermediate key list names a root key
// of an ECDSA algorithm in another encoding, is ErrUntrustedKeyList (hex_registry.erl's decode_key_list).
func decodeKeyList(file []byte, intermediate bool) (*keyList, error) {
	lim := DefaultLimits()
	b, err := Gunzip(file, keyListBytes)
	if err != nil {
		return nil, ErrUntrustedKeyList
	}
	sk, err := DecodeSignedKeys(b, lim)
	if err != nil {
		return nil, ErrUntrustedKeyList
	}
	l := &keyList{payload: sk.Payload, signatures: sk.Signatures}
	if !intermediate {
		if l.signing, err = DecodeSigningKeys(sk.Payload, lim); err != nil {
			return nil, ErrUntrustedKeyList
		}
		return l, nil
	}
	if l.intermediate, err = DecodeIntermediateKeys(sk.Payload, lim); err != nil {
		return nil, ErrUntrustedKeyList
	}
	for _, k := range l.intermediate.RootKeys {
		if k.Algorithm == KeyAlgorithmECDSAP256SHA256 || k.Algorithm == KeyAlgorithmECDSAP384SHA384 {
			if alg, _, ok := ecPublicKey(k.PublicKey); !ok || alg != k.Algorithm {
				return nil, ErrUntrustedKeyList
			}
		}
	}
	return l, nil
}

func (l *keyList) signers(prefix string, keys []Key) int {
	return signers(append([]byte(prefix), l.payload...), l.signatures, keys)
}

func (l *keyList) signedBy(prefix string, keys []Key) bool {
	return signedBy(append([]byte(prefix), l.payload...), l.signatures, keys)
}

// checkRoot refuses a configuration no list could pass: no root key, or a threshold below 1, which would accept a list no root key
// signed.
func (root RootKeys) check() error {
	if len(root.Keys) == 0 || root.Threshold < 1 {
		return errors.New("hex registry: root keys need at least one key and a threshold of at least 1")
	}
	return nil
}

// storedLists is what a caller stored, decoded: an intermediate key list that cannot be read makes both none, a signing key list that
// cannot be read is not used.
type storedLists struct {
	intermediate *keyList
	signing      *keyList
}

func decodeStored(files *KeyListFiles) *storedLists {
	if files == nil {
		return nil
	}
	in, err := decodeKeyList(files.Intermediate, true)
	if err != nil {
		return nil
	}
	s := &storedLists{intermediate: in}
	if sg, err := decodeKeyList(files.Signing, false); err == nil {
		s.signing = sg
	}
	return s
}

// UpdateKeyLists checks the key lists a remote fetched against the ones it stored (nil for none) and returns the lists to store, as
// hex_registry:update_key_lists/3 does (registry-signing-keys.md, "Key list update"). Stored lists whose intermediate key list is
// below root.MinVersion are outdated: their versions are not compared, and the root keys they revoke stay revoked. An error is
// ErrUntrustedKeyList, ErrKeyListRollback, ErrKeyListConflict or an *ExpiryError; the stored lists then stay as they were.
func UpdateKeyLists(fetched KeyListFiles, stored *KeyListFiles, root RootKeys, now time.Time) (*KeyLists, UpdateInfo, error) {
	if err := root.check(); err != nil {
		return nil, UpdateInfo{}, err
	}
	decoded := decodeStored(stored)
	current := decoded
	if current != nil && current.intermediate.intermediate.Version < root.MinVersion {
		current = nil
	}
	var storedRoot *IntermediateKeys
	if decoded != nil {
		storedRoot = decoded.intermediate.intermediate
	}
	in, err := newestIntermediate(fetched.Intermediate, current, storedRoot, root, now.Unix())
	if err != nil {
		return nil, UpdateInfo{}, err
	}
	sg, err := newestSigning(fetched.Signing, current, in.intermediate, now.Unix())
	if err != nil {
		return nil, UpdateInfo{}, err
	}
	info := retiring(root.Keys, in.intermediate)
	info.Revoked = revoked(decoded, in.intermediate, sg.signing)
	return &KeyLists{Files: fetched, Intermediate: in.intermediate, Signing: sg.signing}, info, nil
}

// CheckIntermediate checks a fetched keys/intermediate alone against the stored lists (nil for none), as UpdateKeyLists does its first
// half: a caller that stores the two files one after the other checks the signing key list with CheckSigning once this one is stored.
// Stored lists the configured root keys did not sign are another repository's or another configuration's, and say nothing about this
// one's versions.
func CheckIntermediate(file []byte, stored *KeyListFiles, root RootKeys, now time.Time) error {
	if err := root.check(); err != nil {
		return err
	}
	current := decodeStored(stored)
	if current != nil && current.intermediate.signers(prefixIntermediate,
		trustedRootKeys(root.Keys, current.intermediate.intermediate)) < root.Threshold {
		current = nil
	}
	var storedRoot *IntermediateKeys
	if current != nil {
		storedRoot = current.intermediate.intermediate
		if storedRoot.Version < root.MinVersion {
			current = nil
		}
	}
	_, err := newestIntermediate(file, current, storedRoot, root, now.Unix())
	return err
}

// CheckSigning checks a fetched keys/signing against the stored lists, whose intermediate key list is the one it must be signed under:
// that list is checked from the root keys down first, as LoadKeyLists checks it, and a stored signing key list it still covers is the
// version the new one is held to.
func CheckSigning(file []byte, stored KeyListFiles, root RootKeys, now time.Time) error {
	if err := root.check(); err != nil {
		return err
	}
	in, err := loadIntermediate(stored.Intermediate, root, now.Unix())
	if err != nil {
		return err
	}
	_, err = newestSigning(file, decodeStored(&stored), in.intermediate, now.Unix())
	return err
}

func newestIntermediate(file []byte, current *storedLists, storedRoot *IntermediateKeys, root RootKeys, now int64) (*keyList, error) {
	l, err := decodeKeyList(file, true)
	if err != nil {
		return nil, err
	}
	trusted := trustedRootKeys(trustedRootKeys(root.Keys, storedRoot), l.intermediate)
	if l.signers(prefixIntermediate, trusted) < root.Threshold {
		return nil, ErrUntrustedKeyList
	}
	v := l.version()
	if current == nil {
		if v < root.MinVersion {
			return nil, ErrKeyListRollback
		}
	} else {
		sv := current.intermediate.version()
		if v < sv {
			return nil, ErrKeyListRollback
		}
		if v == sv && !bytes.Equal(l.payload, current.intermediate.payload) {
			return nil, ErrKeyListConflict
		}
	}
	if !keepsRevoked(root.Keys, storedRoot, l.intermediate) {
		return nil, ErrUntrustedKeyList
	}
	return l, checkExpiry(l.expiresAt(), now, intermediateKeysMaxValidity)
}

func newestSigning(file []byte, current *storedLists, in *IntermediateKeys, now int64) (*keyList, error) {
	l, err := decodeKeyList(file, false)
	if err != nil {
		return nil, err
	}
	keys := usable(in.IntermediateKeys)
	if !l.signedBy(prefixSigning, keys) {
		return nil, ErrUntrustedKeyList
	}
	if l.version() < in.MinSigningKeysVersion {
		return nil, ErrKeyListRollback
	}
	// A stored signing key list counts only when a usable intermediate key of the new list signed it.
	if current != nil && current.signing != nil && current.signing.signedBy(prefixSigning, keys) {
		sv := current.signing.version()
		if l.version() < sv {
			return nil, ErrKeyListRollback
		}
		if l.version() == sv && !bytes.Equal(l.payload, current.signing.payload) {
			return nil, ErrKeyListConflict
		}
	}
	return l, checkExpiry(l.expiresAt(), now, signingKeysMaxValidity)
}

func checkExpiry(at, now, maxValidity int64) error {
	if at <= now {
		return expiry(ErrKeyListExpired, at)
	}
	if at > now+maxValidity {
		return expiry(ErrKeyListExpiryTooFar, at)
	}
	return nil
}

// keepsRevoked reports whether the new list still marks unusable every configured root key the stored list marks so: a list that
// left one out, or listed it as usable, would make the key trusted again.
func keepsRevoked(configured []Key, stored, list *IntermediateKeys) bool {
	if stored == nil {
		return true
	}
	var conf [][]byte
	for _, k := range configured {
		conf = append(conf, k.PublicKey)
	}
	revokedIn := func(l *IntermediateKeys) [][]byte {
		var out [][]byte
		for _, k := range l.RootKeys {
			if !usableRoot(k) && containsKey(conf, k.PublicKey) {
				out = append(out, k.PublicKey)
			}
		}
		return out
	}
	now := revokedIn(list)
	for _, k := range revokedIn(stored) {
		if !containsKey(now, k) {
			return false
		}
	}
	return true
}

// usableKeys lists the keys usable in the lists by tier, as hex_registry.erl's usable_public_keys/2 does.
func usableKeys(in *IntermediateKeys, sg *SigningKeys) [][]byte {
	var out [][]byte
	tag := func(tier byte, k []byte) []byte { return append([]byte{tier}, k...) }
	for _, k := range in.RootKeys {
		if usableRoot(k) {
			out = append(out, tag('r', k.PublicKey))
		}
	}
	for _, k := range usable(in.IntermediateKeys) {
		out = append(out, tag('i', k.PublicKey))
	}
	if sg != nil {
		for _, k := range usable(sg.SigningKeys) {
			out = append(out, tag('s', k.PublicKey))
		}
	}
	return out
}

func revoked(stored *storedLists, in *IntermediateKeys, sg *SigningKeys) bool {
	if stored == nil {
		return false
	}
	var storedSigning *SigningKeys
	if stored.signing != nil {
		storedSigning = stored.signing.signing
	}
	now := usableKeys(in, sg)
	for _, k := range usableKeys(stored.intermediate.intermediate, storedSigning) {
		if !containsKey(now, k) {
			return true
		}
	}
	return false
}

func retiring(configured []Key, in *IntermediateKeys) UpdateInfo {
	var conf [][]byte
	for _, k := range configured {
		conf = append(conf, k.PublicKey)
	}
	info := UpdateInfo{RootKeysRetiring: true}
	for _, k := range in.RootKeys {
		if !containsKey(conf, k.PublicKey) {
			continue
		}
		switch {
		case k.Status == KeyActive:
			info.RootKeysRetiring = false
		case k.Status == KeyRetiring && k.RetiresAt != 0 && k.RetiresAt > info.RetiresAt:
			info.RetiresAt = k.RetiresAt
		}
	}
	return info
}

// LoadKeyLists checks stored key lists from the root keys down, as hex_registry:unpack_key_lists/2 does: an intermediate key list
// below root.MinVersion is ErrKeyListRollback, one the threshold of trusted root keys did not sign ErrUntrustedKeyList, an expired one
// an *ExpiryError; the signing key list likewise against the intermediate key list.
func LoadKeyLists(files KeyListFiles, root RootKeys, now time.Time) (*KeyLists, error) {
	if err := root.check(); err != nil {
		return nil, err
	}
	in, err := loadIntermediate(files.Intermediate, root, now.Unix())
	if err != nil {
		return nil, err
	}
	sg, err := decodeKeyList(files.Signing, false)
	if err != nil {
		return nil, err
	}
	if sg.version() < in.intermediate.MinSigningKeysVersion {
		return nil, ErrKeyListRollback
	}
	if !sg.signedBy(prefixSigning, usable(in.intermediate.IntermediateKeys)) {
		return nil, ErrUntrustedKeyList
	}
	if sg.expiresAt() <= now.Unix() {
		return nil, expiry(ErrKeyListExpired, sg.expiresAt())
	}
	return &KeyLists{Files: files, Intermediate: in.intermediate, Signing: sg.signing}, nil
}

// loadIntermediate checks a stored intermediate key list: its version, the root keys that signed it, its expiry.
func loadIntermediate(file []byte, root RootKeys, now int64) (*keyList, error) {
	in, err := decodeKeyList(file, true)
	if err != nil {
		return nil, err
	}
	if in.version() < root.MinVersion {
		return nil, ErrKeyListRollback
	}
	if in.signers(prefixIntermediate, trustedRootKeys(root.Keys, in.intermediate)) < root.Threshold {
		return nil, ErrUntrustedKeyList
	}
	if in.expiresAt() <= now {
		return nil, expiry(ErrKeyListExpired, in.expiresAt())
	}
	return in, nil
}

// Stale reports whether the lists must be fetched again before a file is verified with them: updated more than 24 hours ago, or one
// of them expired.
func (k *KeyLists) Stale(updated, now time.Time) bool {
	return now.Sub(updated) > listsMaxAge || k.Intermediate.ExpiresAt <= now.Unix() || k.Signing.ExpiresAt <= now.Unix()
}

// Verify checks a registry file's signatures entries with the usable signing keys of the lists, with the prefix of the resource asked
// for, and returns its payload. Its RSA signature is not read: a repository with root keys is verified through them alone. A file no
// usable key signed is ErrBadSignature; with an expired signing key list the error is its *ExpiryError, and the caller updates the
// lists.
func (k *KeyLists) Verify(m *Signed, r Resource, now time.Time) ([]byte, error) {
	if k.Signing.ExpiresAt <= now.Unix() {
		return nil, expiry(ErrKeyListExpired, k.Signing.ExpiresAt)
	}
	if !signedBy(append([]byte(r.prefix()), m.Payload...), m.Signatures, usable(k.Signing.SigningKeys)) {
		return nil, ErrBadSignature
	}
	return m.Payload, nil
}

// Open unpacks a registry file of a repository with root keys and returns its verified payload. A file that is no gzip stream or
// does not decode is ErrBadSignature, as hex_repo.erl reports it; a file past lim.Bytes keeps untrusted's TooLarge error, and
// the refusal of lim.Charge is answered as it is.
func (k *KeyLists) Open(file []byte, r Resource, lim Limits, now time.Time) ([]byte, error) {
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
	return k.Verify(m, r, now)
}

// PayloadHash is the SHA-256 of a file's payload: what a freshness entry signs, and what a caller stores beside a cached file for a
// 304.
func PayloadHash(payload []byte) [32]byte { return sha256.Sum256(payload) }
