package rpm

import (
	"crypto"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ProtonMail/go-crypto/openpgp/packet"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/keys"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/internal/openpgp/openpgptest"
)

// TestR_RPM_018_TheConnectionTestsStages: the stage Signature reads the probe's repomd.xml and repomd.xml.asc beside it (Q-ARCH-1339):
// the key of rpm.upstreamKeys that verifies the pair is its fact, named by its user ID; another key, a missing or unreadable signature with keys, and a
// repomd.xml that does not read fail it with the remote's sentence, which names the key the signature names, by its key ID where the
// packet names no fingerprint, version 3 or a version 4 packet with the issuer key ID alone (Q-RPM-90); without keys it passes and says
// so where the upstream signs nothing (the rest without keys is TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered).
// The hint fails the stage Format for a web page and for a URL that is no root. Milliseconds; a root of one package.
func TestR_RPM_018_TheConnectionTestsStages(t *testing.T) {
	ra := newRemoteAdapter(New())
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	addr := remoteUpstream + "/" + repoMDPath(remoteRoot)
	sig := func(status int, body []byte) *formats.ProbeAnswer {
		return &formats.ProbeAnswer{Address: addr + ".asc", Status: status, Body: body}
	}
	answer := func(s *formats.ProbeAnswer) formats.ProbeAnswer {
		return formats.ProbeAnswer{Address: addr, Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)], Signature: s}
	}
	signed := sig(http.StatusOK, files[repoMDPath(remoteRoot)+".asc"])
	signedAt := openpgptest.RSACreated.Add(time.Hour)
	v3 := sig(http.StatusOK, openpgptest.SignV3(t, files[repoMDPath(remoteRoot)], packet.SigTypeBinary, crypto.SHA512, signedAt))
	v4KeyID := sig(http.StatusOK, openpgptest.ArmorSignature(t, openpgptest.SignV4KeyID(t, files[repoMDPath(remoteRoot)], signedAt)))
	facts := func(v formats.ProbeVerdict) map[string]string {
		m := map[string]string{}
		for _, f := range v.Facts {
			m[f.Name] = f.Value
		}
		return m
	}

	if ra.ProbeSignatureSuffix() != ".asc" || ra.ProbeBodyBytes() < int64(len(files[repoMDPath(remoteRoot)])) {
		t.Fatal("the stage asks no repomd.xml.asc, or reads less than a repomd.xml")
	}
	certs, err := openpgp.ParseCertificates([]byte(upstreamKey().public), time.Now(), openpgp.DefaultLimits())
	if err != nil || len(certs) != 1 || certs[0].UserID == "" {
		t.Fatalf("the upstream key: %v", err)
	}
	v := ra.ProbeVerify(answer(signed), keyMember(otherKey(), upstreamKey()))
	if f := facts(v); v.Code != "" || f[factSignedBy] != certs[0].UserID || f[factUpstreamKeys] != "2" || f[factDataFiles] != "3" {
		t.Fatalf("the right key: %+v", v)
	}
	for name, c := range map[string]struct {
		a      formats.ProbeAnswer
		member json.RawMessage
		code   string
		says   string
	}{
		"another key":       {answer(signed), keyMember(otherKey()), errs.CodeRPMUpstreamSignatureInvalid, strings.ToUpper(upstreamKey().fp)},
		"no signature":      {answer(sig(http.StatusNotFound, []byte("not found"))), keyMember(upstreamKey()), errs.CodeRPMUpstreamSignatureInvalid, "no repomd.xml.asc"},
		"a refused request": {answer(sig(http.StatusForbidden, nil)), keyMember(upstreamKey()), errs.CodeRPMUpstreamSignatureInvalid, "answered 403"},
		"a page":            {formats.ProbeAnswer{Address: addr, Status: http.StatusOK, Body: []byte("<html></html>")}, keyMember(upstreamKey()), probeRepoMDUnreadable, addr},
		"keys that do not read": {
			answer(signed), json.RawMessage(`{"upstreamKeys":"-----BEGIN PGP PUBLIC KEY BLOCK-----"}`),
			errs.CodeRPMUpstreamSignatureInvalid, "rpm.upstreamKeys do not read",
		},
		"a version 3 signature by another key": {
			answer(v3), keyMember(otherKey()), errs.CodeRPMUpstreamSignatureInvalid, "the key ID " + openpgptest.RSAFingerprint[24:],
		},
		"a version 4 signature that names only its key ID, by another key": {
			answer(v4KeyID), keyMember(otherKey()), errs.CodeRPMUpstreamSignatureInvalid, "the key ID " + openpgptest.RSAFingerprint[24:],
		},
	} {
		if v := ra.ProbeVerify(c.a, c.member); v.Code != c.code || !strings.Contains(v.Message, c.says) {
			t.Errorf("%s: %+v, want %s saying %q", name, v, c.code, c.says)
		}
	}
	rsaMember, err := json.Marshal(map[string]string{"upstreamKeys": string(openpgptest.RSAPublicArmored(t))})
	if err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*formats.ProbeAnswer{"a version 3 signature": v3, "a version 4 signature with its key ID alone": v4KeyID} {
		if v := ra.ProbeVerify(answer(s), rsaMember); v.Code != "" || facts(v)[factSignedBy] == "" {
			t.Errorf("%s by the key: %+v", name, v)
		}
	}
	if v := ra.ProbeVerify(answer(sig(http.StatusNotFound, nil)), nil); v.Code != "" || facts(v)[factUpstreamKeys] != "none" || v.Offer != nil {
		t.Errorf("without keys, an upstream that signs nothing: %+v", v)
	}

	for _, c := range []struct {
		a    formats.ProbeAnswer
		code string
	}{
		{formats.ProbeAnswer{Address: addr, Status: http.StatusOK, ContentType: "text/html", Body: []byte("<html>")}, HintRootExpected},
		{formats.ProbeAnswer{Address: addr, Status: http.StatusNotFound, ContentType: "text/html", Body: []byte("<html>")}, HintRootAbsent},
		{formats.ProbeAnswer{Address: addr, Status: http.StatusOK, ContentType: "text/xml", Body: files[repoMDPath(remoteRoot)]}, ""},
		{formats.ProbeAnswer{Address: addr, Status: http.StatusForbidden}, ""},
	} {
		h, ok := ra.ProbeHint(c.a)
		if h.Code != c.code || ok != (c.code != "") || (ok && !strings.HasPrefix(h.Message, addr)) {
			t.Errorf("the hint of %d %s: %+v %v, want %q", c.a.Status, c.a.ContentType, h, ok, c.code)
		}
	}
}

