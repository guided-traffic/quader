package openpgp

import (
	"errors"
	"slices"
	"strings"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
)

// ExpiredKeysError is the refusal of an upstream's key file no key of which is valid, because these have expired (R-DEB-020). It is an
// ErrInvalid.
type ExpiredKeysError struct {
	// Names are the keys' user IDs, each once, in the order of the text; a key without one is named by its fingerprint.
	Names  []string
	labels []string
}

func (e *ExpiredKeysError) Error() string { return ErrInvalid.Error() + ": " + e.Detail() }

// Detail is the refusal's sentence without the package's prefix.
func (e *ExpiredKeysError) Detail() string {
	keys := "the key " + e.labels[0] + " has expired"
	if len(e.labels) > 1 {
		keys = "the keys " + strings.Join(e.labels, ", ") + " have expired"
	}
	return keys + "; paste the distribution's current key"
}

// Is makes the refusal an ErrInvalid.
func (e *ExpiredKeysError) Is(target error) bool { return target == ErrInvalid }

func (e *ExpiredKeysError) add(c Certificate) {
	name := c.UserID
	if name == "" {
		name = c.Fingerprint
	}
	if id := []rune(name); len(id) > maxNameRunes {
		name = string(id[:maxNameRunes])
	}
	if !slices.Contains(e.Names, name) {
		e.Names = append(e.Names, name)
	}
	e.labels = append(e.labels, c.label())
}

// ended says why a certificate verifies no signature now.
type ended struct {
	error
	expired bool // it could once: the certificate, or each of its signing subkeys, has expired, or the subkeys are revoked
}

// signersNow are the keys of a certificate that can verify a signature now, by the rules a verification applies (checkSigner), or why none
// can. Neither is the answer for a certificate that has no signing key at all.
func signersNow(e *pgp.Entity, now time.Time) ([]signerKey, *ended) {
	if err := checkCurrent(e, now); err != nil {
		return nil, &ended{err, !e.Revoked(now) && !e.PrimaryKey.CreationTime.After(now)}
	}
	marked := markedSigningKeys(e)
	signers := slices.DeleteFunc(slices.Clone(marked), func(k signerKey) bool { return k.sub != nil && k.pub.KeyExpired(k.binding, now) })
	if len(signers) > 0 {
		return signers, nil
	}
	past := slices.ContainsFunc(marked, func(k signerKey) bool { return !k.pub.CreationTime.After(now) }) ||
		slices.ContainsFunc(e.Subkeys, func(s pgp.Subkey) bool { return len(s.Revocations) > 0 && s.Sig != nil && canSign(s.PublicKey, s.Sig) })
	switch {
	case past:
		return nil, &ended{invalid("the signing subkeys of certificate %s are expired or revoked", newCertificate(e).label()), true}
	case len(marked) > 0:
		return nil, &ended{invalid("the signing subkeys of certificate %s are not yet valid", newCertificate(e).label()), false}
	}
	return nil, nil
}

// ParseArchiveKeys reads the keys a remote verifies its upstream with, as they are saved (deb.upstreamKeys, rpm.upstreamKeys; R-DEB-020,
// Q-RPM-1870): the key file as the upstream publishes it. Text around the armored blocks is passed over, and all blocks together are the
// set. At least one key has to be able to verify a signature at now (signersNow, Q-RPM-1872); expired, revoked and not yet valid keys
// beside it stay in the set and verify nothing. Without such a key the text is refused, with *ExpiredKeysError where keys have expired.
// Every other key has to be able to sign and to be strong enough (ErrWeakKey). Limits.MaxCertificates counts every key of the text, an
// expired one too: it bounds the work of reading.
func ParseArchiveKeys(text []byte, now time.Time, lim Limits) ([]Certificate, error) {
	var (
		valid   bool
		expired ExpiredKeysError
		first   *ended // why the first key passed over verifies nothing
	)
	certs, err := readCertificates(text, lim, splitPasted, func(e *pgp.Entity) error {
		if err := checkPublic(e); err != nil {
			return err
		}
		signers, over := signersNow(e, now)
		if over == nil {
			valid = true
			return checkSigning(e, signers)
		}
		if first == nil {
			first = over
		}
		if over.expired {
			expired.add(newCertificate(e))
		}
		return nil
	})
	switch {
	case err != nil:
		return nil, err
	case valid:
		return certs, nil
	case len(expired.Names) > 0:
		return nil, &expired
	case first != nil:
		return nil, first.error
	}
	return nil, invalid("no key found")
}

// ExpiredKeys is the refusal ParseArchiveKeys answers for a text whose keys have expired at now, nil for any other text: a connection
// test names the keys a remote's fetch could verify nothing with.
func ExpiredKeys(text []byte, now time.Time) *ExpiredKeysError {
	var expired *ExpiredKeysError
	if _, err := ParseArchiveKeys(text, now, Limits{}); errors.As(err, &expired) {
		return expired
	}
	return nil
}

// ParseStoredArchiveKeys reads the text ParseArchiveKeys took, for a verification or a list: as ParseStoredCertificates it does not judge
// a key's validity and strength again, and as ParseArchiveKeys it passes over the text around the blocks.
func ParseStoredArchiveKeys(text []byte, lim Limits) ([]Certificate, error) {
	return readCertificates(text, lim, splitPasted, checkPublic)
}
