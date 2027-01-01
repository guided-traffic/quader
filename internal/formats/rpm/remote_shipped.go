package rpm

import (
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The keys Quader ships for an upstream whose form holds none (formats/rpm.md Q-RPM-100) or only expired ones (Q-DEB-76170): the presets' rpm.upstreamKeys, the keys of
// the leaf internal/formats/rpm/keys, which the signatures ship as anchors too. Where the stage Signature fails for want of keys
// (Q-RPM-94) and the signature names one of them, the stage offers that key, with the preset that carries it, before the upstream's
// repomd.xml.key (Q-RPM-95): a key Quader ships is no trust on first use. Only a key that verifies the pair at the test, and that the
// keys field would keep (not expired, not revoked), is offered.

// factShippedWith names the preset whose keys hold an offered key Quader ships (Q-RPM-100); the form says so in place of the sentence
// to compare the fingerprint.
const factShippedWith = "shippedWith"

// shippedKeyring is the keys of one preset.
type shippedKeyring struct {
	preset string // the preset's display name, "openSUSE"
	certs  []openpgp.Certificate
}

// shippedKeys reads the presets' keys once. A preset's keys that do not read are left out: TestR_RPM_017_TheKeysOfThePresets holds
// them, and a keyring that is missing offers nothing, which is the stage without this offer.
var shippedKeys = sync.OnceValue(func() []shippedKeyring {
	var out []shippedKeyring
	for _, p := range upstreamPresets() {
		keys, err := keysOf(p.Settings)
		if err != nil || !keys.set() {
			continue
		}
		out = append(out, shippedKeyring{preset: p.DisplayName, certs: keys.certs})
	}
	return out
})

// shippedOffer is the key Quader ships that verifies the probe's pair at now, offered for rpm.upstreamKeys with its user ID,
// fingerprint, creation date and preset, and the sentence that says so; nil where no shipped key verifies it or the one that does
// would not be kept by the keys field at now (an expired key).
func shippedOffer(a formats.ProbeAnswer, now time.Time) (*formats.ProbeOffer, string) {
	s := a.Signature
	if s == nil || s.Body == nil {
		return nil, ""
	}
	for _, ring := range shippedKeys() {
		fp, err := openpgp.VerifyDetached(a.Body, s.Body, ring.certs, now, openpgp.Limits{})
		if err != nil {
			continue
		}
		for _, c := range ring.certs {
			if !strings.EqualFold(c.Fingerprint, fp) {
				continue
			}
			armored := openpgp.ArmorCertificates(c)
			if _, err := openpgp.ParseCertificates(armored, now, openpgp.Limits{MaxCertificateBytes: 64 << 10}); err != nil {
				return nil, ""
			}
			offer := offerOf(c, armored)
			offer.Facts = append(offer.Facts, formats.ProbeFact{Name: factShippedWith, Value: ring.preset})
			return offer, "Quader ships the key that verifies the upstream's repomd.xml with its preset " + ring.preset + ", " + nameOfCert(c) +
				" with the fingerprint " + c.Fingerprint + ", which is offered."
		}
	}
	return nil, ""
}

// offerOf is the offer of one key for rpm.upstreamKeys: the key alone, armored, with its user ID, fingerprint and creation date.
func offerOf(c openpgp.Certificate, armored []byte) *formats.ProbeOffer {
	return &formats.ProbeOffer{
		Setting: keysSetting, Value: string(armored),
		Facts: []formats.ProbeFact{
			{Name: factOfferedKey, Value: nameOfCert(c)},
			{Name: factFingerprint, Value: c.Fingerprint},
			{Name: factCreated, Value: c.Created.UTC().Format(time.DateOnly)},
		},
	}
}

// nameOfCert names a key by its user ID, by its fingerprint where it has none.
func nameOfCert(c openpgp.Certificate) string {
	if c.UserID == "" {
		return c.Fingerprint
	}
	return c.UserID
}
