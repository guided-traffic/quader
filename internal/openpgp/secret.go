package openpgp

import (
	"bytes"
	"crypto"
	"errors"
	"fmt"
	"io"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// Generate makes an EdDSALegacy (algorithm 22) key over Ed25519, version 4, with no expiry, signing and certifying capability
// and no subkeys, created at created. The binding self-signature over the user ID is made at the same time (Config.Time), so
// the key's BoundSince equals its creation time (Q-DEB-40). The caller passes the PostgreSQL time minus one hour (Q-DEB-30).
// The secret key is returned unprotected: the caller seals it. Generate never makes algorithm 27.
func Generate(uid string, created time.Time) (secretArmored, publicArmored []byte, fp string, err error) {
	return generate(uid, &packet.Config{Algorithm: packet.PubKeyAlgoEdDSA, Curve: packet.Curve25519}, created)
}

// GeneratedECDSABits is the size of the curve of a key GenerateECDSA makes, P-256 (Q-TF-9).
const GeneratedECDSABits = 256

// GenerateECDSA makes the key Generate makes with ECDSA on P-256 instead of EdDSALegacy: the signing key of a Terraform repository
// (R-TF-008), which Terraform up to 1.5 must read, and whose OpenPGP library knows no EdDSA (Q-TF-9).
func GenerateECDSA(uid string, created time.Time) (secretArmored, publicArmored []byte, fp string, err error) {
	return generate(uid, &packet.Config{Algorithm: packet.PubKeyAlgoECDSA, Curve: packet.CurveNistP256}, created)
}

func generate(uid string, cfg *packet.Config, created time.Time) (secretArmored, publicArmored []byte, fp string, err error) {
	created = created.UTC().Truncate(time.Second)
	cfg.DefaultHash = crypto.SHA512
	cfg.Time = func() time.Time { return created }
	e, err := pgp.NewEntity(uid, "", "", cfg)
	if err != nil {
		return nil, nil, "", fmt.Errorf("openpgp: generate key: %w", err)
	}
	// NewEntity adds an encryption subkey; a repository key only signs.
	e.Subkeys = nil
	if secretArmored, err = armorEncode(typePrivateKey, func(w io.Writer) error { return e.SerializePrivateWithoutSigning(w, cfg) }); err != nil {
		return nil, nil, "", fmt.Errorf("openpgp: serialize secret key: %w", err)
	}
	if publicArmored, err = armorEncode(typePublicKey, e.Serialize); err != nil {
		return nil, nil, "", fmt.Errorf("openpgp: serialize public key: %w", err)
	}
	return secretArmored, publicArmored, fingerprint(e.PrimaryKey), nil
}

// ParseSecret reads one armored secret key for import (R-DEB-015): version 4, of a kind lim.Keys names, able to sign, not revoked, with no expiry, created and bound (BoundSince) no later than now, and with no subkey that
// would sign instead. A passphrase opens a protected key; it is used once and not kept. Input that does not parse, is too large,
// or needs a passphrase that is wrong or missing answers ErrInvalid; a key the rules refuse answers ErrUnsupportedKey. The Key
// carries the primary key alone: other subkeys are dropped.
func ParseSecret(armored, passphrase []byte, now time.Time, lim Limits) (*Key, error) {
	lim = lim.withDefaults()
	if len(armored) > lim.MaxSecretBytes {
		return nil, invalid("a secret key is at most %d bytes", lim.MaxSecretBytes)
	}
	blocks, err := splitArmor(armored)
	if err != nil {
		return nil, err
	}
	if len(blocks) != 1 {
		return nil, invalid("expected one armored secret key block, got %d", len(blocks))
	}
	body, err := armorDecode(blocks[0], typePrivateKey, lim.MaxSecretBytes)
	if err != nil {
		return nil, err
	}
	if err := checkProtections(body); err != nil {
		return nil, err
	}
	ents, err := readEntities(body, 0, 1)
	if err != nil {
		return nil, err
	}
	e := ents[0]
	if e.PrivateKey == nil {
		return nil, invalid("the block holds no secret key material")
	}
	if err := checkImportRules(e, lim.Keys, now); err != nil {
		return nil, err
	}
	if err := openPrivate(e, passphrase); err != nil {
		return nil, err
	}
	e.Subkeys = nil
	signer := e.PrivateKey
	if err := selfTest(signer); err != nil {
		return nil, invalid("the secret key does not match its public key: %v", err)
	}
	return newKey(e), nil
}

func newKey(e *pgp.Entity) *Key {
	c := newCertificate(e)
	return &Key{Fingerprint: c.Fingerprint, Algorithm: c.Algorithm, Bits: c.Bits, Created: c.Created, BoundSince: c.BoundSince, entity: e}
}

// SecretArmored returns the key as an unprotected armored secret key: the form Generate returns, for the caller to seal.
func (k Key) SecretArmored() ([]byte, error) {
	cfg := &packet.Config{DefaultHash: crypto.SHA512}
	return armorEncode(typePrivateKey, func(w io.Writer) error { return k.entity.SerializePrivateWithoutSigning(w, cfg) })
}

// readEntities reads the keys of a binary key packet stream. A key the module cannot read is an error, not a skipped entry, so
// a certificate is never dropped silently. More than max entities, have of them read before from the same text, is an error.
func readEntities(body []byte, have, max int) ([]*pgp.Entity, error) {
	r := packet.NewReader(bytes.NewReader(body))
	var out []*pgp.Entity
	for {
		e, err := pgp.ReadEntity(r)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, invalid("key: %v", err)
		}
		if have+len(out) == max {
			return nil, tooMany("keys", max+1, max)
		}
		out = append(out, e)
	}
	if len(out) == 0 {
		return nil, invalid("no key found")
	}
	return out, nil
}

