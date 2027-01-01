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

// TestR_DEB_020_TheConnectionTestOfAPresetRefusesAnotherArchivesKey: the test of every preset's address asks a release, so a valid key that
// is not the archive's fails the stage Signature, as a fetch of that release would (Q-DEB-76160). Milliseconds, a key of 1 KB and a release of
// 100 bytes.
func TestR_DEB_020_TheConnectionTestOfAPresetRefusesAnotherArchivesKey(t *testing.T) {
	now := time.Now()
	archive := newTestKey(t)
	doc := releaseText(now, "stable")
	sig, err := openpgp.DetachSign(doc, []*openpgp.Key{archive.key}, now)
	if err != nil {
		t.Fatal(err)
	}
	other, err := json.Marshal(map[string]string{"upstreamKeys": openpgptest.PublicOf(t, "Another vendor", "keys@example.com", now.Add(-48*time.Hour), 0)})
	if err != nil {
		t.Fatal(err)
	}
	facts := New().Descriptor().Facts
	for _, p := range facts.UpstreamPresets {
		at := p.URL + facts.ProbePathFor(p.URL)
		a := formats.ProbeAnswer{Address: at, Status: http.StatusOK}
		if at != p.URL { // what the test hands the stage: an address that is no file holds nothing signed
			a.Body, a.Signature = doc, &formats.ProbeAnswer{Address: at + ".gpg", Status: http.StatusOK, Body: sig}
		}
		if v := (remoteAdapter{f: New()}).ProbeVerify(a, other); v.Code != errs.CodeDebUpstreamSignatureInvalid {
			t.Errorf("%s at %s: %+v, want %s", p.ID, at, v, errs.CodeDebUpstreamSignatureInvalid)
		}
	}
}

// TestR_DEB_020_TheConnectionTestHoldsTheReleaseToItsSuite: a release the form's key signed passes the stage Signature as the release of the
// suite the test asked, by its Suite or its Codename, and fails as a fetch refuses it where it is another suite's, whichever document it
// was read from and wherever the archive's address has a folder dists itself (Q-DEB-76160). Milliseconds, a key of 1 KB and releases of
// 200 bytes.
func TestR_DEB_020_TheConnectionTestHoldsTheReleaseToItsSuite(t *testing.T) {
	now := time.Now()
	key := newTestKey(t)
	doc := []byte(strings.Replace(string(releaseText(now, "stable")), "Codename: stable", "Codename: trixie", 1))
	sig, err := openpgp.DetachSign(doc, []*openpgp.Key{key.key}, now)
	if err != nil {
		t.Fatal(err)
	}
	inline, err := openpgp.ClearSign(doc, []*openpgp.Key{key.key}, now)
	if err != nil {
		t.Fatal(err)
	}
	member, err := json.Marshal(map[string]string{"upstreamKeys": key.public})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ base, suite, code string }{
		{"https://packages.example.com/debian/", "stable", ""},
		{"https://packages.example.com/debian/", "trixie", ""},
		{"https://packages.example.com/debian/", "bookworm", errs.CodeDebReleaseInvalid},
		{"https://packages.example.com/dists/debian/", "stable", ""},
	} {
		at := c.base + "dists/" + c.suite + "/Release"
		in := c.base + "dists/" + c.suite + "/InRelease"
		for name, a := range map[string]formats.ProbeAnswer{
			"Release":   {Address: at, Status: http.StatusOK, Body: doc, Signature: &formats.ProbeAnswer{Address: at + ".gpg", Status: http.StatusOK, Body: sig}},
			"InRelease": {Address: in, Status: http.StatusOK, Body: inline},
		} {
			v := remoteAdapter{f: New()}.ProbeVerify(a, member)
			signed := slices.ContainsFunc(v.Facts, func(f formats.ProbeFact) bool { return f.Name == "signedBy" })
			if v.Code != c.code || !signed || c.code != "" && !strings.Contains(v.Message, `"`+c.suite+`"`) {
				t.Errorf("%s of %s below %s: %+v, want %q", name, c.suite, c.base, v, c.code)
			}
		}
	}
}

