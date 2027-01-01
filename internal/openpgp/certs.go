package openpgp

import (
	"bytes"
	"crypto/dsa" //nolint:staticcheck // only the size of an upstream's key is read; the module verifies
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// ParseCertificates reads armored public certificates each of which has to be good today (a trust anchor, a repository's own keys; the
// keys of a remote, which are taken as their upstream publishes them, are read by ParseArchiveKeys): one or more armor blocks holding 1 to Limits.MaxCertificates certificates, in at most Limits.MaxCertificateBytes. A block that does not
// parse, holds secret key material, or holds a certificate that is revoked, expired or not yet valid at now, cannot sign, or has a
// signing key too weak to trust (tooWeak: RSA or DSA below 2048 bits; ErrWeakKey) or an RSA key above MaxUpstreamRSABits answers ErrInvalid
// with the reason. A certificate listed twice is kept once.
func ParseCertificates(armored []byte, now time.Time, lim Limits) ([]Certificate, error) {
	return parseCertificates(armored, now, lim, true)
}

// ParseStoredCertificates reads certificates that were checked when they were saved: the structure, the
// bounds and the absence of secret key material are checked again, the validity of each certificate is not. A key that expired after
// it was saved stays in the set, and the verification judges it by the time of the signature and by now (Q-DEB-35): a certificate
// that is expired or revoked then verifies no signature, while the others still do. Nor does a key too weak to trust or an RSA key above
// MaxUpstreamRSABits (signingKeys).
func ParseStoredCertificates(armored []byte, lim Limits) ([]Certificate, error) {
	return parseCertificates(armored, time.Time{}, lim, false)
}

// ParseOwnCertificates reads the stored certificates of a repository's own signing keys as ParseStoredCertificates does. The bounds of
// their import hold for them, not the upper bound of a key that verifies what others signed.
func ParseOwnCertificates(armored []byte, lim Limits) ([]Certificate, error) {
	certs, err := ParseStoredCertificates(armored, lim)
	for i := range certs {
		certs[i].own = true
	}
	return certs, err
}

func parseCertificates(armored []byte, now time.Time, lim Limits, strict bool) ([]Certificate, error) {
	return readCertificates(armored, lim, splitArmor, func(e *pgp.Entity) error { return checkCertificateAs(e, now, strict) })
}

// readCertificates reads the certificates of the armored blocks split cuts the text into, within the bounds; a certificate that check
// refuses refuses the text, and one listed twice is kept once.
func readCertificates(armored []byte, lim Limits, split func([]byte) ([][]byte, error), check func(*pgp.Entity) error) ([]Certificate, error) {
	lim = lim.withDefaults()
	if len(armored) > lim.MaxCertificateBytes {
		return nil, invalid("the keys are at most %d bytes", lim.MaxCertificateBytes)
	}
	blocks, err := split(armored)
	if err != nil {
		return nil, err
	}
	if len(blocks) == 0 {
		return nil, invalid("no armored block found")
	}
	var (
		certs []Certificate
		seen  = map[string]bool{}
		count int
	)
	for _, block := range blocks {
		if bytes.HasPrefix(block, []byte("-----BEGIN PGP PRIVATE KEY BLOCK-----")) {
			return nil, errSecretBlock()
		}
		body, err := armorDecode(block, typePublicKey, lim.MaxCertificateBytes)
		if err != nil {
			return nil, err
		}
		ents, err := readEntities(body, count, lim.MaxCertificates)
		if err != nil {
			return nil, err
		}
		count += len(ents)
		for _, e := range ents {
			if err := check(e); err != nil {
				return nil, err
			}
			c := newCertificate(e)
			if seen[c.Fingerprint] {
				continue
			}
			seen[c.Fingerprint] = true
			certs = append(certs, c)
		}
	}
	return certs, nil
}

func errSecretBlock() error { return invalid("the block holds secret key material") }

// checkCertificateAs checks a certificate; strict adds the checks of its validity and strength, which a saved set is not judged by
// again (ParseStoredCertificates). A certificate one of whose signing keys is too weak is refused whole, with that reason and not with
// "cannot sign".
func checkCertificateAs(e *pgp.Entity, now time.Time, strict bool) error {
	if err := checkPublic(e); err != nil || !strict {
		return err
	}
	if err := checkCurrent(e, now); err != nil {
		return err
	}
	return checkSigning(e, markedSigningKeys(e))
}

// checkPublic refuses a certificate that holds secret key material.
func checkPublic(e *pgp.Entity) error {
	secret := e.PrivateKey != nil || slices.ContainsFunc(e.Subkeys, func(s pgp.Subkey) bool { return s.PrivateKey != nil })
	if secret {
		return invalid("certificate %s holds secret key material", newCertificate(e).label())
	}
	return nil
}

// checkCurrent refuses a certificate that verifies nothing at now, whatever its keys are: revoked, expired or not yet valid.
func checkCurrent(e *pgp.Entity, now time.Time) error {
	if e.Revoked(now) {
		return invalid("certificate %s is revoked", newCertificate(e).label())
	}
	if self, _ := e.PrimarySelfSignature(); self != nil && e.PrimaryKey.KeyExpired(self, now) {
		return invalid("certificate %s is expired or not yet valid", newCertificate(e).label())
	}
	return nil
}

// checkSigning refuses a certificate one of whose signing keys keys is too weak to trust or an RSA key above MaxUpstreamRSABits, and one
// that cannot sign.
func checkSigning(e *pgp.Entity, keys []signerKey) error {
	for _, k := range keys {
		if why := tooWeak(k.pub); why != "" {
			return weakKey{invalid("certificate %s has %s", newCertificate(e).label(), why)}
		}
		if why := tooLarge(k.pub); why != "" {
			return invalid("certificate %s has %s", newCertificate(e).label(), why)
		}
	}
	if len(keys) == 0 {
		return invalid("certificate %s cannot sign", newCertificate(e).label())
	}
	return nil
}

// tooWeak says why a signature by pk counts for nothing, or "" for a key strong enough (Q-DEB-380): an RSA modulus or a DSA prime below
// 2048 bits, a DSA subgroup below 224 bits, and ElGamal, whose signatures no OpenPGP implementation makes any more.
func tooWeak(pk *packet.PublicKey) string {
	switch pk.PubKeyAlgo {
	case packet.PubKeyAlgoRSA, packet.PubKeyAlgoRSASignOnly:
		if bits, err := pk.BitLength(); err != nil || bits < MinUpstreamRSABits {
			return fmt.Sprintf("an RSA key below %d bits", MinUpstreamRSABits)
		}
	case packet.PubKeyAlgoDSA:
		key, ok := pk.PublicKey.(*dsa.PublicKey)
		if !ok || key.P.BitLen() < MinUpstreamDSABits {
			return fmt.Sprintf("a DSA key below %d bits", MinUpstreamDSABits)
		}
		if key.Q.BitLen() < MinUpstreamDSASubgroupBits {
			return fmt.Sprintf("a DSA key with a subgroup below %d bits", MinUpstreamDSASubgroupBits)
		}
	case packet.PubKeyAlgoElGamal:
		return "an ElGamal key for signing"
	}
	return ""
}

// tooLarge says that pk is an RSA key above MaxUpstreamRSABits, or "" for any other key.
func tooLarge(pk *packet.PublicKey) string {
	rsa := pk.PubKeyAlgo == packet.PubKeyAlgoRSA || pk.PubKeyAlgo == packet.PubKeyAlgoRSASignOnly
	if !rsa || keyBits(pk) <= MaxUpstreamRSABits {
		return ""
	}
	return fmt.Sprintf("an RSA key above %d bits", MaxUpstreamRSABits)
}

// signerKey is a key of a certificate that can make data signatures: the primary key or a signing subkey.
type signerKey struct {
	pub     *packet.PublicKey
	binding *packet.Signature // the self-signature that carries the key's flags and lifetime
	sub     *pgp.Subkey       // nil for the primary key
}

// signingKeys are the keys of a certificate a signature may verify with: those marked for signing whose size Quader takes. Every
// verification takes its keys from here, so the range holds for a set saved earlier and for a key not judged at its save too;
// refusedSigner names the key it left out.
func (c Certificate) signingKeys() []signerKey {
	return slices.DeleteFunc(markedSigningKeys(c.entity), func(k signerKey) bool { reason, _ := c.refuses(k.pub); return reason != "" })
}

// refuses is why no signature counts by pk, a key of the certificate, and what the key is, "" for one Quader verifies with: a key too weak
// to trust, and an RSA key above MaxUpstreamRSABits, which a repository's own certificate may hold (ParseOwnCertificates).
func (c Certificate) refuses(pk *packet.PublicKey) (reason, why string) {
	if why := tooWeak(pk); why != "" {
		return ReasonWeakKey, why
	}
	if why := tooLarge(pk); why != "" && !c.own {
		return ReasonLargeKey, why
	}
	return "", ""
}

// refusedSigner says which key that Quader does not verify with (refuses) issued the signature: the reason, and the certificate's name
// with what is wrong with the key; "" when no such key of the certificates did. The verification then answers what the key is instead of
// unknown_key (Q-DEB-1320).
func refusedSigner(certs []Certificate, sig *packet.Signature) (reason, detail string) {
	for _, c := range certs {
		if c.entity == nil {
			continue
		}
		for _, k := range markedSigningKeys(c.entity) {
			reason, why := c.refuses(k.pub)
			if reason == "" || !Issued(sig, k.pub) {
				continue
			}
			if reason == ReasonWeakKey {
				return reason, fmt.Sprintf("the key %s is too weak to trust: it is %s", c.name(), why)
			}
			return reason, fmt.Sprintf("the key %s is larger than Quader verifies with: it is %s", c.name(), why)
		}
	}
	return "", ""
}

// maxNameRunes bounds a user ID in a sentence: OpenPGP bounds it by its packet alone.
const maxNameRunes = 200

// name is what a person recognises the certificate by: its user ID, quoted, or its fingerprint without one, the one name it has.
func (c Certificate) name() string {
	if c.UserID == "" {
		return c.Fingerprint
	}
	id := []rune(c.UserID)
	return strconv.Quote(string(id[:min(len(id), maxNameRunes)]))
}

// label names the certificate in the refusal of a set of keys: its user ID, and the fingerprint as the detail that tells two keys of one
// user ID apart.
func (c Certificate) label() string {
	if c.UserID == "" {
		return c.Fingerprint
	}
	return c.name() + " (" + c.Fingerprint + ")"
}

// markedSigningKeys are the keys a certificate marks for data signatures, whatever their strength.
func markedSigningKeys(e *pgp.Entity) []signerKey {
	var out []signerKey
	self, _ := e.PrimarySelfSignature()
	if canSign(e.PrimaryKey, self) {
		out = append(out, signerKey{pub: e.PrimaryKey, binding: self})
	}
	for i := range e.Subkeys {
		s := &e.Subkeys[i]
		if len(s.Revocations) == 0 && s.Sig != nil && canSign(s.PublicKey, s.Sig) {
			out = append(out, signerKey{pub: s.PublicKey, binding: s.Sig, sub: s})
		}
	}
	return out
}

// KeyID is the 64-bit key ID of the primary key in 16 upper-case hexadecimal digits (the last 16 of a version 4 fingerprint): the
// key_id of a Terraform provider's download answer (R-TF-007). It is "" for the zero Certificate.
func (c Certificate) KeyID() string {
	if c.entity == nil {
		return ""
	}
	return fmt.Sprintf("%016X", c.entity.PrimaryKey.KeyId)
}

// ArmorCertificates writes the certificates as one ASCII-armored public key block, the signing-key.asc of a repository. A
// certificate without a key is skipped. One certificate is always written as the same bytes, so two texts can be compared by them.
func ArmorCertificates(certs ...Certificate) []byte {
	out, err := armorEncode(typePublicKey, func(w io.Writer) error {
		for _, c := range certs {
			if c.entity == nil {
				continue
			}
			if err := writePublic(w, c.entity); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		// Serializing public packets to memory does not fail unless a packet is corrupt, which a parsed certificate is not.
		return nil
	}
	return out
}

// writePublic writes a certificate's packets as pgp.Entity.Serialize does, with its user IDs in the order of their names: the module
// keeps them in a map and writes them in another order each time.
func writePublic(w io.Writer, e *pgp.Entity) error {
	head := pgp.Entity{PrimaryKey: e.PrimaryKey, Revocations: e.Revocations, Signatures: e.Signatures}
	if err := head.Serialize(w); err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(e.Identities)) {
		id := e.Identities[name]
		if err := id.UserId.Serialize(w); err != nil {
			return err
		}
		if err := writeSignatures(w, id.Signatures...); err != nil {
			return err
		}
	}
	for _, sub := range e.Subkeys {
		if err := sub.PublicKey.Serialize(w); err != nil {
			return err
		}
		if err := writeSignatures(w, append(slices.Clone(sub.Revocations), sub.Sig)...); err != nil {
			return err
		}
	}
	return nil
}

func writeSignatures(w io.Writer, sigs ...*packet.Signature) error {
	for _, s := range sigs {
		if err := s.Serialize(w); err != nil {
			return err
		}
	}
	return nil
}
