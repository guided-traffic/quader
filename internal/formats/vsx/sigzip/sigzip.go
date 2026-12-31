// Package sigzip reads Open VSX's signature of a .vsix and checks it (formats/vsx.md R-VSX-015), as Open VSX 1.5.0 writes and checks it
// (ExtensionVersionIntegrityService.java, ovsx's verify.ts): the .sigzip is a zip of three members, .signature.sig with the 64 bytes of
// a pure Ed25519 signature (RFC 8032, not the pre-hashed variant) over the whole .vsix, .signature.manifest with the digests of the
// .vsix and its members, and an empty .signature.p7s; the key is a PEM SubjectPublicKeyInfo. Only .signature.sig is read; the
// manifest's digests prove nothing the signature does not.
//
// The check streams: pure Ed25519 hashes the message once on the verifier's side, so the .vsix is written through a Verifier while it
// goes to storage and is never held in memory (R-VSX-014). The arithmetic is crypto/ed25519's verification of Go 1.27, step for step,
// on filippo.io/edwards25519, the library Go's own copy was taken from (Q-VSX-39). A leaf: it imports errs,
// internal/formats/untrusted, filippo.io/edwards25519 and the standard library only.
package sigzip

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/sha512"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"hash"
	"io"
	"slices"

	"filippo.io/edwards25519"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The members of a .sigzip, by the names Open VSX writes.
const (
	SignatureMember = ".signature.sig"
	ManifestMember  = ".signature.manifest"
	P7SMember       = ".signature.p7s"
)

// Bounds of a .sigzip and a key (R-VSX-015: members at most 64 KiB). Open VSX writes three members, a signature of 64 bytes and a key
// of 113.
const (
	MaxMember  = 64 << 10
	MaxEntries = 16
	MaxKey     = 64 << 10
)

// MaxKeys is the most keys [ParseKeys] reads: each one that has to be tried is a SHA-512 over the whole .vsix. open-vsx.org has one.
const MaxKeys = 8

// SignatureSize is the length of an Ed25519 signature.
const SignatureSize = ed25519.SignatureSize

// The refusals. A caller tells them apart with errors.Is, or groups them with [Invalid] and [KeyUnavailable].
var (
	// ErrNoSignature: the .sigzip holds no .signature.sig. It is under a Refused error.
	ErrNoSignature = errors.New("the .sigzip holds no " + SignatureMember)
	// ErrSignatureLength: the signature is not 64 bytes long (a short one among them). Open VSX's own check answers false for it.
	ErrSignatureLength = errors.New("the signature is not an Ed25519 signature of 64 bytes")
	// ErrMismatch: the signature does not verify the bytes with the key, or is no signature any bytes could verify.
	ErrMismatch = errors.New("the signature does not verify the .vsix with the key")
	// ErrKeyUnreadable: the key is no PEM SubjectPublicKeyInfo, or no point of the curve.
	ErrKeyUnreadable = errors.New("the key is no PEM public key Quader reads")
	// ErrKeyType: the key is a SubjectPublicKeyInfo of another algorithm than Ed25519.
	ErrKeyType = errors.New("the key is not an Ed25519 key")
	// ErrTooManyKeys: a text of more than [MaxKeys] keys.
	ErrTooManyKeys = errors.New("more keys than Quader checks a .vsix with")
)

// Invalid reports whether err says the signature cannot stand for the .vsix: a .sigzip without a signature or one the zip reader
// refuses or finds too large, a signature of another length, a mismatch. R-VSX-015 refuses such a fill.
func Invalid(err error) bool {
	return errors.Is(err, ErrNoSignature) || errors.Is(err, ErrSignatureLength) || errors.Is(err, ErrMismatch) ||
		untrusted.IsRefused(err) || untrusted.IsTooLarge(err)
}

// KeyUnavailable reports whether err says the key cannot check anything: unreadable or of another type. R-VSX-015 stores such a
// version as Key unavailable and checks it again later (Q-VSX-14).
func KeyUnavailable(err error) bool {
	return errors.Is(err, ErrKeyUnreadable) || errors.Is(err, ErrKeyType)
}

