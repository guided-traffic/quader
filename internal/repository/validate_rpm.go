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
		archiveCertificates(v, rpmKeysPointer, keys)
	}
}

// archiveCertificates reads the armored OpenPGP keys a remote verifies its upstream with, as they are saved: a text that does not parse,
// holds secret key material, more than 32 keys, or a revoked, expired or non-signing key answers invalid_value at pointer with the reason
// public_key, a key too weak to trust the reason weak_key (Q-DEB-1320). ok is false for a refused text.
func archiveCertificates(v *validation, pointer, keys string) (certs []openpgp.Certificate, ok bool) {
	certs, err := openpgp.ParseCertificates([]byte(keys), time.Now(), openpgp.Limits{})
	if err == nil {
		return certs, true
	}
	reason := errs.ReasonPublicKey
	if errors.Is(err, openpgp.ErrWeakKey) {
		reason = errs.ReasonWeakKey
	}
	v.put(errs.InvalidValue(pointer, reason, strings.TrimPrefix(err.Error(), openpgp.ErrInvalid.Error()+": ")))
	return nil, false
}
