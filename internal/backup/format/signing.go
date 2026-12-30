package format

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"slices"
	"strings"
)

// The signature of a manifest (R-BAK-033, Q-BAK-140 to Q-BAK-142). A backup is signed with two schemes at once, Ed25519 and
// ML-DSA-65, over the same bytes, and both must hold: the older scheme covers a flaw of the younger, the younger a quantum computer.
// The signed bytes are signingContext followed by manifest.json exactly as it is stored; the manifest names the SHA-256 of every table
// file and of the blob list, so the signature covers them too. The signature is an object of its own beside the manifest.
const (
	// signingContext binds a signature to its purpose: a signature the key made over anything else is no signature of a manifest.
	signingContext = "quader-backup-manifest-v1\x00"
	// keyIDContext binds the key identifier the same way.
	keyIDContext = "quader-backup-key-id-v1\x00"
	// SignatureFormat is the format number of manifest.sig.
	SignatureFormat = 1
	// MaxSignature bounds manifest.sig: two signatures of 64 and 3309 bytes in base64 are about 4.6 KiB.
	MaxSignature = 64 << 10

	signingKeyPrefix = "quader-backup-signing-key-v1:"
	publicKeyPrefix  = "quader-backup-public-key-v1:"
	keyIDPrefix      = "bk-"
	keyIDHex         = 16

	// signingSeed is the key file's material: the seed of the Ed25519 key, then the seed of the ML-DSA-65 key.
	signingSeed = ed25519.SeedSize + mldsa.PrivateKeySize
	// maxSigningKeyFile bounds the key file: its one line has 117 characters.
	maxSigningKeyFile = 4 << 10

	redacted = "[REDACTED]"
)

// publicKeySize is the encoded public half: the Ed25519 key, then the ML-DSA-65 key.
func publicKeySize() int { return ed25519.PublicKeySize + mldsa.MLDSA65().PublicKeySize() }

// SigningKey is the private key a backup is signed with (backup.signing.key_file). It renders nothing: a key that reaches a log, an
// error or an answer by mistake shows the redaction marker. [SigningKey.KeyFile] alone writes it out.
type SigningKey struct {
	seed [signingSeed]byte
	ed   ed25519.PrivateKey
	ml   *mldsa.PrivateKey
	pub  PublicKey
}

// GenerateSigningKey draws a new key from the system's random source.
func GenerateSigningKey() (*SigningKey, error) {
	var seed [signingSeed]byte
	_, _ = rand.Read(seed[:])
	return newSigningKey(seed[:])
}

func newSigningKey(seed []byte) (*SigningKey, error) {
	if len(seed) != signingSeed {
		return nil, fmt.Errorf("a signing key has %d bytes, not %d", signingSeed, len(seed))
	}
	k := &SigningKey{ed: ed25519.NewKeyFromSeed(seed[:ed25519.SeedSize])}
	copy(k.seed[:], seed)
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[ed25519.SeedSize:])
	if err != nil {
		return nil, fmt.Errorf("the ML-DSA-65 half of the signing key: %w", err)
	}
	k.ml = ml
	k.pub = newPublicKey(k.ed.Public().(ed25519.PublicKey), ml.PublicKey()) //nolint:forcetypeassert // the documented type
	return k, nil
}

// ParseSigningKey reads the contents of a key file: the one line `quader backup keygen` writes, or exactly 64 random bytes as a
// secret generator writes them. An error never repeats what the file holds.
func ParseSigningKey(b []byte) (*SigningKey, error) {
	// Checked before anything is trimmed: a random key may start or end with a white-space byte. The line is longer.
	if len(b) == signingSeed {
		return newSigningKey(b)
	}
	enc, ok := strings.CutPrefix(strings.TrimSpace(string(b)), signingKeyPrefix)
	if !ok {
		return nil, fmt.Errorf("it is neither one line %s<base64> (quader backup keygen) nor exactly %d random bytes", signingKeyPrefix, signingSeed)
	}
	seed, err := base64.StdEncoding.Strict().DecodeString(enc)
	if err != nil {
		return nil, fmt.Errorf("what follows %s is no base64", signingKeyPrefix)
	}
	return newSigningKey(seed)
}

// LoadSigningKey reads a key file.
func LoadSigningKey(path string) (*SigningKey, error) {
	f, err := os.Open(path) //nolint:gosec // the path is the operator's configuration or flag
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return ReadSigningKey(f)
}