// TestR_DEB_020_TheConnectionTestReadsAnInRelease: an InRelease the test asked where the archive has no Release is verified by the signature it
// carries; another key, an altered text and a page in its place fail the stage as a fetch refuses them (Q-DEB-76160). Milliseconds, keys
// of 1 KB and a release of 200 bytes.
func TestR_DEB_020_TheConnectionTestReadsAnInRelease(t *testing.T) {
	now := time.Now()
	key := newTestKey(t)
	inline, err := openpgp.ClearSign(releaseText(now, "stable"), []*openpgp.Key{key.key}, now)
	if err != nil {
		t.Fatal(err)
	}
	other := openpgptest.PublicOf(t, "Another vendor", "keys@example.com", now.Add(-48*time.Hour), 0)
	for name, c := range map[string]struct {
		body []byte
		keys string
		code string
	}{
		"its key":             {inline, key.public, ""},
		"another key":         {inline, other, errs.CodeDebUpstreamSignatureInvalid},
		"an altered text":     {[]byte(strings.Replace(string(inline), "Origin: test", "Origin: tost", 1)), key.public, errs.CodeDebUpstreamSignatureInvalid},
		"a page in its place": {[]byte("<html></html>"), key.public, errs.CodeDebUpstreamSignatureInvalid},
		"without keys":        {inline, "", ""},
	} {
		member, err := json.Marshal(map[string]string{"upstreamKeys": c.keys})
		if err != nil {
			t.Fatal(err)
		}
		v := remoteAdapter{f: New()}.ProbeVerify(formats.ProbeAnswer{
			Address: "https://packages.example.com/debian/dists/stable/InRelease", Status: http.StatusOK, Body: c.body,
		}, member)
		signed := slices.ContainsFunc(v.Facts, func(f formats.ProbeFact) bool { return f.Name == "signedBy" })
		if v.Code != c.code || signed != (name == "its key") {
			t.Errorf("%s: %+v, want %q", name, v, c.code)
		}
	}
}

// TestR_DEB_020_TheConnectionTestSaysThatItReadNoWholeSignature: a Release.gpg past what the test reads of it fails the stage with that
// bound, never as a key that verifies nothing (Q-DEB-76160). Milliseconds, a signature of 1 KB.
func TestR_DEB_020_TheConnectionTestSaysThatItReadNoWholeSignature(t *testing.T) {
	now := time.Now()
	key := newTestKey(t)
	member, err := json.Marshal(map[string]string{"upstreamKeys": key.public})
	if err != nil {
		t.Fatal(err)
	}
	const at = "https://packages.example.com/debian/dists/stable/Release"
	v := remoteAdapter{f: New()}.ProbeVerify(formats.ProbeAnswer{
		Address: at, Status: http.StatusOK, Body: releaseText(now, "stable"),
		Signature: &formats.ProbeAnswer{Address: at + ".gpg", Status: http.StatusOK, Body: []byte("-----BEGIN PGP SIGNATURE-----\n"), Cut: true},
	}, member)
	if v.Code != "response_too_large" || !strings.Contains(v.Message, at+".gpg") || !strings.Contains(v.Message, "64 KiB") {
		t.Errorf("a signature of which the test read a part: %+v", v)
	}
}