func checkImportRules(e *pgp.Entity, kinds KeyKinds, now time.Time) error {
	pk := e.PrimaryKey
	if pk.Version != 4 {
		return unsupported("version %d keys are not supported; use a version 4 key", pk.Version)
	}
	if err := checkKind(pk, kinds); err != nil {
		return err
	}
	if e.PrivateKey.Dummy() {
		return unsupported("a key whose secret part is held elsewhere cannot sign here")
	}
	if e.Revoked(now) {
		return unsupported("the key is revoked")
	}
	if sig, _ := e.PrimarySelfSignature(); sig != nil && sig.FlagsValid && !sig.FlagSign {
		return unsupported("the key cannot sign")
	}
	if hasExpiry(e) {
		return unsupported("the key has an expiry; remove it before the import")
	}
	if pk.CreationTime.After(now) {
		return unsupported("the key was created in the future (%s)", pk.CreationTime.UTC().Format(time.RFC3339))
	}
	since, ok := boundSince(e)
	if !ok {
		return unsupported("the key has no binding self-signature")
	}
	if since.After(now) {
		return unsupported("the key's earliest binding self-signature lies in the future (%s)", since.UTC().Format(time.RFC3339))
	}
	for _, s := range e.Subkeys {
		if len(s.Revocations) == 0 && canSign(s.PublicKey, s.Sig) {
			return unsupported("the key has a signing subkey, which would sign instead of the primary key")
		}
	}
	return nil
}

// checkKind refuses a key that is not of the kinds: its algorithm, its curve or its size.
func checkKind(pk *packet.PublicKey, kinds KeyKinds) error {
	algo := uint8(pk.PubKeyAlgo)
	switch {
	case algo == AlgorithmRSA:
		if bits, err := pk.BitLength(); err != nil || bits < MinImportRSABits {
			return unsupported("RSA keys must have at least %d bits, this one has %d", MinImportRSABits, bits)
		}
		return nil
	case kinds == ProviderKeys:
		if nistBits(pk) == 0 {
			return unsupported("a provider signing key is ECDSA on P-256, P-384 or P-521, or RSA of at least %d bits; this one has public-key "+
				"algorithm %d%s", MinImportRSABits, algo, onAnotherCurve(algo))
		}
		return nil
	case algo == AlgorithmEdDSALegacy:
		if curve, err := pk.Curve(); err != nil || curve != packet.Curve25519 {
			return unsupported("EdDSA keys must use the curve Ed25519")
		}
		return nil
	case algo == AlgorithmEd25519:
		return unsupported("public-key algorithm 27 (Ed25519 of RFC 9580) cannot be read by GnuPG 2.2 and 2.4; use EdDSALegacy (22) or RSA of at least %d bits", MinImportRSABits)
	default:
		return unsupported("public-key algorithm %d is not supported", algo)
	}
}

