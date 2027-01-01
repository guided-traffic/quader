package deb

import (
	"encoding/json"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The connection test's stage Signature of a Debian remote (R-DEB-020, R-UI-288, Q-DEB-1321, Q-DEB-76160). The test asks the Release of the
// suite the person names, of the first suite of deb.mirror.suites or of the preset's current release, and the stage its Release.gpg;
// where the archive has no Release or no Release.gpg it asks the InRelease beside it, which carries its signature. Without a suite it asks
// the archive's address. The stage judges deb.upstreamKeys as a fetch does:
//
//	no keys                              ─▶ passed: upstreamKeys none; APT verifies with the archive's own keyring
//	keys that have all expired           ─▶ upstream_keys_expired, their user IDs (Q-RPM-1873), without deb.acceptExpiredKeys
//	                                        both offer the keyring Quader ships that verifies the Release (Q-DEB-76170)
//	other keys, the address itself asked ─▶ passed, and the test skips the stage: nothing asked is signed, no suite is known to it
//	keys, an answer that is no Release   ─▶ deb_release_invalid
//	a Release.gpg past the test's 64 KiB ─▶ response_too_large
//	keys that do not verify the Release  ─▶ deb_upstream_signature_invalid, the sentence of the fetch's refusal
//	the Release of another suite         ─▶ deb_release_invalid
//	a Valid-Until that has passed        ─▶ valid_until_passed, without deb.acceptExpiredReleases (Q-DEB-23062)
//	a key that verifies it               ─▶ passed: signedBy the key's user ID, signerExpired where it has expired since, and validUntil

// probeReleaseBytes bounds the Release the test reads, far above those of the presets' probes, some hundred kilobytes: the test holds it
// in memory, so it reads less than a fetch may (release.MaxBytes).
const probeReleaseBytes = 2 << 20

// probeKeysExpired is the stage's code of a form whose every key of deb.upstreamKeys has expired, the code of an RPM remote's too
// (Q-RPM-1873).
const probeKeysExpired = "upstream_keys_expired"

// probeSignatureCut is the stage's code of a Release.gpg of which the test read a part alone, the test's own for an answer past a bound.
const probeSignatureCut = "response_too_large"

// Fact names of the stage Signature.
const (
	factUpstreamKeys = "upstreamKeys"
	factExpiredKey   = "expiredKey"
	factSignedBy     = "signedBy"
	valueUnnamedKey  = "unnamed_key" // signedBy of a key without a user ID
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
	_ formats.ProbePather        = remoteAdapter{}
)

// SettingsProbePath names the Release of the first suite a mirror keeps, "" without one.
func (remoteAdapter) SettingsProbePath(settings json.RawMessage) string {
	if s := SettingsOf(settings).Mirror.Suites; len(s) > 0 && suitePartRE.MatchString(s[0]) {
		return SuitePath(s[0], FileRelease)
	}
	return ""
}

// ProbeBodyBytes bounds the Release the stage Signature reads.
func (remoteAdapter) ProbeBodyBytes() int64 { return probeReleaseBytes }

// ProbeSignatureSuffix names Release.gpg beside the probe's Release.
func (remoteAdapter) ProbeSignatureSuffix() string { return ".gpg" }

// ProbeVerify judges the keys of the member and, where the test asked a release, verifies it: a Release with the Release.gpg beside it, an
// InRelease with the signature it carries.
func (remoteAdapter) ProbeVerify(a formats.ProbeAnswer, settings json.RawMessage) formats.ProbeVerdict {
	return probeVerdict(a, settings, shippedKeys())
}

// probeVerdict is the stage Signature's verdict, with the keyrings an offer may come from.
func probeVerdict(a formats.ProbeAnswer, settings json.RawMessage, shipped []shippedKeyring) formats.ProbeVerdict {
	now := time.Now()
	set := SettingsOf(settings)
	keys := set.Keys()
	if !keys.Set() {
		offer, _ := shippedOffer(a, shipped, now)
		return formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: factUpstreamKeys, Value: "none"}}, Offer: offer}
	}
	certs, err := certsOf(keys)
	if err != nil {
		return refusedRelease(nil, err)
	}
	facts := []formats.ProbeFact{{Name: factUpstreamKeys, Value: strconv.Itoa(len(certs))}}
	if expired := openpgp.ExpiredKeys([]byte(keys.Armored), now); expired != nil && !keys.AcceptExpired {
		for _, n := range expired.Names {
			facts = append(facts, formats.ProbeFact{Name: factExpiredKey, Value: n})
		}
		offer, note := shippedOffer(a, shipped, now)
		return formats.ProbeVerdict{
			Facts: facts, Code: probeKeysExpired, Offer: offer,
			Message: strings.TrimSpace(expired.Advice("deb.acceptExpiredKeys") + " " + note),
		}
	}
	if a.Signature == nil && !probedInline(a) {
		return formats.ProbeVerdict{Facts: facts}
	}
	rel, signer, refused := verifyProbed(a, certs, keys, now)
	if refused != nil {
		refused.Facts = facts
		return *refused
	}
	facts = append(facts, signerFacts(nameOf(certs, signer), signer)...)
	for _, c := range certs {
		if end := c.ExpiredSince(now); c.Fingerprint == signer && !end.IsZero() {
			facts = append(facts, formats.ProbeFact{Name: factSignerExpired, Value: end.Format(time.DateOnly)})
		}
	}
	suite := probedSuite(a.Address)
	if err := rel.CheckSuite(suite); err != nil {
		return refusedRelease(facts, releaseError(err, rows.UpstreamKeys{}))
	}
	return judgeValidUntil(facts, rel, suite, now, set.AcceptExpiredReleases)
}