// TestR_RPM_018_TheConnectionTestNamesAnExpiredKey: where every key of rpm.upstreamKeys has expired, the stage Signature fails with
// upstream_keys_expired and a fact expiredKey for each key's user ID, whatever the upstream's signature is; beside a valid key the pair
// is verified as ever (Q-RPM-1873). Milliseconds; keys of 1 KB made by the test.
func TestR_RPM_018_TheConnectionTestNamesAnExpiredKey(t *testing.T) {
	ra := newRemoteAdapter(New())
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	addr := remoteUpstream + "/" + repoMDPath(remoteRoot)
	answer := formats.ProbeAnswer{
		Address: addr, Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)],
		Signature: &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)+".asc"]},
	}
	now := time.Now()
	expired := testKey{public: openpgptest.PublicOf(t, "Vendor 2022", "keys@example.com", now.Add(-1000*24*time.Hour), 365*24*time.Hour)}
	older := testKey{public: openpgptest.PublicOf(t, "Vendor 2020", "keys@example.com", now.Add(-2000*24*time.Hour), 365*24*time.Hour)}
	unsigned := answer
	unsigned.Signature = &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusNotFound}
	for name, a := range map[string]formats.ProbeAnswer{"signed": answer, "unsigned": unsigned} {
		v := ra.ProbeVerify(a, keyMember(older, expired))
		var names []string
		for _, f := range v.Facts {
			if f.Name == "expiredKey" {
				names = append(names, f.Value)
			}
		}
		if v.Code != "upstream_keys_expired" || !slices.Equal(names, []string{"Vendor 2020 <keys@example.com>", "Vendor 2022 <keys@example.com>"}) ||
			!strings.Contains(v.Message, "have expired") || v.Offer != nil {
			t.Errorf("%s: %+v", name, v)
		}
	}
	if v := ra.ProbeVerify(answer, keyMember(expired, upstreamKey())); v.Code != "" {
		t.Errorf("an expired key beside the valid one: %+v", v)
	}
}