func onAnotherCurve(algo uint8) string {
	if algo == AlgorithmECDSA {
		return " on another curve"
	}
	return ""
}

// hasExpiry reports whether the current binding self-signature of any identity, or the newest direct-key signature, sets a key
// lifetime.
func hasExpiry(e *pgp.Entity) bool {
	limited := func(s *packet.Signature) bool { return s != nil && s.KeyLifetimeSecs != nil && *s.KeyLifetimeSecs != 0 }
	for _, id := range e.Identities {
		if limited(id.SelfSignature) {
			return true
		}
	}
	var newest *packet.Signature
	for _, s := range e.Signatures {
		if s.SigType == packet.SigTypeDirectSignature && s.CheckKeyIdOrFingerprint(e.PrimaryKey) && (newest == nil || s.CreationTime.After(newest.CreationTime)) {
			newest = s
		}
	}
	return limited(newest)
}

// canSign reports whether a subkey may sign: its binding says so, or says nothing and its algorithm can.
func canSign(pk *packet.PublicKey, binding *packet.Signature) bool {
	if binding != nil && binding.FlagsValid {
		return binding.FlagSign
	}
	return pk.PubKeyAlgo.CanSign()
}

func openPrivate(e *pgp.Entity, passphrase []byte) error {
	if !e.PrivateKey.Encrypted {
		return nil
	}
	if len(passphrase) == 0 {
		return invalid("the secret key is protected by a passphrase, which was not given")
	}
	kdfGate <- struct{}{}
	err := e.PrivateKey.Decrypt(passphrase)
	<-kdfGate
	if err != nil {
		return invalid("the passphrase does not open the secret key")
	}
	return nil
}

// The bounds of the Argon2 protection of an imported key (R-DEB-015). Opening a protected key derives its key with the memory, passes
// and lanes the key names, before the passphrase is judged; RFC 9580 lets the memory reach 2 TiB. OpenPGP.js, the Go library and
// RFC 9580's second recommendation write 64 MiB, 3 passes and 4 lanes, GnuPG protects a v4 key without Argon2 at all; the bounds are
// four times the memory and more than twice the passes and lanes of that. The cheaper S2K forms (iterated and salted: at most 65 MiB
// hashed, a fraction of a second) need no bound.
const (
	maxArgon2MemoryExp   = 18 // 2^18 KiB, 256 MiB
	maxArgon2Passes      = 8
	maxArgon2Parallelism = 16
)

// kdfGate lets one passphrase derivation run at a time in the process, so that concurrent imports hold one bound's memory, never one
// per request.
var kdfGate = make(chan struct{}, 1)

// The S2K usage octets of a secret-key packet that a derivation follows (RFC 9580, section 5.5.3).
const (
	s2kUsageAEAD     = 253
	s2kUsageSHA1     = 254
	s2kUsageChecksum = 255
	s2kTypeArgon2    = 4
	argon2SaltSize   = 16
)

// argon2Params are the cost parameters of an Argon2 S2K specifier.
type argon2Params struct {
	passes, parallelism, memoryExp byte
}

