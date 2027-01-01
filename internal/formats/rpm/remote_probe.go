package rpm

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The connection test of an RPM remote (R-RPM-018, Q-RPM-63, Q-ARCH-1339). The test asks the probe's repomd.xml: the preset's root
// below a preset's URL, <url>repodata/repomd.xml below any other. The stage Format reads the answer for what it says of the address
// (the hint); the stage Signature reads repomd.xml whole and, beside it, repomd.xml.asc, and verifies the pair with rpm.upstreamKeys
// as the remote's snapshot does (remote_snapshot.go). Without keys, an upstream that signs with a signature Quader verifies fails the
// stage (Q-RPM-94), and the test asks repomd.xml.key beside it too: a key there that verifies the pair is offered for
// rpm.upstreamKeys, with what a person compares before taking it (Q-RPM-95, Q-REPO-678).
//
//	Format     the hint of probe_hint.go
//	Signature  repomd.xml unread                     ─▶ rpm_repomd_unreadable
//	           no keys, no signature a key checks    ─▶ passed: upstreamKeys none (signatureVersion for a version Quader does not read)
//	           no keys, a version 3, 4 or 6 one      ─▶ rpm_upstream_keys_missing; the key Quader ships offered where it verifies
//	                                                    (Q-RPM-100), else the key of repomd.xml.key where it verifies
//	           keys that have all expired            ─▶ upstream_keys_expired, their user IDs (Q-RPM-1873), without rpm.acceptExpiredKeys;
//	                                                    the key Quader ships offered where it verifies (Q-DEB-76170)
//	           keys, no pair                         ─▶ rpm_upstream_signature_invalid, the sentence of the remote's refusal, the key the signature names
//	           keys verify it                        ─▶ passed: signedBy the key's user ID, signerExpired where it has expired since

// probeRepoMDBytes bounds the repomd.xml the stage Signature reads: openSUSE Leap 16.0's is 14,414 bytes, the largest of the presets'
// probes on 2026-12-17.
const probeRepoMDBytes = 1 << 20

// probeRepoMDUnreadable is the stage's code of an answer that is no repomd.xml Quader reads.
const probeRepoMDUnreadable = "rpm_repomd_unreadable"

// probeKeysMissing is the stage's code of an upstream that signs its repomd.xml for a form without rpm.upstreamKeys (Q-RPM-94).
const probeKeysMissing = "rpm_upstream_keys_missing"

// probeKeysExpired is the stage's code of a form whose every key of rpm.upstreamKeys has expired, the code of a Debian remote's too
// (Q-RPM-1873).
const probeKeysExpired = "upstream_keys_expired"

// keysSetting is the pointer of rpm.upstreamKeys, which the stage offers the upstream's key for (Q-RPM-95).
const keysSetting = "/rpm/upstreamKeys"

// Fact names of the stage Signature and of its offer.
const (
	factDataFiles        = "dataFiles"
	factUpstreamKeys     = "upstreamKeys"
	factExpiredKey       = "expiredKey"
	factSignedBy         = "signedBy"
	valueUnnamedKey      = "unnamed_key"   // signedBy of a key without a user ID
	factSignerExpired    = "signerExpired" // the day the key of signedBy expired, of a form that accepts expired keys
	factSignatureVersion = "signatureVersion"
	factOfferedKey       = "offeredKey"
	factFingerprint      = "fingerprint"
	factCreated          = "created"
)

var (
	_ formats.ProbeVerifier      = remoteAdapter{}
	_ formats.ProbeSignatureFile = remoteAdapter{}
	_ formats.ProbeKeyFile       = remoteAdapter{}
)

// ProbeBodyBytes bounds the repomd.xml the stage Signature reads.
func (remoteAdapter) ProbeBodyBytes() int64 { return probeRepoMDBytes }

// ProbeSignatureSuffix names repomd.xml.asc beside the probe's repomd.xml.
func (remoteAdapter) ProbeSignatureSuffix() string { return ".asc" }

// ProbeKeySuffix names repomd.xml.key beside the probe's repomd.xml, where an upstream conventionally publishes its key.
func (remoteAdapter) ProbeKeySuffix() string { return ".key" }

// ProbeWantsKey asks repomd.xml.key only where the stage fails for want of keys: the form holds none and the upstream signs with a
// signature Quader verifies (Q-RPM-94, Q-RPM-95), and no key Quader ships verifies it, which the stage offers instead (Q-RPM-100).
func (remoteAdapter) ProbeWantsKey(a formats.ProbeAnswer, settings json.RawMessage) bool {
	keys, err := keysOf(settings)
	if err != nil || keys.set() || !verifiableSignature(a.Signature) {
		return false
	}
	offer, _ := shippedOffer(a, time.Now())
	return offer == nil
}

