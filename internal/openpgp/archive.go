package openpgp

import (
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

func (e *ExpiredKeysError) Error() string {
	keys := "the key " + e.labels[0] + " has expired"
	if len(e.labels) > 1 {
		keys = "the keys " + strings.Join(e.labels, ", ") + " have expired"
	}
	return ErrInvalid.Error() + ": " + keys + "; paste the distribution's current key"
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

// ParseArchiveKeys reads the keys a remote verifies its upstream with, as they are saved (deb.upstreamKeys, rpm.upstreamKeys; R-DEB-020,
// Q-RPM-1870): the key file as the upstream publishes it. Text around the armored blocks is passed over, and all blocks together are the
// set. At least one key has to be valid at now; expired, revoked and not yet valid keys beside it stay in the set and verify nothing.
// Without a valid key the text is refused, with *ExpiredKeysError where keys have expired. Every other key has to be able to sign and to
// be strong enough (ErrWeakKey). Limits.MaxCertificates counts every key of the text, an expired one too: it bounds the work of reading.
func ParseArchiveKeys(text []byte, now time.Time, lim Limits) ([]Certificate, error) {
	var (
		valid   bool
		expired ExpiredKeysError
		first   error // the refusal of the first key passed over
	)
	certs, err := readCertificates(text, lim, splitPasted, func(e *pgp.Entity) error {
		if err := checkPublic(e); err != nil {
			return err
		}
		if err := checkCurrent(e, now); err != nil {
			if first == nil {
				first = err
			}
			if !e.Revoked(now) && !e.PrimaryKey.CreationTime.After(now) {
				expired.add(newCertificate(e))
			}
			return nil
		}
		valid = true
		return checkSigning(e)
	})
	switch {
	case err != nil:
		return nil, err
	case valid:
		return certs, nil
	case len(expired.Names) > 0:
		return nil, &expired
	}
	return nil, first
}

// ParseStoredArchiveKeys reads the text ParseArchiveKeys took, for a verification or a list: as ParseStoredCertificates it does not judge
// a key's validity and strength again, and as ParseArchiveKeys it passes over the text around the blocks.
func ParseStoredArchiveKeys(text []byte, lim Limits) ([]Certificate, error) {
	return readCertificates(text, lim, splitPasted, checkPublic)
}
