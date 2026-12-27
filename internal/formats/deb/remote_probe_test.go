package deb

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_DEB_020_R_UI_288_TheConnectionTestsStageSignature: the stage judges deb.upstreamKeys first: keys that have all expired fail it
// with upstream_keys_expired and a fact expiredKey for each, whatever the test asked (Q-RPM-1873). A Release the test asked, as a preset's
// probe does, is verified with the Release.gpg beside it; a test of the archive's address, and a remote without keys, name no signer
// (Q-DEB-1321). Milliseconds; keys of 1 KB and a release of 100 bytes.
func TestR_DEB_020_R_UI_288_TheConnectionTestsStageSignature(t *testing.T) {
	now := time.Now()
	const addr = "https://packages.example.com/debian/"
	release := []byte("Suite: stable\nDate: " + now.UTC().Format(time.RFC1123) + "\nSHA256:\n " + strings.Repeat("0", 64) + " 1 main/binary-amd64/Packages\n")
	sig, err := openpgp.DetachSign(release, []*openpgp.Key{openpgptest.RSAKey(t)}, now)
	if err != nil {
		t.Fatal(err)
	}
	root := formats.ProbeAnswer{Address: addr, Status: http.StatusOK, ContentType: "text/html"}
	asked := func(body []byte, status int, gpg []byte) formats.ProbeAnswer {
		at := addr + "dists/stable/Release"
		return formats.ProbeAnswer{
			Address: at, Status: http.StatusOK, Body: body, Signature: &formats.ProbeAnswer{Address: at + ".gpg", Status: status, Body: gpg},
		}
	}
	member := func(keys ...string) json.RawMessage {
		raw, err := json.Marshal(map[string]string{"upstreamKeys": strings.Join(keys, "\n")})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	signer := string(openpgptest.RSAPublicArmored(t))
	other := openpgptest.PublicOf(t, "Another vendor", "keys@example.com", now.Add(-48*time.Hour), 0)
	expired := openpgptest.PublicOf(t, "Vendor 2022", "keys@example.com", now.Add(-1000*24*time.Hour), 365*24*time.Hour)

	for name, c := range map[string]struct {
		a       formats.ProbeAnswer
		member  json.RawMessage
		code    string
		says    string
		expired []string
		signed  bool
	}{
		"the address with an expired key":      {root, member(expired), "upstream_keys_expired", "has expired", []string{"Vendor 2022 <keys@example.com>"}, false},
		"a release with an expired key":        {asked(release, http.StatusOK, sig), member(expired), "upstream_keys_expired", "has expired", []string{"Vendor 2022 <keys@example.com>"}, false},
		"the address with a valid key":         {root, member(expired, signer), "", "", nil, false},
		"the address without keys":             {root, nil, "", "", nil, false},
		"a release without keys":               {asked(release, http.StatusOK, sig), nil, "", "", nil, false},
		"a release its key signed":             {asked(release, http.StatusOK, sig), member(expired, signer), "", "", nil, true},
		"a release another key signed":         {asked(release, http.StatusOK, sig), member(other), errs.CodeDebUpstreamSignatureInvalid, "unknown_key", nil, false},
		"a release without a signature":        {asked(release, http.StatusNotFound, nil), member(signer), errs.CodeDebUpstreamSignatureInvalid, "answered 404", nil, false},
		"a page in place of the release":       {asked([]byte("<html></html>"), http.StatusOK, sig), member(signer), errs.CodeDebReleaseInvalid, "dists/stable/Release", nil, false},
		"a signed release that is none of APT": {asked([]byte("Suite: stable\n"), http.StatusOK, nil), member(signer), errs.CodeDebReleaseInvalid, "dists/stable/Release", nil, false},
	} {
		v := remoteAdapter{f: New()}.ProbeVerify(c.a, c.member)
		var names []string
		signedBy := ""
		for _, f := range v.Facts {
			switch f.Name {
			case "expiredKey":
				names = append(names, f.Value)
			case "signedBy":
				signedBy = f.Value
			}
		}
		if v.Code != c.code || !strings.Contains(v.Message, c.says) || !slices.Equal(names, c.expired) || (signedBy != "") != c.signed {
			t.Errorf("%s: %+v, want %q", name, v, c.code)
		}
	}
}

// TestR_DEB_020_TheConnectionTestTakesAnExpiredKeyAsTheFetchDoes: with deb.acceptExpiredKeys the stage Signature verifies the Release with a
// key that has expired since, passes and names the key and the day it expired; without a Release the test asked it passes too (Q-DEB-7390).
// Without the setting it fails as ever, and its sentence names the setting. Milliseconds, a key of 1 KB and a release of 100 bytes.
func TestR_DEB_020_TheConnectionTestTakesAnExpiredKeyAsTheFetchDoes(t *testing.T) {
	created := time.Now().Add(-1000 * 24 * time.Hour)
	vendor := openpgptest.SignerOf(t, "Vendor 2022", "keys@example.com", created, 365*24*time.Hour)
	at := created.Add(30 * 24 * time.Hour)
	release := releaseText(at, "stable")
	addr := "https://packages.example.com/debian/dists/stable/Release"
	answer := formats.ProbeAnswer{
		Address: addr, Status: http.StatusOK, Body: release,
		Signature: &formats.ProbeAnswer{Address: addr + ".gpg", Status: http.StatusOK, Body: vendor.Detached(t, release, at)},
	}
	member := func(accept bool) json.RawMessage {
		raw, err := json.Marshal(map[string]any{"upstreamKeys": vendor.Public, "acceptExpiredKeys": accept})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	v := remoteAdapter{f: New()}.ProbeVerify(answer, member(true))
	want := []formats.ProbeFact{
		{Name: "upstreamKeys", Value: "1"},
		{Name: "signedBy", Value: "Vendor 2022 <keys@example.com>"},
		{Name: "signerExpired", Value: created.Add(365 * 24 * time.Hour).UTC().Format(time.DateOnly)},
		{Name: "validUntil", Value: "none"},
	}
	if v.Code != "" || !slices.Equal(v.Facts, want) {
		t.Errorf("with the setting: %+v, want the facts %+v", v, want)
	}
	if v := (remoteAdapter{f: New()}).ProbeVerify(formats.ProbeAnswer{Address: "https://packages.example.com/debian/", Status: http.StatusOK}, member(true)); v.Code != "" {
		t.Errorf("the address alone, with the setting: %+v", v)
	}
	if v := (remoteAdapter{f: New()}).ProbeVerify(answer, member(false)); v.Code != probeKeysExpired || !strings.Contains(v.Message, "(deb.acceptExpiredKeys)") {
		t.Errorf("without the setting: %+v", v)
	}
}

// TestR_DEB_020_R_UI_288_TheConnectionTestStatesTheValidUntil: the stage Signature says what the Valid-Until of the release it verified is,
// and fails for one that has passed exactly when the first fetch would: without deb.acceptExpiredReleases of the form (Q-DEB-23062).
// Milliseconds, releases of 150 bytes.
func TestR_DEB_020_R_UI_288_TheConnectionTestStatesTheValidUntil(t *testing.T) {
	now := time.Now()
	key := newTestKey(t)
	day := func(d time.Duration) string { return now.Add(d).UTC().Format(time.DateOnly) }
	const addr = "https://packages.example.com/debian/dists/bookworm-updates/Release"
	for name, c := range map[string]struct {
		until  time.Duration
		accept bool
		fact   string
		code   string
	}{
		"none":             {0, false, "none", ""},
		"ahead":            {72 * time.Hour, false, day(72 * time.Hour), ""},
		"passed":           {-72 * time.Hour, false, day(-72*time.Hour) + ", date_passed", "valid_until_passed"},
		"passed, accepted": {-72 * time.Hour, true, day(-72*time.Hour) + ", date_passed, accepted_by_setting", ""},
	} {
		doc := releaseText(now.Add(-96*time.Hour), "bookworm-updates")
		if c.until != 0 {
			doc = append([]byte("Valid-Until: "+now.Add(c.until).UTC().Format("Mon, 02 Jan 2006 15:04:05 MST")+"\n"), doc...)
		}
		sig, err := openpgp.DetachSign(doc, []*openpgp.Key{key.key}, now)
		if err != nil {
			t.Fatal(err)
		}
		member, err := json.Marshal(map[string]any{"upstreamKeys": key.public, "acceptExpiredReleases": c.accept})
		if err != nil {
			t.Fatal(err)
		}
		v := remoteAdapter{f: New()}.ProbeVerify(formats.ProbeAnswer{
			Address: addr, Status: http.StatusOK, Body: doc, Signature: &formats.ProbeAnswer{Address: addr + ".gpg", Status: http.StatusOK, Body: sig},
		}, member)
		if v.Code != c.code || !slices.Contains(v.Facts, formats.ProbeFact{Name: "validUntil", Value: c.fact}) {
			t.Errorf("%s: %+v, want %q and the date %q", name, v, c.code, c.fact)
		}
		if c.code != "" && !strings.HasPrefix(v.Message, "The release of bookworm-updates was valid until "+day(c.until)) {
			t.Errorf("%s: the message is %q", name, v.Message)
		}
	}
}
