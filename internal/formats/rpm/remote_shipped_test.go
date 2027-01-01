package rpm

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/keys"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile: without rpm.upstreamKeys, Leap 15.6's repomd.xml and its version 3
// signature as openSUSE serves them fail the stage Signature, and the openSUSE Project Signing Key Quader ships with the preset openSUSE
// is offered (Q-RPM-100): without asking repomd.xml.key, when openSUSE's own file holds the key's expired copy, and before a key file
// whose key verifies too. The offered key verifies the pair in rpm.upstreamKeys. At a time after the shipped key expires nothing is
// shipped to offer; a pair no shipped key signs gets none. Keys that have all expired get the same offer. Unit, milliseconds, keys/testdata (11,381, 827 and 1,687 bytes).
func TestR_RPM_018_AKeyQuaderShipsIsOfferedBeforeTheUpstreamsKeyFile(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("keys", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	ra := newRemoteAdapter(New())
	const addr = "https://downloadcontentcdn.opensuse.org/distribution/leap/15.6/repo/oss/repodata/repomd.xml"
	leap := func(key *formats.ProbeAnswer) formats.ProbeAnswer {
		return formats.ProbeAnswer{
			Address: addr, Status: http.StatusOK, Body: read("leap-15.6-repomd.xml"), Key: key,
			Signature: &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: read("leap-15.6-repomd.xml.asc")},
		}
	}
	keyFile := func(body []byte) *formats.ProbeAnswer {
		return &formats.ProbeAnswer{Address: addr + ".key", Status: http.StatusOK, Body: body}
	}
	const openSUSEKey = "AD485664E901B867051AB15F35A2F86E29B700A4"

	if ra.ProbeWantsKey(leap(nil), nil) {
		t.Error("the key file is asked though Quader ships the key")
	}
	var shipped string
	for name, a := range map[string]formats.ProbeAnswer{
		"no key file":                   leap(nil),
		"openSUSE's file, expired copy": leap(keyFile(read("leap-15.6-repomd.xml.key"))),
		"a key file whose key verifies": leap(keyFile(keys.OpenSUSE())),
	} {
		v := ra.ProbeVerify(a, nil)
		if v.Code != probeKeysMissing || v.Offer == nil || !strings.Contains(v.Message, "Quader ships the key") {
			t.Fatalf("%s: %+v", name, v)
		}
		shipped = v.Offer.Value
		of := map[string]string{}
		for _, f := range v.Offer.Facts {
			of[f.Name] = f.Value
		}
		if of[factShippedWith] != "openSUSE" || of[factFingerprint] != openSUSEKey || of[factOfferedKey] != "openSUSE Project Signing Key <opensuse@opensuse.org>" {
			t.Errorf("%s: the offer's facts %v", name, of)
		}
		if p := ra.ProbeVerify(a, keyMember(testKey{public: v.Offer.Value})); p.Code != "" {
			t.Errorf("%s: the offered key in rpm.upstreamKeys: %+v", name, p)
		}
	}

	// Keys that have all expired are offered the shipped one beside their names (Q-DEB-76170); a pair no shipped key signs offers none.
	expired := testKey{public: openpgptest.PublicOf(t, "Vendor 2022", "keys@example.com", time.Now().Add(-1000*24*time.Hour), 365*24*time.Hour)}
	v := ra.ProbeVerify(leap(nil), keyMember(expired))
	if v.Code != probeKeysExpired || v.Offer == nil || v.Offer.Value != shipped || !strings.Contains(v.Message, "Quader ships the key") {
		t.Errorf("expired keys where Quader ships the one that verifies: %+v", v)
	}

	// The shipped key expires on 2030-05-26: after it nothing is shipped to offer.
	if o, _ := shippedOffer(leap(nil), time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)); o != nil {
		t.Errorf("an expired shipped key is offered: %+v", o)
	}
	// A pair no shipped key signs.
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	own := formats.ProbeAnswer{
		Address: addr, Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)],
		Signature: &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)+".asc"]},
	}
	if o, _ := shippedOffer(own, time.Now()); o != nil {
		t.Errorf("a key Quader does not ship is offered as shipped: %+v", o)
	}
	if v := ra.ProbeVerify(own, keyMember(expired)); v.Code != probeKeysExpired || v.Offer != nil {
		t.Errorf("expired keys where no shipped key verifies: %+v", v)
	}
}
