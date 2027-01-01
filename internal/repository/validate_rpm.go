package repository

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/wellknown"
)

const (
	// rpmFormat is the ID of the RPM format.
	rpmFormat      = "rpm"
	rpmKeysPointer = "/rpm/upstreamKeys"
	// acceptExpiredMember is the member of deb and rpm that lets a remote accept signatures of keys that have expired since (R-DEB-020,
	// R-RPM-017, Q-RPM-14500).
	acceptExpiredMember = "acceptExpiredKeys"
	// warningRPMExpiredKeysAccepted and warningDebExpiredKeysAccepted are raised for a remote with that setting on.
	warningRPMExpiredKeysAccepted = "rpm_expired_keys_accepted"
	warningDebExpiredKeysAccepted = "deb_expired_keys_accepted"
)

// validateRPM checks rpm.upstreamKeys of a remote repository as deb.upstreamKeys is checked (formats/rpm.md R-RPM-017, Q-RPM-1870) and
// derives rpm.upstreamKeyList. A remote without keys is taken: Fedora and EPEL sign no metadata.
func validateRPM(v *validation, info catalog.Entry, d *Document) {
	if string(info.ID) != rpmFormat || d.Class != Remote {
		return
	}
	m := debMemberMap(d.RPM)
	keys := debKeysOf(m)
	if keys != "" {
		certs, ok := archiveCertificates(v, d, rpmKeysPointer, keys, acceptsExpiredKeys(m))
		if !ok {
			return
		}
		m[debKeyList] = archiveKeyListOf(certs)
		d.RPM = remarshalMember(m, d.RPM)
	}
	checkExpiredKeysAccepted(v, rpmFormat, warningRPMExpiredKeysAccepted, m, keys)
}

// acceptsExpiredKeys is acceptExpiredKeys of the deb or rpm member of a document, off for a member without it.
func acceptsExpiredKeys(m map[string]json.RawMessage) bool {
	var on bool
	return json.Unmarshal(m[acceptExpiredMember], &on) == nil && on
}

// checkExpiredKeysAccepted refuses acceptExpiredKeys on a remote without keys, which verifies nothing, and warns of a remote that has it on:
// an expired key of a repository that is still updated is a key its upstream has replaced (Q-RPM-14500).
func checkExpiredKeysAccepted(v *validation, format, warning string, m map[string]json.RawMessage, keys string) {
	if !acceptsExpiredKeys(m) {
		return
	}
	pointer := "/" + format + "/" + acceptExpiredMember
	if keys == "" {
		v.put(errs.InvalidValue(pointer, errs.ReasonNeedsOther, "needs "+format+".upstreamKeys: without keys the remote verifies no signature"))
		return
	}
	v.warnings = append(v.warnings, Warning{
		Code: warning, Pointer: pointer,
		Detail: "the remote accepts signatures of keys that have expired since: right for an archive that no longer changes, " +
			"wrong for a repository that is still updated",
	})
}

// archiveCertificates reads the armored OpenPGP keys a remote verifies its upstream with, as they are saved (openpgp.ParseArchiveKeys,
// Q-RPM-1870): the key file as the upstream publishes it, with one valid key at least. A refused text answers invalid_value at pointer:
// the reason expired with the keys' names where its keys have expired, weak_key for a key too weak to trust (Q-DEB-1320), else public_key.
// ok is false for it. Keys the update leaves as they are stored are read and not checked again: one that expired meanwhile refuses no
// change of another setting. With acceptExpired, acceptExpiredKeys of the member, a key that has expired is taken as one that is valid
// (Q-RPM-14500); the refusal of expired keys names that way too, where the setting is the administrator's to switch: a repository of the
// project upstream has it from the product (repositories-and-proxy.md R-REPO-069). An unsaved connection test takes expired keys as well: its stage Signature names them (Q-RPM-1873).
func archiveCertificates(v *validation, d *Document, pointer, keys string, acceptExpired bool) (certs []openpgp.Certificate, ok bool) {
	pol := openpgp.KeyPolicy{AcceptExpired: acceptExpired}
	if d.keysStand {
		certs, _ = openpgp.ParseStoredArchiveKeys([]byte(keys), openpgp.Limits{}, pol) //nolint:errcheck // checked when it was saved; else it names no key
		return certs, true
	}
	certs, err := openpgp.ParseArchiveKeys([]byte(keys), time.Now(), openpgp.Limits{}, pol)
	if err == nil {
		return certs, true
	}
	detail := strings.TrimPrefix(err.Error(), openpgp.ErrInvalid.Error()+": ")
	var expired *openpgp.ExpiredKeysError
	switch {
	case errors.As(err, &expired) && d.probeOnly:
		certs, _ = openpgp.ParseStoredArchiveKeys([]byte(keys), openpgp.Limits{}, pol) //nolint:errcheck // read above: every key of it has expired
		return certs, true
	case errors.As(err, &expired):
		setting := d.Format + "." + acceptExpiredMember
		if wellknown.IsProject(d.Project) {
			setting = ""
		}
		v.put(errs.InvalidValue(pointer, errs.ReasonExpired, expired.Advice(setting)).Naming(expired.Names))
	case errors.Is(err, openpgp.ErrWeakKey):
		v.put(errs.InvalidValue(pointer, errs.ReasonWeakKey, detail))
	default:
		v.put(errs.InvalidValue(pointer, errs.ReasonPublicKey, detail))
	}
	return nil, false
}

// sameArchiveKeys reports whether an update of a remote leaves the keys its upstream is verified with, and whether it accepts expired
// ones, as they are stored.
func sameArchiveKeys(cur, nd *Document) bool {
	same := func(a, b json.RawMessage) bool {
		before, after := debMemberMap(a), debMemberMap(b)
		return debKeysOf(before) == debKeysOf(after) && acceptsExpiredKeys(before) == acceptsExpiredKeys(after)
	}
	return same(cur.RPM, nd.RPM) && same(cur.Deb, nd.Deb)
}