// Read opens the .sigzip in ra, size bytes long, within l tightened to MaxEntries members of at most MaxMember each, and returns the
// bytes of its .signature.sig, unchecked: their length is the Verifier's to check. A .sigzip the zip reader refuses, or whose member
// crosses a bound, is untrusted's Refused or TooLarge; one without a .signature.sig is Refused with ErrNoSignature under it. The end of
// ctx and a failure of the source pass through.
func Read(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) ([]byte, error) {
	l = l.Tighten(untrusted.Limits{
		Entries: MaxEntries, UncompressedBytes: MaxEntries * MaxMember, StreamBytes: MaxEntries * MaxMember, ManifestEntryBytes: MaxMember,
	})
	z, err := untrusted.NewZip(ctx, ra, size, l)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	var sig *untrusted.ZipEntry
	for _, e := range z.Entries() {
		if e.Dir {
			continue
		}
		if e.Size > MaxMember {
			// The bound is Quader's, which a remote's download names as Quader's and does not retry (remote-curation.md R-CUR-034).
			return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, fmt.Sprintf("a member of the .sigzip is larger than %d bytes", MaxMember),
				errs.WithBound(errs.BoundSigzipMemberBytes, MaxMember, e.Size))
		}
		if err := z.CheckEntry(e, MaxMember); err != nil {
			return nil, err
		}
		if e.Name == SignatureMember {
			sig = &e
		}
	}
	if sig == nil {
		return nil, untrusted.Refused("the .sigzip holds no "+SignatureMember, errs.WithCause(ErrNoSignature))
	}
	return z.ReadEntry(*sig, MaxMember)
}

// Key is an Ed25519 public key that [ParseKey] read.
type Key struct {
	raw [ed25519.PublicKeySize]byte
	a   edwards25519.Point
}

// Bytes returns the 32 bytes of the key.
func (k *Key) Bytes() []byte { return bytes.Clone(k.raw[:]) }

// Equal reports whether both are the same key.
func (k *Key) Equal(o *Key) bool { return o != nil && k.raw == o.raw }

// Fingerprint is the SHA-256 of the key's SubjectPublicKeyInfo in hex, what "openssl pkey -pubin -outform DER | sha256sum" prints of the
// key's PEM.
func (k *Key) Fingerprint() string {
	der, err := x509.MarshalPKIXPublicKey(ed25519.PublicKey(k.raw[:]))
	if err != nil {
		panic("sigzip: an Ed25519 key does not marshal: " + err.Error()) // 32 bytes always marshal
	}
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// PEM is the key as Open VSX serves it: one PEM block PUBLIC KEY.
func (k *Key) PEM() string {
	der, err := x509.MarshalPKIXPublicKey(ed25519.PublicKey(k.raw[:]))
	if err != nil {
		panic("sigzip: an Ed25519 key does not marshal: " + err.Error()) // 32 bytes always marshal
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: pemPublicKey, Bytes: der}))
}

// pemPublicKey is the type of the PEM block of a SubjectPublicKeyInfo.
const pemPublicKey = "PUBLIC KEY"

// ParseKeys reads the keys a remote trusts (vsx.upstreamKeys, R-VSX-015): one PEM block PUBLIC KEY of Ed25519 or several, one after the
// other, with any text around them; a key given twice counts once. A text without a block, a block of another type and one that is cut are
// ErrKeyUnreadable, a key of another algorithm ErrKeyType, more than MaxKeys keys ErrTooManyKeys.
func ParseKeys(data []byte) ([]*Key, error) {
	var out []*Key
	blocks := 0
	for block, rest := pem.Decode(data); block != nil; block, rest = pem.Decode(rest) {
		blocks++
		key, err := keyOfBlock(block)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(out, key.Equal) {
			continue
		}
		if len(out) == MaxKeys {
			return nil, fmt.Errorf("%w: at most %d", ErrTooManyKeys, MaxKeys)
		}
		out = append(out, key)
	}
	switch {
	case bytes.Count(data, []byte("-----BEGIN ")) != blocks: // pem.Decode skips a block it cannot read
		return nil, fmt.Errorf("%w: a PEM block is cut or does not decode", ErrKeyUnreadable)
	case len(out) == 0:
		return nil, fmt.Errorf("%w: no PEM block %s", ErrKeyUnreadable, pemPublicKey)
	}
	return out, nil
}

// ParseKey reads a key as Open VSX serves it at api/-/public-key/<id>: one PEM block "PUBLIC KEY" holding a SubjectPublicKeyInfo of
// Ed25519, at most MaxKey bytes. Anything else is ErrKeyUnreadable, a key of another algorithm ErrKeyType.
func ParseKey(data []byte) (*Key, error) {
	if len(data) > MaxKey {
		return nil, fmt.Errorf("%w: it is larger than %d bytes", ErrKeyUnreadable, MaxKey)
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, fmt.Errorf("%w: no PEM block %s", ErrKeyUnreadable, pemPublicKey)
	}
	return keyOfBlock(block)
}