// ProbeVerify reads the probe's repomd.xml and verifies it with repomd.xml.asc and the keys of the member (R-RPM-017, R-RPM-018).
func (remoteAdapter) ProbeVerify(a formats.ProbeAnswer, settings json.RawMessage) formats.ProbeVerdict {
	md, err := readRepoMD(a.Body)
	if err != nil {
		return formats.ProbeVerdict{Code: probeRepoMDUnreadable, Message: "GET " + a.Address + " answered a document that " + refusedFor(err)}
	}
	facts := []formats.ProbeFact{{Name: factDataFiles, Value: strconv.Itoa(len(md.Data))}}
	keys, err := keysOf(settings)
	if err != nil {
		return signatureVerdict(facts, "rpm.upstreamKeys do not read: "+detailOf(err))
	}
	if !keys.set() {
		return withoutKeys(a, append(facts, formats.ProbeFact{Name: factUpstreamKeys, Value: "none"}))
	}
	facts = append(facts, formats.ProbeFact{Name: factUpstreamKeys, Value: strconv.Itoa(len(keys.certs))})
	now := time.Now()
	if expired := openpgp.ExpiredKeys([]byte(keys.text), now); expired != nil && !keys.acceptExpired {
		for _, n := range expired.Names {
			facts = append(facts, formats.ProbeFact{Name: factExpiredKey, Value: n})
		}
		offer, note := shippedOffer(a, now)
		return formats.ProbeVerdict{
			Facts: facts, Code: probeKeysExpired, Offer: offer,
			Message: strings.TrimSpace(expired.Advice("rpm.acceptExpiredKeys") + " " + note),
		}
	}
	var sig []byte
	switch s := a.Signature; {
	case s == nil || s.Status == http.StatusNotFound || s.Status == http.StatusGone:
	case s.Status != http.StatusOK:
		return signatureVerdict(facts, "No key of rpm.upstreamKeys verifies the upstream's repomd.xml: GET "+s.Address+" answered "+
			strconv.Itoa(s.Status)+".")
	case s.Cut:
		return signatureVerdict(facts, "No key of rpm.upstreamKeys verifies the upstream's repomd.xml: its repomd.xml.asc is larger than "+
			"the test reads.")
	default:
		sig = s.Body
	}
	signer, err := verifyPair(a.Body, sig, keys)
	if err != nil {
		return signatureVerdict(facts, detailOf(err))
	}
	facts = append(facts, signerFacts(keys.nameOf(signer), signer)...)
	for _, c := range keys.certs {
		if end := c.ExpiredSince(now); c.Fingerprint == signer && !end.IsZero() {
			facts = append(facts, formats.ProbeFact{Name: factSignerExpired, Value: end.Format(time.DateOnly)})
		}
	}
	return formats.ProbeVerdict{Facts: facts}
}

// withoutKeys is the stage of a form without rpm.upstreamKeys (Q-RPM-94): it passes where the upstream signs nothing, or signs only
// with a signature packet of a version Quader does not read, which no key would make it check; it fails with
// rpm_upstream_keys_missing where the upstream signs with a version Quader verifies, 3 (openSUSE's, Q-RPM-89), 4 or 6, offering the
// key Quader ships that verifies it (Q-RPM-100), or else the key of repomd.xml.key that does (Q-RPM-95).
func withoutKeys(a formats.ProbeAnswer, facts []formats.ProbeFact) formats.ProbeVerdict {
	s := a.Signature
	if !verifiableSignature(s) {
		if v := signatureVersions(s); v != "" {
			facts = append(facts, formats.ProbeFact{Name: factSignatureVersion, Value: v})
		}
		return formats.ProbeVerdict{Facts: facts}
	}
	offer, note := shippedOffer(a, time.Now())
	if offer == nil {
		offer, note = keyOffer(a)
	}
	return formats.ProbeVerdict{
		Facts: facts, Code: probeKeysMissing, Offer: offer,
		Message: "GET " + s.Address + " answered 200: the upstream signs its repomd.xml, and rpm.upstreamKeys holds no key to verify it " +
			"with, so Quader and its clients check the metadata by TLS alone" + namedKeys(s.Body) + ". " + note,
	}
}

// verifiableSignature reports a repomd.xml.asc that answered 200 whole and holds a signature a key could check (checkableSignature).
func verifiableSignature(s *formats.ProbeAnswer) bool {
	return s != nil && s.Status == http.StatusOK && !s.Cut && checkableSignature(s.Body)
}