// checkProtections reads the S2K specifier of every secret-key and secret-subkey packet of a binary key stream, derives nothing, and
// refuses an Argon2 protection above the bounds before anything opens it. A packet the library cannot parse is left to the reader of
// the entity, which refuses it.
func checkProtections(body []byte) error {
	r := packet.NewOpaqueReader(bytes.NewReader(body))
	for {
		op, err := r.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return invalid("key: %v", err)
		}
		if op.Tag != packetTagSecretKey && op.Tag != packetTagSecretSubkey {
			continue
		}
		p, err := op.Parse()
		if err != nil {
			return invalid("key: %v", err)
		}
		priv, ok := p.(*packet.PrivateKey)
		if !ok {
			continue
		}
		a, ok, err := argon2Of(op.Contents, &priv.PublicKey)
		if err != nil {
			return err
		}
		if ok && (a.memoryExp > maxArgon2MemoryExp || a.passes > maxArgon2Passes || a.parallelism > maxArgon2Parallelism) {
			return unsupported("the passphrase protection asks for Argon2 with %s of memory, %d passes and %d lanes; a key is opened with at "+
				"most %s, %d passes and %d lanes (common tools write 64 MiB, 3 passes and 4 lanes): protect it again with a smaller setting",
				kibText(a.memoryExp), a.passes, a.parallelism, kibText(maxArgon2MemoryExp), maxArgon2Passes, maxArgon2Parallelism)
		}
	}
}

// The packet tags of a secret key and a secret subkey (RFC 9580, section 5).
const (
	packetTagSecretKey    = 5
	packetTagSecretSubkey = 7
)

// argon2Of reads the Argon2 parameters of a secret-key packet's contents, whose public part pub is: the contents begin with the public
// key's own, and the S2K usage octet follows them. ok is false for a packet that is not protected with Argon2.
func argon2Of(contents []byte, pub *packet.PublicKey) (argon2Params, bool, error) {
	var buf bytes.Buffer
	if err := pub.Serialize(&buf); err != nil {
		return argon2Params{}, false, invalid("key: %v", err)
	}
	own, err := packet.NewOpaqueReader(&buf).Next()
	if err != nil || len(own.Contents) >= len(contents) || !bytes.Equal(contents[:len(own.Contents)], own.Contents) {
		return argon2Params{}, false, invalid("the secret key packet does not read")
	}
	rest := contents[len(own.Contents):]
	usage := rest[0]
	i := 1
	if pub.Version == 5 || (pub.Version == 6 && usage != 0) {
		i++ // the count of the fields that follow
	}
	switch usage {
	case s2kUsageAEAD, s2kUsageSHA1, s2kUsageChecksum:
	default:
		return argon2Params{}, false, nil // unprotected, or a legacy form the library refuses before it derives anything
	}
	i++ // the cipher
	if usage == s2kUsageAEAD {
		i++ // the AEAD mode
	}
	if pub.Version == 6 {
		i++ // the length of the S2K specifier
	}
	if len(rest) <= i || rest[i] != s2kTypeArgon2 {
		return argon2Params{}, false, nil
	}
	at := i + 1 + argon2SaltSize
	if len(rest) < at+3 {
		return argon2Params{}, false, invalid("the secret key packet does not read")
	}
	return argon2Params{passes: rest[at], parallelism: rest[at+1], memoryExp: rest[at+2]}, true, nil
}

// kibText renders 2^exp KiB in the largest whole unit.
func kibText(exp byte) string {
	units := []string{"KiB", "MiB", "GiB", "TiB"}
	u := min(int(exp)/10, len(units)-1)
	return fmt.Sprintf("%d %s", uint64(1)<<(uint(exp)-uint(u*10)), units[u])
}

// selfTest signs a byte and checks the signature with the public key, so a corrupt or mismatched key fails at the import and not
// at the first index build.
func selfTest(priv *packet.PrivateKey) error {
	at := priv.CreationTime.Add(time.Second)
	sig := newSignature(priv, packet.SigTypeBinary, at, crypto.SHA512)
	cfg := signConfig(at)
	if err := signData(sig, priv, []byte{0}, cfg); err != nil {
		return err
	}
	h := crypto.SHA512.New()
	_, _ = h.Write([]byte{0})
	return priv.VerifySignature(h, sig)
}