// probedInline reports an answer that is the InRelease of a suite, which carries its signature.
func probedInline(a formats.ProbeAnswer) bool {
	return a.Body != nil && strings.HasSuffix(a.Address, "/"+FileInRelease)
}

// verifyProbed reads the release the test asked and verifies it as a fetch does, an InRelease with the signature it carries and a Release
// with the Release.gpg beside it: the release and the fingerprint of the key that verifies it, or the verdict that refuses it.
func verifyProbed(a formats.ProbeAnswer, certs []openpgp.Certificate, keys rows.UpstreamKeys, now time.Time) (*release.Release, string, *formats.ProbeVerdict) {
	refuse := func(err error) (*release.Release, string, *formats.ProbeVerdict) {
		v := refusedRelease(nil, releaseError(err, keys))
		return nil, "", &v
	}
	sig := a.Signature
	if sig == nil {
		// The verifier copies the signed text out of the document.
		if a.Charge != nil {
			if err := a.Charge(int64(len(a.Body))); err != nil {
				return refuse(err)
			}
		}
		rel, signer, err := release.Signed(a.Body, certs, now)
		if err != nil {
			return refuse(err)
		}
		return rel, signer, nil
	}
	rel, err := release.Parse(a.Body)
	switch {
	case err != nil:
		return nil, "", &formats.ProbeVerdict{Code: errs.CodeDebReleaseInvalid, Message: "GET " + a.Address + " answered no release document: " + err.Error()}
	case sig.Status != http.StatusOK:
		return nil, "", &formats.ProbeVerdict{Code: errs.CodeDebUpstreamSignatureInvalid, Message: "No key of deb.upstreamKeys verifies the " +
			"upstream's release document: GET " + sig.Address + " answered " + strconv.Itoa(sig.Status) + "."}
	case sig.Cut:
		return nil, "", &formats.ProbeVerdict{Code: probeSignatureCut, Message: "GET " + sig.Address + " answered more than the 64 KiB the test reads of a signature."}
	}
	signer, err := openpgp.VerifyDetached(a.Body, sig.Body, certs, now, openpgp.Limits{})
	if err != nil {
		return refuse(err)
	}
	return rel, signer, nil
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

// probedSuite is the suite whose Release or InRelease the test asked, "" for an address that names none. The last folder dists counts: the
// archive's own address may have one.
func probedSuite(address string) string {
	dir, file := path.Split(address)
	at := strings.LastIndex(dir, "/"+dirDists+"/")
	if file != FileRelease && file != FileInRelease || at < 0 {
		return ""
	}
	return strings.Trim(dir[at+len("/"+dirDists+"/"):], "/")
}

// refusedRelease fails the stage as a fetch refuses the release: the code and the sentence of err.
func refusedRelease(facts []formats.ProbeFact, err error) formats.ProbeVerdict {
	v := formats.ProbeVerdict{Facts: facts, Code: errs.CodeDebUpstreamSignatureInvalid, Message: "deb.upstreamKeys do not read"}
	if e, ok := errs.As(err); ok && e.Code != errs.CodeInternal {
		v.Code, v.Message = e.Code, e.Detail
	}
	return v
}

// signerFacts name the key that signed by its user ID; one without says so, and its fingerprint is a fact of its own, a detail on a
// screen (R-UI-283).
func signerFacts(name, fp string) []formats.ProbeFact {
	if name != fp {
		return []formats.ProbeFact{{Name: factSignedBy, Value: name}}
	}
	return []formats.ProbeFact{{Name: factSignedBy, Value: valueUnnamedKey}, {Name: factFingerprint, Value: fp}}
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