// keyOfBlock reads the key of a PEM block.
func keyOfBlock(block *pem.Block) (*Key, error) {
	if block.Type != pemPublicKey {
		return nil, fmt.Errorf("%w: a PEM block %.40q in place of %s", ErrKeyUnreadable, block.Type, pemPublicKey)
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrKeyUnreadable, err.Error())
	}
	edKey, ok := pub.(ed25519.PublicKey)
	if !ok {
		return nil, fmt.Errorf("%w: it is a %T", ErrKeyType, pub)
	}
	return KeyOf(edKey)
}

// KeyOf takes an Ed25519 key another reader parsed (an anchor's, signatures.md R-SIG-006): 32 bytes that are a point of the curve, else
// ErrKeyUnreadable.
func KeyOf(pub ed25519.PublicKey) (*Key, error) {
	if len(pub) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: it is %d bytes", ErrKeyUnreadable, len(pub))
	}
	k := &Key{}
	copy(k.raw[:], pub)
	if _, err := k.a.SetBytes(k.raw[:]); err != nil {
		return nil, fmt.Errorf("%w: it is no point of the curve", ErrKeyUnreadable)
	}
	return k, nil
}

// Verifier checks one signature over the bytes written to it, as they go by: put it beside the storage in an io.MultiWriter and call
// Verify once the last byte is written. It keeps the running SHA-512 and nothing of the bytes.
type Verifier struct {
	key *Key
	sig [SignatureSize]byte
	s   *edwards25519.Scalar
	h   hash.Hash
}

// NewVerifier begins the check of sig with key. What a signature shows before any byte is read is checked here, so that nothing is
// read for a check that has failed: a length other than 64 is ErrSignatureLength, an S that is not canonical ErrMismatch.
func NewVerifier(key *Key, sig []byte) (*Verifier, error) {
	if len(sig) != SignatureSize {
		return nil, fmt.Errorf("%w: it is %d bytes", ErrSignatureLength, len(sig))
	}
	if sig[63]&224 != 0 {
		return nil, ErrMismatch
	}
	s, err := edwards25519.NewScalar().SetCanonicalBytes(sig[32:])
	if err != nil {
		return nil, ErrMismatch
	}
	v := &Verifier{key: key, s: s, h: sha512.New()}
	copy(v.sig[:], sig)
	v.h.Write(v.sig[:32])
	v.h.Write(key.raw[:])
	return v, nil
}

// Write adds p to the message. It never fails.
func (v *Verifier) Write(p []byte) (int, error) { return v.h.Write(p) }

// Verify ends the check: nil when the signature verifies the bytes written, else ErrMismatch. [S]B = R + [k]A, checked as
// [k](-A) + [S]B = R with k = SHA-512(R || A || M) mod l, as crypto/ed25519 checks it.
func (v *Verifier) Verify() error {
	k, err := edwards25519.NewScalar().SetUniformBytes(v.h.Sum(nil))
	if err != nil {
		return ErrMismatch // a 64-byte digest is always uniform; kept for the contract of SetUniformBytes
	}
	minusA := (&edwards25519.Point{}).Negate(&v.key.a)
	r := (&edwards25519.Point{}).VarTimeDoubleScalarBaseMult(k, minusA, v.s)
	if !bytes.Equal(v.sig[:32], r.Bytes()) {
		return ErrMismatch
	}
	return nil
}

// Verify checks sig with key over the bytes of r, read to their end and kept nowhere. A failure of r passes through.
func Verify(key *Key, sig []byte, r io.Reader) error { return VerifyAny([]*Key{key}, sig, r) }

// VerifyAny checks sig over the bytes of r with every key in one read: nil when one of them verifies it, else ErrMismatch. The key is
// hashed before the message, so each key costs a SHA-512 of its own.
func VerifyAny(keys []*Key, sig []byte, r io.Reader) error {
	vs := make([]*Verifier, len(keys))
	ws := make([]io.Writer, len(keys))
	for i, k := range keys {
		v, err := NewVerifier(k, sig)
		if err != nil {
			return err // the signature's own fault, the same with every key
		}
		vs[i], ws[i] = v, v
	}
	if _, err := io.Copy(io.MultiWriter(ws...), r); err != nil {
		return err
	}
	for _, v := range vs {
		if v.Verify() == nil {
			return nil
		}
	}
	return ErrMismatch
}