// ReadSigningKey reads the contents of a key file from a stream, bounded.
func ReadSigningKey(r io.Reader) (*SigningKey, error) {
	b, err := io.ReadAll(io.LimitReader(r, maxSigningKeyFile+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxSigningKeyFile {
		return nil, fmt.Errorf("it is larger than %d bytes, so it is no signing key", maxSigningKeyFile)
	}
	return ParseSigningKey(b)
}

// KeyFile is the key as its file holds it, one line. It is the secret itself.
func (k *SigningKey) KeyFile() []byte {
	return []byte(signingKeyPrefix + base64.StdEncoding.EncodeToString(k.seed[:]) + "\n")
}

// Public is the half every reader of the backups trusts (backup.signing.trusted_keys).
func (k *SigningKey) Public() PublicKey { return k.pub }

// SignManifest signs the stored bytes of a manifest and returns manifest.sig.
func (k *SigningKey) SignManifest(manifest []byte) ([]byte, error) {
	msg := signedBytes(manifest)
	ml, err := k.ml.Sign(rand.Reader, msg, nil)
	if err != nil {
		return nil, fmt.Errorf("sign the manifest with ML-DSA-65: %w", err)
	}
	b, err := json.Marshal(manifestSignature{Format: SignatureFormat, KeyID: k.pub.id, Ed25519: ed25519.Sign(k.ed, msg), MLDSA65: ml})
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// String renders the redaction marker.
func (*SigningKey) String() string { return redacted }

// GoString renders the redaction marker.
func (*SigningKey) GoString() string { return redacted }

// LogValue implements slog.LogValuer.
func (*SigningKey) LogValue() slog.Value { return slog.StringValue(redacted) }

// MarshalText renders the redaction marker, also as JSON.
func (*SigningKey) MarshalText() ([]byte, error) { return []byte(redacted), nil }

// PublicKey is the public half of a signing key: an element of backup.signing.trusted_keys.
type PublicKey struct {
	ed ed25519.PublicKey
	ml *mldsa.PublicKey
	id string
}

func newPublicKey(ed ed25519.PublicKey, ml *mldsa.PublicKey) PublicKey {
	h := sha256.New()
	h.Write([]byte(keyIDContext))
	h.Write(ed)
	h.Write(ml.Bytes())
	return PublicKey{ed: ed, ml: ml, id: keyIDPrefix + hex.EncodeToString(h.Sum(nil))[:keyIDHex]}
}

// ParsePublicKey reads one line `quader backup keygen` printed.
func ParsePublicKey(line string) (PublicKey, error) {
	line = strings.TrimSpace(line)
	if strings.HasPrefix(line, signingKeyPrefix) {
		return PublicKey{}, errors.New("this is a private signing key, not a public one: replace that key, and take the public half from quader backup keygen --public <file>")
	}
	enc, ok := strings.CutPrefix(line, publicKeyPrefix)
	if !ok {
		return PublicKey{}, fmt.Errorf("a public key is one line %s<base64>, as quader backup keygen prints it", publicKeyPrefix)
	}
	b, err := base64.StdEncoding.Strict().DecodeString(enc)
	if err != nil {
		return PublicKey{}, fmt.Errorf("what follows %s is no base64: the line is cut or changed", publicKeyPrefix)
	}
	if len(b) != publicKeySize() {
		return PublicKey{}, fmt.Errorf("the public key has %d bytes, not %d: the line is cut or changed", len(b), publicKeySize())
	}
	ml, err := mldsa.NewPublicKey(mldsa.MLDSA65(), b[ed25519.PublicKeySize:])
	if err != nil {
		return PublicKey{}, fmt.Errorf("the ML-DSA-65 half of the public key: %w", err)
	}
	return newPublicKey(ed25519.PublicKey(b[:ed25519.PublicKeySize]), ml), nil
}

// String is the key in its one line, the form of backup.signing.trusted_keys.
func (p PublicKey) String() string {
	return publicKeyPrefix + base64.StdEncoding.EncodeToString(append(slices.Clone(p.ed), p.ml.Bytes()...))
}

// ID is the identifier derived from both public keys: what a signature names and the messages show.
func (p PublicKey) ID() string { return p.id }

func (p PublicKey) equal(o PublicKey) bool { return p.ed.Equal(o.ed) && p.ml.Equal(o.ml) }

// verify holds both signatures to the key; one alone is no signature.
func (p PublicKey) verify(manifest []byte, s *manifestSignature) bool {
	msg := signedBytes(manifest)
	return ed25519.Verify(p.ed, msg, s.Ed25519) && mldsa.Verify(p.ml, msg, s.MLDSA65, nil) == nil
}

// TrustedKeys are the public keys a reader accepts a backup's signature from. A nil or empty value trusts none.
type TrustedKeys struct{ keys []PublicKey }

// ParseTrustedKeys reads the lines of backup.signing.trusted_keys. A key listed twice counts once.
func ParseTrustedKeys(lines []string) (*TrustedKeys, error) {
	t := &TrustedKeys{}
	for i, l := range lines {
		p, err := ParsePublicKey(l)
		if err != nil {
			return nil, fmt.Errorf("element %d: %w", i, err)
		}
		if have, ok := t.find(p.id); ok {
			if !have.equal(p) {
				return nil, fmt.Errorf("element %d: another key has the identifier %s", i, p.id)
			}
			continue
		}
		t.keys = append(t.keys, p)
	}
	return t, nil
}

// Empty reports that no key is trusted.
func (t *TrustedKeys) Empty() bool { return t == nil || len(t.keys) == 0 }

// Holds reports whether the key is trusted.
func (t *TrustedKeys) Holds(p PublicKey) bool {
	have, ok := t.find(p.id)
	return ok && have.equal(p)
}

// IDs are the identifiers of the trusted keys, in the order of the configuration.
func (t *TrustedKeys) IDs() []string {
	if t == nil {
		return nil
	}
	out := make([]string, 0, len(t.keys))
	for _, k := range t.keys {
		out = append(out, k.id)
	}
	return out
}

func (t *TrustedKeys) find(id string) (PublicKey, bool) {
	if t != nil {
		for _, k := range t.keys {
			if k.id == id {
				return k, true
			}
		}
	}
	return PublicKey{}, false
}

// manifestSignature is manifest.sig.
type manifestSignature struct {
	Format  int    `json:"format"`
	KeyID   string `json:"keyId"`
	Ed25519 []byte `json:"ed25519"`
	MLDSA65 []byte `json:"mlDsa65"`
}

func signedBytes(manifest []byte) []byte {
	return append([]byte(signingContext), manifest...)
}

// decodeSignature reads manifest.sig. What it returns was written by whoever may write to the target, so every field is held to its
// form before anything shows or uses it.
func decodeSignature(b []byte) (*manifestSignature, error) {
	if len(b) > MaxSignature {
		return nil, fmt.Errorf("it is larger than %d bytes", MaxSignature)
	}
	var s manifestSignature
	if err := json.NewDecoder(bytes.NewReader(b)).Decode(&s); err != nil {
		return nil, errors.New("it is no signature object")
	}
	switch {
	case s.Format != SignatureFormat:
		return nil, fmt.Errorf("its format is %d, this binary reads %d", s.Format, SignatureFormat)
	case !validKeyID(s.KeyID):
		return nil, errors.New("it names no key identifier")
	case len(s.Ed25519) != ed25519.SignatureSize || len(s.MLDSA65) != mldsa.MLDSA65().SignatureSize():
		return nil, errors.New("it does not hold both signatures, Ed25519 and ML-DSA-65")
	}
	return &s, nil
}

func validKeyID(id string) bool {
	h, ok := strings.CutPrefix(id, keyIDPrefix)
	return ok && len(h) == keyIDHex && strings.Trim(h, "0123456789abcdef") == ""
}

// SignatureState is what a reader found out about a backup's signature.
type SignatureState string

// The signature states.
const (
	// SignatureVerified is a manifest both signatures of a trusted key hold for.
	SignatureVerified SignatureState = "verified"
	// SignatureUnsigned is a backup without manifest.sig.
	SignatureUnsigned SignatureState = "unsigned"
	// SignatureUnknownKey is a signature that names a key the reader does not trust.
	SignatureUnknownKey SignatureState = "unknown_key"
	// SignatureInvalid is a signature that does not hold: the manifest or the signature was changed, or the backup lies under another
	// backup's identifier.
	SignatureInvalid SignatureState = "invalid"
	// SignatureNotChecked is a signed backup read by a reader without a trusted key.
	SignatureNotChecked SignatureState = "not_checked"
)

// Authenticity is a backup's signature as its reader judged it. Only SignatureVerified says who made the backup.
type Authenticity struct {
	State SignatureState
	// KeyID is the key the signature names, empty for an unsigned backup and for a signature object that is none.
	KeyID string
	// Detail says for SignatureInvalid what does not hold.
	Detail string
	// ManifestSHA256 is the SHA-256 of the manifest's bytes the judgement was made on, in lowercase hexadecimal digits.
	ManifestSHA256 string
}

// Verified reports a manifest signed with a trusted key.
func (a Authenticity) Verified() bool { return a.State == SignatureVerified }

// Reason says in words why a manifest is not verified, and names the key; empty for one that is.
func (a Authenticity) Reason() string {
	switch a.State {
	case SignatureUnsigned:
		return "it is not signed (it has no " + ManifestSignatureName + ")"
	case SignatureUnknownKey:
		return "it is signed with the key " + a.KeyID + ", which is not trusted"
	case SignatureNotChecked:
		return "it is signed with the key " + a.KeyID + ", and no key to check it with is trusted"
	case SignatureInvalid:
		if a.KeyID == "" {
			return "its signature does not hold: " + a.Detail
		}
		return "its signature with the key " + a.KeyID + " does not hold: " + a.Detail
	case SignatureVerified:
	}
	return ""
}

// Requirement is what a reader asks of a backup's signature before it reads a field of its manifest (R-BAK-034). Every reader names
// one; the zero value is the strictest.
type Requirement int

const (
	// RequireVerified takes only a backup signed with a trusted key: a restore.
	RequireVerified Requirement = iota
	// RequireVerifiedIfTrusting takes only such a backup once a key is trusted, and any backup while none is: list, verify, retention
	// and the previous backup of a create.
	RequireVerifiedIfTrusting
	// AcceptUnauthenticated takes any backup: a restore whose operator said so for this run.
	AcceptUnauthenticated
)

// AuthenticityError refuses a backup by its signature. It says which of the three it is (no signature, a key that is not trusted, a
// signature that does not hold) and names the keys.
type AuthenticityError struct {
	BackupID ID
	Authenticity
	// Trusted are the identifiers of the keys the reader trusts.
	Trusted []string
}

func (e *AuthenticityError) Error() string {
	trusted := "holds no key"
	if len(e.Trusted) > 0 {
		trusted = "holds " + strings.Join(e.Trusted, ", ")
	}
	return fmt.Sprintf("backup %s is not authenticated: %s (backup.signing.trusted_keys %s)", e.BackupID, e.Reason(), trusted)
}

// OpenManifest is the only way to a [Manifest] of a target (R-BAK-034): it judges the signature over the stored bytes, refuses the
// backup with an [*AuthenticityError] when the requirement is not met, and only then decodes. id is the directory the bytes were read
// from; a signed manifest that names another backup was moved there and is no signature of this one. sig is nil when the target holds
// no manifest.sig.
func OpenManifest(id ID, raw, sig []byte, trusted *TrustedKeys, req Requirement) (*Manifest, Authenticity, error) {
	a := authenticate(id, raw, sig, trusted)
	a.ManifestSHA256 = ManifestSHA256(raw)
	if !a.Verified() && (req == RequireVerified || req == RequireVerifiedIfTrusting && !trusted.Empty()) {
		return nil, a, &AuthenticityError{BackupID: id, Authenticity: a, Trusted: trusted.IDs()}
	}
	m, err := decodeManifest(raw)
	if err != nil {
		return nil, a, fmt.Errorf("backup %s: %w", id, err)
	}
	if m.BackupID != id {
		return nil, a, fmt.Errorf("the manifest of backup %s names backup %s", id, m.BackupID)
	}
	return m, a, nil
}

// ManifestSHA256 is the digest of a manifest's bytes as the revocation journal records it for a completed backup (R-BAK-014).
func ManifestSHA256(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func authenticate(id ID, raw, sig []byte, trusted *TrustedKeys) Authenticity {
	if sig == nil {
		return Authenticity{State: SignatureUnsigned}
	}
	s, err := decodeSignature(sig)
	if err != nil {
		return Authenticity{State: SignatureInvalid, Detail: ManifestSignatureName + ": " + err.Error()}
	}
	if trusted.Empty() {
		return Authenticity{State: SignatureNotChecked, KeyID: s.KeyID}
	}
	key, ok := trusted.find(s.KeyID)
	if !ok {
		return Authenticity{State: SignatureUnknownKey, KeyID: s.KeyID}
	}
	if !key.verify(raw, s) {
		return Authenticity{State: SignatureInvalid, KeyID: s.KeyID, Detail: "the manifest or its signature was changed after the backup was written"}
	}
	var head struct {
		BackupID ID `json:"backupId"`
	}
	if err := json.Unmarshal(raw, &head); err == nil && head.BackupID != id {
		return Authenticity{State: SignatureInvalid, KeyID: s.KeyID, Detail: fmt.Sprintf("it is the signed manifest of backup %s", head.BackupID)}
	}
	return Authenticity{State: SignatureVerified, KeyID: s.KeyID}
}
