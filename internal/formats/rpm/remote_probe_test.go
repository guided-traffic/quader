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
// so. The hint fails the stage Format for a web page and for a URL that is no root. Milliseconds; a root of one package.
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
	if v := ra.ProbeVerify(answer(sig(http.StatusNotFound, nil)), nil); v.Code != "" || facts(v)[factUpstreamKeys] != "none" {
		t.Errorf("without keys: %+v", v)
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
