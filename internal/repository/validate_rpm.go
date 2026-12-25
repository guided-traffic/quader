package repository

import (
	"errors"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/openpgp"
)

const (
	// rpmFormat is the ID of the RPM format.
	rpmFormat      = "rpm"
	rpmKeysPointer = "/rpm/upstreamKeys"
)

// validateRPM checks rpm.upstreamKeys of a remote repository as deb.upstreamKeys is checked (formats/rpm.md R-RPM-017, Q-RPM-1870). A
// remote without keys is taken: Fedora and EPEL sign no metadata.
func validateRPM(v *validation, info catalog.Entry, d *Document) {
	if string(info.ID) != rpmFormat || d.Class != Remote {
		return
	}
	if keys := debKeysOf(debMemberMap(d.RPM)); keys != "" {
		archiveCertificates(v, d, rpmKeysPointer, keys)
	}
}

// archiveCertificates reads the armored OpenPGP keys a remote verifies its upstream with, as they are saved (openpgp.ParseArchiveKeys,
// Q-RPM-1870): the key file as the upstream publishes it, with one valid key at least. A refused text answers invalid_value at pointer:
// the reason expired with the keys' names where its keys have expired, weak_key for a key too weak to trust (Q-DEB-1320), else public_key.
// ok is false for it. Keys the update leaves as they are stored are read and not checked again: one that expired meanwhile refuses no
// change of another setting. An unsaved connection test takes expired keys as well: its stage Signature names them (Q-RPM-1873).
func archiveCertificates(v *validation, d *Document, pointer, keys string) (certs []openpgp.Certificate, ok bool) {
	if d.keysStand {
		certs, _ = openpgp.ParseStoredArchiveKeys([]byte(keys), openpgp.Limits{}) //nolint:errcheck // checked when it was saved; else it names no key
		return certs, true
	}
	certs, err := openpgp.ParseArchiveKeys([]byte(keys), time.Now(), openpgp.Limits{})
	if err == nil {
		return certs, true
	}
	detail := strings.TrimPrefix(err.Error(), openpgp.ErrInvalid.Error()+": ")
	var expired *openpgp.ExpiredKeysError
	switch {
	case errors.As(err, &expired) && d.probeOnly:
		certs, _ = openpgp.ParseStoredArchiveKeys([]byte(keys), openpgp.Limits{}) //nolint:errcheck // read above: every key of it has expired
		return certs, true
	case errors.As(err, &expired):
		v.put(errs.InvalidValue(pointer, errs.ReasonExpired, detail).Naming(expired.Names))
	case errors.Is(err, openpgp.ErrWeakKey):
		v.put(errs.InvalidValue(pointer, errs.ReasonWeakKey, detail))
	default:
		v.put(errs.InvalidValue(pointer, errs.ReasonPublicKey, detail))
	}
	return nil, false
}

// sameArchiveKeys reports whether an update of a remote leaves the keys its upstream is verified with as they are stored.
func sameArchiveKeys(cur, nd *Document) bool {
	return debKeysOf(debMemberMap(cur.RPM)) == debKeysOf(debMemberMap(nd.RPM)) && debKeysOf(debMemberMap(cur.Deb)) == debKeysOf(debMemberMap(nd.Deb))
}
