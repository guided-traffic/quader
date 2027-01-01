package openpgp

import (
	"errors"
	"slices"
	"strings"
	"time"

	pgp "github.com/ProtonMail/go-crypto/openpgp"
	"github.com/ProtonMail/go-crypto/openpgp/packet"
)

// KeyPolicy says how a remote judges the keys it verifies its upstream with (deb.acceptExpiredKeys, rpm.acceptExpiredKeys; R-DEB-020,
// R-RPM-017). The zero value is the rule of every remote: a key verifies while it is valid.
type KeyPolicy struct {
	// AcceptExpired takes a key that has expired since for what it signed while it was valid: the remote of an archive that no longer
	// changes. It relaxes nothing else: a revoked key, one too weak to trust and a signature dated after the key's expiry verify nothing.
	AcceptExpired bool
}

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
	return e.keys() + "; paste the distribution's current key"
}

// Advice is what a person does about the refusal of a remote's keys: which keys have expired, the way to a valid one, and with setting,
// the member that accepts expired keys ("deb.acceptExpiredKeys"), the way for an archive that no longer changes. "" leaves that out,
// where the setting is not the reader's to switch.
func (e *ExpiredKeysError) Advice(setting string) string {
	out := e.keys() + ". Paste the distribution's current key: a distribution often publishes the same key again with a later expiry."
	if setting != "" {
		out += " For an archive that no longer changes, switch on \"Accept signatures of expired keys\" (" + setting + ") in the advanced settings."
	}
	return out
}

