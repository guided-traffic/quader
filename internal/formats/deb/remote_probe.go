package deb

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The connection test's stage Signature of a Debian remote (R-DEB-020, R-UI-288, Q-DEB-1321). The test asks the archive's address, or the
// Release a preset's probe path names, whose Release.gpg the stage asks beside it. The stage judges deb.upstreamKeys as a fetch does:
//
//	no keys                              ─▶ passed: upstreamKeys none; APT verifies with the archive's own keyring
//	keys that have all expired           ─▶ upstream_keys_expired, their user IDs (Q-RPM-1873), without deb.acceptExpiredKeys
//	other keys, the address itself asked ─▶ passed, and the test skips the stage: nothing asked is signed, no suite is known to it
//	keys, an answer that is no Release   ─▶ deb_release_invalid
//	keys that do not verify the Release  ─▶ deb_upstream_signature_invalid, the sentence of the fetch's refusal
//	a Valid-Until that has passed        ─▶ valid_until_passed, without deb.acceptExpiredReleases (Q-DEB-23062)
//	a key that verifies it               ─▶ passed: signedBy the key's user ID, signerExpired where it has expired since, and validUntil

// probeReleaseBytes bounds the Release the test reads, far above those of the presets' probes, some hundred kilobytes: the test holds it
// in memory, so it reads less than a fetch may (release.MaxBytes).
const probeReleaseBytes = 2 << 20

// probeKeysExpired is the stage's code of a form whose every key of deb.upstreamKeys has expired, the code of an RPM remote's too
// (Q-RPM-1873).
const probeKeysExpired = "upstream_keys_expired"

// Fact names of the stage Signature.
const (
	factUpstreamKeys = "upstreamKeys"
	factExpiredKey   = "expiredKey"
	factSignedBy     = "signedBy"
	// factSignerExpired is the day the key of signedBy expired, of a form that accepts expired keys.
	factSignerExpired = "signerExpired"
	// factValidUntil is the day of the release's Valid-Until, probeDatePassed behind one that has passed and probeDateAccepted behind that
	// where deb.acceptExpiredReleases takes it; "none" for a release without one.
	factValidUntil    = "validUntil"
	probeDatePassed   = ", date_passed"
	probeDateAccepted = ", accepted_by_setting"
)

var (
	_ formats.ProbeVerifier      = remoteAdapter{}
	_ formats.ProbeSignatureFile = remoteAdapter{}
)

// ProbeBodyBytes bounds the Release the stage Signature reads.
func (remoteAdapter) ProbeBodyBytes() int64 { return probeReleaseBytes }

// ProbeSignatureSuffix names Release.gpg beside the probe's Release.
func (remoteAdapter) ProbeSignatureSuffix() string { return ".gpg" }

// ProbeVerify judges the keys of the member and, where the test asked a Release, verifies it with the Release.gpg beside it.
func (remoteAdapter) ProbeVerify(a formats.ProbeAnswer, settings json.RawMessage) formats.ProbeVerdict {
	set := SettingsOf(settings)
	keys := set.Keys()
	if !keys.Set() {
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factUpstreamKeys, Value: "none"}}}
	}
	certs, err := certsOf(keys)
	if err != nil {
		return refusedRelease(nil, err)
	}
	now := time.Now()
	facts := []formats.ProbeFact{{Name: factUpstreamKeys, Value: strconv.Itoa(len(certs))}}
	if expired := openpgp.ExpiredKeys([]byte(keys.Armored), now); expired != nil && !keys.AcceptExpired {
		for _, n := range expired.Names {
			facts = append(facts, formats.ProbeFact{Name: factExpiredKey, Value: n})
		}
		return formats.ProbeVerdict{Facts: facts, Code: probeKeysExpired, Message: expired.Advice("deb.acceptExpiredKeys")}
	}
	sig := a.Signature
	if sig == nil {
		return formats.ProbeVerdict{Facts: facts}
	}
	rel, err := release.Parse(a.Body)
	if err != nil {
		return formats.ProbeVerdict{Facts: facts, Code: errs.CodeDebReleaseInvalid, Message: "GET " + a.Address + " answered no release document: " + err.Error()}
	}
	if sig.Status != http.StatusOK {
		return formats.ProbeVerdict{Facts: facts, Code: errs.CodeDebUpstreamSignatureInvalid, Message: "No key of deb.upstreamKeys verifies the " +
			"upstream's release document: GET " + sig.Address + " answered " + strconv.Itoa(sig.Status) + "."}
	}
	signer, err := openpgp.VerifyDetached(a.Body, sig.Body, certs, now, openpgp.Limits{})
	if err != nil {
		return refusedRelease(facts, releaseError(err, keys))
	}
	facts = append(facts, formats.ProbeFact{Name: factSignedBy, Value: nameOf(certs, signer)})
	for _, c := range certs {
		if end := c.ExpiredSince(now); c.Fingerprint == signer && !end.IsZero() {
			facts = append(facts, formats.ProbeFact{Name: factSignerExpired, Value: end.Format(time.DateOnly)})
		}
	}
	return judgeValidUntil(facts, rel, probedSuite(a.Address), now, set.AcceptExpiredReleases)
}

// judgeValidUntil says what the Valid-Until of a release that verified is and, as a fetch does, fails the stage for one that has passed
// unless the form takes it (Q-DEB-23062).
func judgeValidUntil(facts []formats.ProbeFact, rel *release.Release, suite string, now time.Time, accept bool) formats.ProbeVerdict {
	v := formats.ProbeVerdict{}
	until := "none"
	if !rel.ValidUntil.IsZero() {
		until = rel.ValidUntil.UTC().Format(time.DateOnly)
	}
	if e, passed := release.Expired(rel.CheckValidUntil(suite, now, false)); passed {
		until += probeDatePassed
		if accept {
			until += probeDateAccepted
		} else {
			v.Code, v.Message = release.ReasonValidUntilPassed, e.Advice()
		}
	}
	v.Facts = append(facts, formats.ProbeFact{Name: factValidUntil, Value: until})
	return v
}

// probedSuite is the suite whose Release the test asked, "" for an address that names none.
func probedSuite(address string) string {
	dir, isRelease := strings.CutSuffix(address, "/"+FileRelease)
	_, suite, below := strings.Cut(dir, "/"+dirDists+"/")
	if !isRelease || !below {
		return ""
	}
	return suite
}

// refusedRelease fails the stage as a fetch refuses the release: the code and the sentence of err.
func refusedRelease(facts []formats.ProbeFact, err error) formats.ProbeVerdict {
	v := formats.ProbeVerdict{Facts: facts, Code: errs.CodeDebUpstreamSignatureInvalid, Message: "deb.upstreamKeys do not read"}
	if e, ok := errs.As(err); ok && e.Code != errs.CodeInternal {
		v.Code, v.Message = e.Code, e.Detail
	}
	return v
}

// nameOf names the certificate with the fingerprint fp by its user ID, by the fingerprint where it has none (R-UI-283).
func nameOf(certs []openpgp.Certificate, fp string) string {
	for _, c := range certs {
		if strings.EqualFold(c.Fingerprint, fp) && c.UserID != "" {
			return c.UserID
		}
	}
	return fp
}
