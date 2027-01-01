package deb

import (
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/archivekeys"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The archive keyrings Quader ships, offered by the connection test's stage Signature to a remote that holds no keys or only keys that
// have expired (Q-DEB-76170): the keyrings of the presets. A keyring is offered whole, as a preset fills it in, and only where a key of
// it verifies the release the test has just read, so the offer never names a key for an archive whose metadata it does not verify.

// keysSetting is the pointer of deb.upstreamKeys, which the stage offers a keyring for.
const keysSetting = "/deb/upstreamKeys"

// Fact names of an offer: the key of the keyring that verifies the release, its fingerprint and its creation date, how many keys the
// keyring holds and the preset that carries it.
const (
	factOfferedKey  = "offeredKey"
	factFingerprint = "fingerprint"
	factCreated     = "created"
	factOfferedKeys = "offeredKeys"
	factShippedWith = "shippedWith"
)

// shippedKeyring is the keyring of one archive.
type shippedKeyring struct {
	preset  string // the display name of the preset that carries it, "Debian"
	armored []byte
	certs   []openpgp.Certificate
}

// shippedKeys reads the keyrings once. One that does not read is left out: TestR_REPO_062_TheArchiveKeys holds them, and a keyring that
// is missing offers nothing, which is the stage without this offer.
var shippedKeys = sync.OnceValue(func() []shippedKeyring {
	var out []shippedKeyring
	for _, r := range []shippedKeyring{{preset: "Debian", armored: archivekeys.Debian()}, {preset: "Ubuntu", armored: archivekeys.Ubuntu()}} {
		certs, err := openpgp.ParseStoredArchiveKeys(r.armored, openpgp.Limits{}, openpgp.KeyPolicy{})
		if err != nil {
			continue
		}
		r.certs = certs
		out = append(out, r)
	}
	return out
})

// shippedOffer is the first of the keyrings a key of which verifies the probe's release at now, offered for deb.upstreamKeys, and the
// sentence that says so; nil where none does.
func shippedOffer(a formats.ProbeAnswer, rings []shippedKeyring, now time.Time) (*formats.ProbeOffer, string) {
	if a.Signature == nil && !probedInline(a) {
		return nil, ""
	}
	for _, ring := range rings {
		_, fp, refused := verifyProbed(a, ring.certs, rows.UpstreamKeys{}, now)
		if refused != nil {
			continue
		}
		for _, c := range ring.certs {
			if !strings.EqualFold(c.Fingerprint, fp) {
				continue
			}
			name := nameOf(ring.certs, fp)
			return &formats.ProbeOffer{
				Setting: keysSetting, Value: string(ring.armored),
				Facts: []formats.ProbeFact{
					{Name: factOfferedKey, Value: name},
					{Name: factFingerprint, Value: c.Fingerprint},
					{Name: factCreated, Value: c.Created.UTC().Format(time.DateOnly)},
					{Name: factOfferedKeys, Value: strconv.Itoa(len(ring.certs))},
					{Name: factShippedWith, Value: ring.preset},
				},
			}, "Quader ships the keys of its preset " + ring.preset + ", which are offered: " + name + " verifies the upstream's release document."
		}
	}
	return nil, ""
}