func (e *ExpiredKeysError) keys() string {
	keys := "the key " + e.labels[0] + " has expired"
	if len(e.labels) > 1 {
		keys = "the keys " + strings.Join(e.labels, ", ") + " have expired"
	}
	return keys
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

// archiveSigners are the keys of a certificate a remote of policy pol can verify a signature with, or why none can: signersNow, and for a
// remote that accepts expired keys also the keys of a certificate that has expired, or whose signing subkeys have, those strong enough
// to trust. A weak key among them stands for nothing, as an expired key does without the policy; one that has only weak keys is refused
// for that.
func archiveSigners(e *pgp.Entity, now time.Time, pol KeyPolicy) ([]signerKey, *ended) {
	signers, over := signersNow(e, now)
	if over == nil || !over.expired || !pol.AcceptExpired {
		return signers, over
	}
	var past []signerKey
	for _, k := range markedSigningKeys(e) {
		if !k.pub.CreationTime.After(now) {
			past = append(past, k)
		}
	}
	strong := slices.DeleteFunc(slices.Clone(past), func(k signerKey) bool { return tooWeak(k.pub) != "" })
	switch {
	case len(strong) > 0:
		return strong, nil
	case len(past) > 0:
		return nil, &ended{checkSigning(e, past), false}
	}
	return nil, &ended{over.error, false} // its signing subkeys are revoked, not expired
}

// ParseArchiveKeys reads the keys a remote verifies its upstream with, as they are saved (deb.upstreamKeys, rpm.upstreamKeys; R-DEB-020,
// Q-RPM-1870): the key file as the upstream publishes it. Text around the armored blocks is passed over, and all blocks together are the
// set. At least one key has to be able to verify a signature at now (signersNow, Q-RPM-1872); expired, revoked and not yet valid keys
// beside it stay in the set and verify nothing. Without such a key the text is refused, with *ExpiredKeysError where keys have expired.
// Every other key has to be able to sign, to be strong enough (ErrWeakKey) and of at most MaxUpstreamRSABits. A remote that accepts expired keys is judged by
// archiveSigners: one strong key that has expired is enough for it. Limits.MaxCertificates counts every key of the text, an
// expired one too: it bounds the work of reading.
func ParseArchiveKeys(text []byte, now time.Time, lim Limits, pol KeyPolicy) ([]Certificate, error) {
	var (
		valid   bool
		expired ExpiredKeysError
		first   *ended // why the first key passed over verifies nothing
	)
	certs, err := readCertificates(text, lim, splitPasted, func(e *pgp.Entity) error {
		if err := checkPublic(e); err != nil {
			return err
		}
		signers, over := archiveSigners(e, now, pol)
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
		return withPolicy(certs, pol), nil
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
	if _, err := ParseArchiveKeys(text, now, Limits{}, KeyPolicy{}); errors.As(err, &expired) {
		return expired
	}
	return nil
}

// ParseStoredArchiveKeys reads the text ParseArchiveKeys took, for a verification or a list: as ParseStoredCertificates it does not judge
// a key's validity and strength again, and as ParseArchiveKeys it passes over the text around the blocks. The certificates carry the
// remote's policy to every verification made with them.
func ParseStoredArchiveKeys(text []byte, lim Limits, pol KeyPolicy) ([]Certificate, error) {
	certs, err := readCertificates(text, lim, splitPasted, checkPublic)
	return withPolicy(certs, pol), err
}

func withPolicy(certs []Certificate, pol KeyPolicy) []Certificate {
	for i := range certs {
		certs[i].acceptExpired = pol.AcceptExpired
	}
	return certs
}

// ExpiredSince is when the certificate stopped to verify signatures by its expiry: the end of the signing key of it that ended last. It is
// the zero time for a certificate that verifies at now, and for one that verifies nothing for another reason.
func (c Certificate) ExpiredSince(now time.Time) time.Time {
	if c.entity == nil {
		return time.Time{}
	}
	if signers, over := signersNow(c.entity, now); len(signers) > 0 || over == nil || !over.expired {
		return time.Time{}
	}
	return c.lastEnd(now)
}

// HasExpiredSigner reports a certificate one of whose signing keys has expired at now, also beside one that is valid: what it signed is
// verified only by a remote that accepts expired keys.
func (c Certificate) HasExpiredSigner(now time.Time) bool {
	return c.entity != nil && !c.lastEnd(now).IsZero()
}

// Ends is the moment from which no signing key of the certificate is valid any more, the zero time for one without an end. signs is false
// for a certificate that verifies nothing whatever the time: it is revoked, or has no signing key strong enough to trust.
func (c Certificate) Ends(now time.Time) (end time.Time, signs bool) {
	if c.entity == nil || c.entity.Revoked(now) {
		return time.Time{}, false
	}
	ends := c.signerEnds()
	for _, e := range ends {
		if e.IsZero() {
			return time.Time{}, true
		}
		if e.After(end) {
			end = e
		}
	}
	return end, len(ends) > 0
}

// LastEnd is the moment from which no certificate of a remote's keys is valid any more; ok is false where one has no end, and where none of
// them verifies anything.
func LastEnd(certs []Certificate, now time.Time) (last time.Time, ok bool) {
	for _, c := range certs {
		end, signs := c.Ends(now)
		switch {
		case !signs:
		case end.IsZero():
			return time.Time{}, false
		case end.After(last):
			last = end
		}
	}
	return last, !last.IsZero()
}

// lastEnd is the latest expiry before now of the certificate's signing keys, the zero time without one.
func (c Certificate) lastEnd(now time.Time) time.Time {
	var last time.Time
	for _, end := range c.signerEnds() {
		if !end.IsZero() && end.Before(now) && end.After(last) {
			last = end
		}
	}
	return last
}

// signerEnds is when each signing key of the certificate ends, with the primary key at the latest; the zero time for one without an end.
func (c Certificate) signerEnds() []time.Time {
	var primaryEnd time.Time
	if self, _ := c.entity.PrimarySelfSignature(); self != nil {
		primaryEnd = keyEnd(c.entity.PrimaryKey, self)
	}
	var out []time.Time
	for _, k := range c.signingKeys() {
		end := keyEnd(k.pub, k.binding)
		if end.IsZero() || (!primaryEnd.IsZero() && primaryEnd.Before(end)) {
			end = primaryEnd
		}
		out = append(out, end)
	}
	return out
}

// keyEnd is when a key expires by the self-signature that carries its lifetime, the zero time for one without an end.
func keyEnd(pub *packet.PublicKey, sig *packet.Signature) time.Time {
	if sig == nil || sig.KeyLifetimeSecs == nil || *sig.KeyLifetimeSecs == 0 {
		return time.Time{}
	}
	return pub.CreationTime.Add(time.Duration(*sig.KeyLifetimeSecs) * time.Second).UTC()
}