// TestR_DEB_020_WhatTheConnectionTestAsksWithoutANamedSuite: the release of the first suite the mirror keeps goes before the preset's, and
// an address of no preset is asked itself (Q-DEB-76160). Microseconds, no key.
func TestR_DEB_020_WhatTheConnectionTestAsksWithoutANamedSuite(t *testing.T) {
	e := formats.CatalogEntry(New())
	const debian, other = "https://deb.debian.org/debian/", "https://packages.example.com/debian/"
	for _, c := range []struct{ url, member, want string }{
		{debian, `{"mirror":{"suites":["bookworm/updates","trixie"]}}`, "dists/bookworm/updates/Release"},
		{debian, `{"mirror":{"suites":[]}}`, "dists/stable/Release"},
		{other, `{"mirror":{"suites":["jammy"]}}`, "dists/jammy/Release"},
		{other, ``, ""},
		{other, `{"mirror":{"suites":["a/../../b"]}}`, ""},
	} {
		if got := e.ProbePathOf(c.url, json.RawMessage(c.member)); got != c.want {
			t.Errorf("%s with %s asks %q, want %q", c.url, c.member, got, c.want)
		}
	}
	for path, want := range map[string]bool{
		"dists/bookworm/Release": true, "dists/stable-security/Release": true, "dists/bookworm/updates/Release": true,
		"dists/-x/Release": false, "dists/book worm/Release": false, "dists/Release": false, "dists/bookworm/main/binary-amd64/Packages": false,
	} {
		if got := e.BelowPath(path); got != want {
			t.Errorf("the test takes %q: %v, want %v", path, got, want)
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

// TestR_DEB_020_TheConnectionTestOffersTheKeysQuaderShips: where the form holds no keys, or only keys that have expired, the stage
// Signature offers the whole keyring Quader ships that verifies the release it has read, with the key that does and the preset; taken
// into deb.upstreamKeys it verifies the release. A release no shipped keyring verifies, one without a signature and the archive's address
// get no offer (Q-DEB-76170). Milliseconds; keys of 1 KB stand in for the shipped keyrings.
func TestR_DEB_020_TheConnectionTestOffersTheKeysQuaderShips(t *testing.T) {
	now := time.Now()
	current := openpgptest.SignerOf(t, "Archive 2027", "keys@example.com", now.Add(-48*time.Hour), 0)
	older := openpgptest.PublicOf(t, "Archive 2024", "keys@example.com", now.Add(-72*time.Hour), 0)
	expired := openpgptest.PublicOf(t, "Archive 2022", "keys@example.com", now.Add(-1000*24*time.Hour), 365*24*time.Hour)
	ring := func(preset string, keys ...string) shippedKeyring {
		text := []byte(strings.Join(keys, "\n"))
		certs, err := openpgp.ParseStoredArchiveKeys(text, openpgp.Limits{}, openpgp.KeyPolicy{})
		if err != nil {
			t.Fatal(err)
		}
		return shippedKeyring{preset: preset, armored: text, certs: certs}
	}
	foreign := ring("Ubuntu", openpgptest.PublicOf(t, "Another archive", "keys@example.com", now.Add(-48*time.Hour), 0))
	shipped := []shippedKeyring{foreign, ring("Debian", older, current.Public)}
	member := func(keys string) json.RawMessage {
		raw, err := json.Marshal(map[string]string{"upstreamKeys": keys})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	const at = "https://mirror.example.com/debian/dists/stable/Release"
	release := []byte("Suite: stable\nDate: " + now.UTC().Format(time.RFC1123) + "\nSHA256:\n " + strings.Repeat("0", 64) + " 1 main/binary-amd64/Packages\n")
	signed := formats.ProbeAnswer{
		Address: at, Status: http.StatusOK, Body: release,
		Signature: &formats.ProbeAnswer{Address: at + ".gpg", Status: http.StatusOK, Body: current.Detached(t, release, now)},
	}
	inline := formats.ProbeAnswer{
		Address: "https://mirror.example.com/debian/dists/stable/InRelease", Status: http.StatusOK, Body: current.Clear(t, release, now),
	}
	unsigned := signed
	unsigned.Signature = &formats.ProbeAnswer{Address: at + ".gpg", Status: http.StatusNotFound}
	address := formats.ProbeAnswer{Address: "https://mirror.example.com/debian/", Status: http.StatusOK}

	for name, c := range map[string]struct {
		keys json.RawMessage
		code string
	}{"no keys": {nil, ""}, "expired keys": {member(expired), probeKeysExpired}} {
		v := probeVerdict(signed, c.keys, shipped)
		if v.Code != c.code || v.Offer == nil || v.Offer.Setting != "/deb/upstreamKeys" || v.Offer.Value != older+"\n"+current.Public {
			t.Fatalf("%s: %+v", name, v)
		}
		of := map[string]string{}
		for _, f := range v.Offer.Facts {
			of[f.Name] = f.Value
		}
		if of["offeredKey"] != "Archive 2027 <keys@example.com>" || of["offeredKeys"] != "2" || of["shippedWith"] != "Debian" || of["fingerprint"] == "" || of["created"] == "" {
			t.Errorf("%s: the offer's facts %v", name, of)
		}
		// The same of an InRelease, which the test reads where the archive has no Release.
		if in := probeVerdict(inline, c.keys, shipped); in.Code != c.code || in.Offer == nil || in.Offer.Value != v.Offer.Value {
			t.Errorf("%s, an InRelease: %+v", name, in)
		}
		if p := probeVerdict(signed, member(v.Offer.Value), shipped); p.Code != "" || p.Offer != nil {
			t.Errorf("%s: the offered keys in deb.upstreamKeys: %+v", name, p)
		}
		for what, a := range map[string]formats.ProbeAnswer{"no signature": unsigned, "the address": address} {
			if v := probeVerdict(a, c.keys, shipped); v.Code != c.code || v.Offer != nil {
				t.Errorf("%s, %s: %+v", name, what, v)
			}
		}
		if v := probeVerdict(signed, c.keys, []shippedKeyring{foreign}); v.Code != c.code || v.Offer != nil {
			t.Errorf("%s, a release no shipped key verifies: %+v", name, v)
		}
	}

	// The shipped keyrings themselves: the two archives', in this order.
	if s := shippedKeys(); len(s) != 2 || s[0].preset != "Debian" || s[1].preset != "Ubuntu" {
		t.Errorf("the shipped keyrings: %+v", s)
	}
}

// TestR_DEB_020_ASignerWithoutAUserIDIsSaidSo: the stage Signature names the key by its user ID; of a key without one it says that, and the
// fingerprint is a fact of its own, which a screen keeps as a detail (R-UI-283).
func TestR_DEB_020_ASignerWithoutAUserIDIsSaidSo(t *testing.T) {
	if got := signerFacts("Vendor <keys@example.com>", "0A1B"); !slices.Equal(got, []formats.ProbeFact{{Name: "signedBy", Value: "Vendor <keys@example.com>"}}) {
		t.Errorf("a named key: %+v", got)
	}
	if got := signerFacts("0A1B", "0A1B"); !slices.Equal(got, []formats.ProbeFact{{Name: "signedBy", Value: "unnamed_key"}, {Name: "fingerprint", Value: "0A1B"}}) {
		t.Errorf("a key without a user ID: %+v", got)
	}
}