// checkableSignature reports a repomd.xml.asc that holds a signature packet of a version the shared verifier reads, 3 (openSUSE's,
// Q-RPM-89), 4 or 6 (internal/openpgp), which a key of rpm.upstreamKeys could check: the one rule of the test's stage (Q-RPM-94) and of
// the settings page's notice (UncheckedRoots, api-and-ui.md Q-UI-2379).
func checkableSignature(asc []byte) bool {
	sigs, err := untrusted.OpenPGPSignatureFacts(asc)
	if err != nil {
		return false
	}
	for _, sig := range sigs {
		if sig.Version == 3 || sig.Version == 4 || sig.Version == 6 {
			return true
		}
	}
	return false
}

// signatureVersions are the versions of the signature packets of a repomd.xml.asc that answered 200, which the stage names where none
// is of a version Quader verifies; "" for an answer that is no signature Quader reads.
func signatureVersions(s *formats.ProbeAnswer) string {
	if s == nil || s.Status != http.StatusOK || s.Cut {
		return ""
	}
	sigs, err := untrusted.OpenPGPSignatureFacts(s.Body)
	if err != nil {
		return ""
	}
	var out []string
	for _, sig := range sigs {
		if v := strconv.Itoa(sig.Version); !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return strings.Join(out, ", ")
}

// keyOffer is the key of repomd.xml.key that verifies the pair, offered for rpm.upstreamKeys with its user ID, fingerprint and creation
// date (Q-RPM-95), and the sentence that says what the key file held. The key is offered only where it verifies the signature: a
// key file that is absent, larger than the test reads (64 KiB, the bound of rpm.upstreamKeys too), holds no key the form would keep,
// or holds no key that verifies the pair is named and offers nothing. The offered value is the verifying key alone, armored again,
// so nothing else of the file reaches the field.
func keyOffer(a formats.ProbeAnswer) (*formats.ProbeOffer, string) {
	k := a.Key
	switch {
	case k == nil:
		return nil, "No key is offered."
	case k.Status != http.StatusOK:
		return nil, "GET " + k.Address + " answered " + strconv.Itoa(k.Status) + ": no key is offered."
	case k.Cut:
		return nil, k.Address + " is larger than the 64 KiB the test reads: no key is offered."
	}
	now := time.Now()
	certs, err := openpgp.ParseArchiveKeys(k.Body, now, openpgp.Limits{MaxCertificateBytes: 64 << 10}, openpgp.KeyPolicy{})
	if err != nil {
		return nil, k.Address + " holds no key Quader takes (" + detailOf(err) + "): no key is offered."
	}
	fp, err := openpgp.VerifyDetached(a.Body, a.Signature.Body, certs, now, openpgp.Limits{})
	if err != nil {
		return nil, "No key of " + k.Address + " verifies the signature: no key is offered."
	}
	for _, c := range certs {
		if strings.EqualFold(c.Fingerprint, fp) {
			return offerOf(c, openpgp.ArmorCertificates(c)), k.Address + " holds the key that verifies it, " + nameOfCert(c) +
				" with the fingerprint " + c.Fingerprint + ", which is offered."
		}
	}
	return nil, "No key of " + k.Address + " verifies the signature: no key is offered."
}

// signerFacts name the key that signed by its user ID; one without says so, and its fingerprint is a fact of its own, a detail on a
// screen (R-UI-283).
func signerFacts(name, fp string) []formats.ProbeFact {
	if name != fp {
		return []formats.ProbeFact{{Name: factSignedBy, Value: name}}
	}
	return []formats.ProbeFact{{Name: factSignedBy, Value: valueUnnamedKey}, {Name: factFingerprint, Value: fp}}
}

// nameOf names the key of rpm.upstreamKeys with the fingerprint fp by its user ID, what a person recognises ("Rocky Enterprise Software
// Foundation - Release key 2022 <releng@rockylinux.org>"): a fingerprint is a detail on a screen (R-UI-283, Q-RPM-63). A key without a
// user ID is named by its fingerprint, the one name it has.
func (k upstreamKeys) nameOf(fp string) string {
	for _, c := range k.certs {
		if strings.EqualFold(c.Fingerprint, fp) && c.UserID != "" {
			return c.UserID
		}
	}
	return fp
}

// signatureVerdict fails the stage with rpm_upstream_signature_invalid and the sentence, keeping the facts learned.
func signatureVerdict(facts []formats.ProbeFact, why string) formats.ProbeVerdict {
	return formats.ProbeVerdict{Facts: facts, Code: errs.CodeRPMUpstreamSignatureInvalid, Message: why}
}