// TestR_RPM_018_TheConnectionTestTakesAnExpiredKeyAsTheFetchDoes: with rpm.acceptExpiredKeys the stage Signature verifies the pair with a
// key that has expired since, passes and names the key and the day it expired; without the setting its sentence names it (Q-RPM-14500).
// Milliseconds; a key of 1 KB made by the test.
func TestR_RPM_018_TheConnectionTestTakesAnExpiredKeyAsTheFetchDoes(t *testing.T) {
	created := time.Now().Add(-1000 * 24 * time.Hour)
	vendor := openpgptest.SignerOf(t, "Vendor 2022", "keys@example.com", created, 365*24*time.Hour)
	md := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))[repoMDPath(remoteRoot)]
	addr := remoteUpstream + "/" + repoMDPath(remoteRoot)
	answer := formats.ProbeAnswer{
		Address: addr, Status: http.StatusOK, Body: md,
		Signature: &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: vendor.Detached(t, md, created.Add(30*24*time.Hour))},
	}
	for _, accept := range []bool{true, false} {
		member, err := json.Marshal(map[string]any{"upstreamKeys": vendor.Public, "acceptExpiredKeys": accept})
		if err != nil {
			t.Fatal(err)
		}
		v := newRemoteAdapter(New()).ProbeVerify(answer, member)
		got := map[string]string{}
		for _, f := range v.Facts {
			got[f.Name] = f.Value
		}
		switch {
		case accept && (v.Code != "" || got[factSignedBy] != "Vendor 2022 <keys@example.com>" ||
			got[factSignerExpired] != created.Add(365*24*time.Hour).UTC().Format(time.DateOnly)):
			t.Errorf("with the setting: %+v", v)
		case !accept && (v.Code != probeKeysExpired || !strings.Contains(v.Message, "(rpm.acceptExpiredKeys)")):
			t.Errorf("without the setting: %+v", v)
		}
	}
}

// TestR_RPM_018_ThePresets: the six presets register with the class remote, Rocky Linux the default, each with the probe of one of its
// roots; Rocky Linux, AlmaLinux, CentOS Stream and openSUSE carry their distribution's keys as rpm.upstreamKeys, which a remote reads,
// openSUSE SUSE's beside its own (Q-RPM-97), and Fedora and EPEL none (H-4001). The keys themselves are pinned in
// internal/formats/rpm/keys. Milliseconds.
func TestR_RPM_018_ThePresets(t *testing.T) {
	want := []struct {
		id, url, probe string
		keys           []byte
	}{
		{"rocky", "https://dl.rockylinux.org/pub/rocky/", "10/BaseOS/x86_64/os/repodata/repomd.xml", keys.Rocky()},
		{"almalinux", "https://repo.almalinux.org/almalinux/", "10/BaseOS/x86_64/os/repodata/repomd.xml", keys.AlmaLinux()},
		{"centos-stream", "https://mirror.stream.centos.org/", "10-stream/BaseOS/x86_64/os/repodata/repomd.xml", keys.CentOS()},
		{"fedora", "https://dl.fedoraproject.org/pub/fedora/linux/", "development/rawhide/Everything/x86_64/os/repodata/repomd.xml", nil},
		{"epel", "https://dl.fedoraproject.org/pub/epel/", "10/Everything/x86_64/repodata/repomd.xml", nil},
		{"opensuse", "https://downloadcontentcdn.opensuse.org/", "tumbleweed/repo/oss/repodata/repomd.xml", slices.Concat(keys.OpenSUSE(), keys.SUSE())},
	}
	got := New().Descriptor().UpstreamPresets
	if len(got) != len(want) {
		t.Fatalf("%d presets, want %d", len(got), len(want))
	}
	for i, p := range got {
		w := want[i]
		if p.ID != w.id || p.URL != w.url || p.ProbePath != w.probe || p.Default != (i == 0) || len(p.ExtraHosts) != 0 {
			t.Errorf("preset %d = %s %s %s default %v hosts %v, want %s %s %s", i, p.ID, p.URL, p.ProbePath, p.Default, p.ExtraHosts, w.id, w.url, w.probe)
		}
		k, err := keysOf(p.Settings)
		switch {
		case err != nil:
			t.Errorf("%s: the keys do not read: %v", p.ID, err)
		case w.keys == nil && (k.set() || p.Settings != nil):
			t.Errorf("%s carries keys", p.ID)
		case w.keys != nil:
			pinned, err := openpgp.ParseStoredCertificates(w.keys, openpgp.Limits{})
			if err != nil || len(k.certs) != len(pinned) || len(pinned) == 0 {
				t.Errorf("%s carries %d keys, want the %d of its distribution (%v)", p.ID, len(k.certs), len(pinned), err)
			}
		}
	}
}

// TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered: without rpm.upstreamKeys, an upstream whose repomd.xml.asc holds a
// signature of a version Quader verifies, 4 or openSUSE's 3 (Q-RPM-89), fails the stage Signature with rpm_upstream_keys_missing and the
// test asks repomd.xml.key (Q-RPM-94); the key there that verifies the pair is offered for /rpm/upstreamKeys, armored alone, with its
// user ID, fingerprint and creation date (Q-RPM-95). A key file that is absent, larger than the test reads, no key, or a key that does
// not verify offers nothing; a signature packet of a version Quader does not read and a form with keys ask no key file. Milliseconds; a
// root of one package and keys of about 1 KB.
func TestR_RPM_018_ASigningUpstreamWithoutKeysIsNamedAndItsKeyOffered(t *testing.T) {
	ra := newRemoteAdapter(New())
	files := tree(upstreamKey(), newRemotePkg("libfoo", "1.0", "1.el10", "x86_64"))
	addr := remoteUpstream + "/" + repoMDPath(remoteRoot)
	signed := &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)+".asc"]}
	v3Sig := openpgptest.SignV3(t, files[repoMDPath(remoteRoot)], packet.SigTypeBinary, crypto.SHA512, time.Now().Add(-time.Hour))
	v3 := &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: v3Sig}
	v5 := &formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: []byte{0x88, 0x01, 0x05}}
	answer := func(sig, key *formats.ProbeAnswer) formats.ProbeAnswer {
		return formats.ProbeAnswer{Address: addr, Status: http.StatusOK, Body: files[repoMDPath(remoteRoot)], Signature: sig, Key: key}
	}
	keyFile := func(status int, body string, cut bool) *formats.ProbeAnswer {
		return &formats.ProbeAnswer{Address: addr + ".key", Status: status, Body: []byte(body), Cut: cut}
	}

	if ra.ProbeKeySuffix() != ".key" {
		t.Fatalf("the key file is %q, want repomd.xml.key", ra.ProbeKeySuffix())
	}
	for name, c := range map[string]struct {
		a      formats.ProbeAnswer
		member json.RawMessage
		want   bool
	}{
		"signed, no keys":         {answer(signed, nil), nil, true},
		"signed, empty keys":      {answer(signed, nil), json.RawMessage(`{"upstreamKeys":"  "}`), true},
		"signed, keys":            {answer(signed, nil), keyMember(upstreamKey()), false},
		"a version 3 signature":   {answer(v3, nil), nil, true},
		"a version 5 signature":   {answer(v5, nil), nil, false},
		"no signature":            {answer(&formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusNotFound}, nil), nil, false},
		"a signature over 64 KiB": {answer(&formats.ProbeAnswer{Address: addr + ".asc", Status: http.StatusOK, Body: signed.Body, Cut: true}, nil), nil, false},
		"keys that do not read":   {answer(signed, nil), json.RawMessage(`{"upstreamKeys":"-----BEGIN PGP PUBLIC KEY BLOCK-----"}`), false},
	} {
		if got := ra.ProbeWantsKey(c.a, c.member); got != c.want {
			t.Errorf("%s: wants the key file %v, want %v", name, got, c.want)
		}
	}

	// The key beside the signature verifies it: offered, alone and armored again, with what a person compares; an expired key and the text
	// around the blocks of the key file are passed over (Q-RPM-1870).
	published := "pub   vendor\n" + openpgptest.PublicOf(t, "Vendor 2020", "", time.Now().Add(-1000*24*time.Hour), 24*time.Hour) +
		otherKey().public + "\n" + upstreamKey().public
	v := ra.ProbeVerify(answer(signed, keyFile(http.StatusOK, published, false)), nil)
	if v.Code != probeKeysMissing || !strings.Contains(v.Message, "rpm.upstreamKeys holds no key") || v.Offer == nil || v.Offer.Setting != "/rpm/upstreamKeys" {
		t.Fatalf("a signing upstream with its key beside it: %+v", v)
	}
	offered, err := openpgp.ParseCertificates([]byte(v.Offer.Value), time.Now(), openpgp.DefaultLimits())
	if err != nil || len(offered) != 1 || !strings.EqualFold(offered[0].Fingerprint, upstreamKey().fp) {
		t.Fatalf("the offered key: %v %+v", err, offered)
	}
	of := map[string]string{}
	for _, f := range v.Offer.Facts {
		of[f.Name] = f.Value
	}
	if of[factOfferedKey] != offered[0].UserID || of[factFingerprint] != offered[0].Fingerprint ||
		of[factCreated] != offered[0].Created.UTC().Format(time.DateOnly) || len(of) != 3 {
		t.Errorf("the offer's facts: %v", of)
	}
	if !strings.Contains(v.Message, offered[0].Fingerprint) {
		t.Errorf("the sentence does not name the offered key's fingerprint: %s", v.Message)
	}
	// The offered key verifies what the remote then fetches.
	for name, text := range map[string]string{"the offered key": v.Offer.Value, "the published file": published} {
		if p := ra.ProbeVerify(answer(signed, nil), keyMember(testKey{public: text})); p.Code != "" {
			t.Errorf("%s in rpm.upstreamKeys: %+v", name, p)
		}
	}

	for name, c := range map[string]struct {
		key  *formats.ProbeAnswer
		says string
	}{
		"not asked":      {nil, "No key is offered"},
		"no key file":    {keyFile(http.StatusNotFound, "not found", false), "answered 404"},
		"over the bound": {keyFile(http.StatusOK, upstreamKey().public, true), "larger than the 64 KiB"},
		"no key in it":   {keyFile(http.StatusOK, "<html>a page</html>", false), "holds no key Quader takes"},
		"another key":    {keyFile(http.StatusOK, otherKey().public, false), "verifies the signature"},
	} {
		v := ra.ProbeVerify(answer(signed, c.key), nil)
		if v.Code != probeKeysMissing || v.Offer != nil || !strings.Contains(v.Message, c.says) ||
			!strings.Contains(v.Message, strings.ToUpper(upstreamKey().fp)) {
			t.Errorf("%s: %+v, want %s without an offer, saying %q and the key the signature names", name, v, probeKeysMissing, c.says)
		}
	}

	// openSUSE's version 3 signature is checked as a version 4 one: its key beside it is offered and verifies the pair.
	v = ra.ProbeVerify(answer(v3, keyFile(http.StatusOK, string(openpgptest.RSAPublicArmored(t)), false)), nil)
	if v.Code != probeKeysMissing || v.Offer == nil || !strings.Contains(v.Message, strings.ToUpper(openpgptest.RSAFingerprint)) {
		t.Fatalf("a version 3 signature without keys: %+v", v)
	}
	if p := ra.ProbeVerify(answer(v3, nil), keyMember(testKey{public: v.Offer.Value})); p.Code != "" {
		t.Errorf("the offered key of a version 3 signature in rpm.upstreamKeys: %+v", p)
	}
	if v := ra.ProbeVerify(answer(v5, nil), nil); v.Code != "" || v.Offer != nil {
		t.Errorf("a version 5 signature without keys: %+v", v)
	} else if f := v.Facts; f[len(f)-1].Name != factSignatureVersion || f[len(f)-1].Value != "5" {
		t.Errorf("a version 5 signature's facts: %+v", f)
	}
}

// TestR_RPM_018_ASignerWithoutAUserIDIsSaidSo: the stage Signature names the key by its user ID; of a key without one it says that, and the
// fingerprint is a fact of its own, which a screen keeps as a detail (R-UI-283).
func TestR_RPM_018_ASignerWithoutAUserIDIsSaidSo(t *testing.T) {
	if got := signerFacts("Vendor <keys@example.com>", "0A1B"); !slices.Equal(got, []formats.ProbeFact{{Name: "signedBy", Value: "Vendor <keys@example.com>"}}) {
		t.Errorf("a named key: %+v", got)
	}
	if got := signerFacts("0A1B", "0A1B"); !slices.Equal(got, []formats.ProbeFact{{Name: "signedBy", Value: "unnamed_key"}, {Name: "fingerprint", Value: "0A1B"}}) {
		t.Errorf("a key without a user ID: %+v", got)
	}
}
