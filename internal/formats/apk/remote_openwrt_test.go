package apk

import (
	"bytes"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/openwrtkeys"
	"github.com/guided-traffic/quader/internal/formats/catalog"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/repository"
)

// OpenWrt's tree through a remote (R-APK-015, R-APK-017): a feed whose last directory names the feed, its packages.adb signed with an
// ECDSA P-256 key, a v3 package of it and a version with a commit hash. Milliseconds; OpenWrt's 464xlat-13.apk (4,751 bytes) and one
// package of about 600 bytes; the ECDSA key is made once per run.

// openwrtFeed is an OpenWrt feed: its last directory is the feed base, not an architecture.
const openwrtFeed = "releases/25.12.6/packages/x86_64/base"

// openwrtKey is the key the fake OpenWrt signs its index with.
var openwrtKey = sync.OnceValue(func() *ecdsa.PrivateKey {
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		panic(err)
	}
	return k
})

// ecdsaMember is the apk member of a remote that trusts the ECDSA key.
func ecdsaMember(k *ecdsa.PrivateKey) json.RawMessage {
	der, err := x509.MarshalPKIXPublicKey(&k.PublicKey)
	if err != nil {
		panic(err)
	}
	return keySettings(string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})))
}

// openwrtPkgs are the feed's packages: OpenWrt's own v3 464xlat 13, and a v2 package whose version carries a commit hash, as 153 of the
// 743 packages of 25.12.6's x86_64/base do (adb 5.0.2~6fe92d1a-r5).
func openwrtPkgs(t *testing.T) []remotePkg {
	t.Helper()
	v3, err := os.ReadFile("adb/testdata/464xlat-13.apk")
	if err != nil {
		t.Fatal(err)
	}
	in, err := readPackage(bytes.NewReader(v3), New().Descriptor().Limits)
	if err != nil {
		t.Fatal(err)
	}
	info := in.info
	info.FileSize = int64(len(v3))
	return []remotePkg{{body: v3, info: info}, newRemotePkg("adb", "5.0.2~6fe92d1a-r5", "x86_64")}
}

func openwrtIndex(t *testing.T, pkgs []remotePkg) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := adb.WriteIndex(&buf, adb.IndexDoc{Description: "OpenWrt base", Packages: infosOf(pkgs)}, []crypto.Signer{openwrtKey()}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestR_APK_015_AnOpenWrtFeedPassesThroughARemote: a feed's packages.adb that an ECDSA P-256 key of apk.upstreamKeys signs is prepared
// with the rows of its packages, and its packages.adb.asc beside it is stored unchecked; a package of the feed passes the identity check
// though the feed's directory names no architecture, and its properties name the architecture it is built for (Q-APK-51); a package no
// row names makes the remote read packages.adb after the two indexes of R-APK-006 (Q-APK-52).
func TestR_APK_015_AnOpenWrtFeedPassesThroughARemote(t *testing.T) {
	pkgs := openwrtPkgs(t)
	member := ecdsaMember(openwrtKey())
	index := openwrtFeed + "/" + IndexOpenWrt
	fill, err := prepare(t, index, openwrtIndex(t, pkgs), member)
	if err != nil || fill == nil || len(fill.entries) != 2 || fill.record.Dir != openwrtFeed {
		t.Fatalf("the feed's index: %+v, %v", fill, err)
	}
	if asc, err := prepare(t, index+".asc", []byte("-----BEGIN PGP SIGNATURE-----\n"), member); err != nil || asc != nil {
		t.Fatalf("the detached signature: %+v, %v; want stored as it came", asc, err)
	}

	tw := newTwin()
	if err := tw.PutRemoteIndex(t.Context(), nil, 1, fill.record, fill.entries); err != nil {
		t.Fatal(err)
	}
	ra := remoteAdapter{f: New()}
	rc := formats.RemoteContext{Repo: &repository.Repository{ID: "1"}, Data: tw}
	for _, p := range pkgs {
		file := FileName(p.info.Name, p.info.Version)
		if _, ok := parsePath(openwrtFeed + "/" + file); !ok {
			t.Fatalf("%s is outside the layout", file)
		}
		in := crafted.Input{Name: file, Size: int64(len(p.body)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(p.body)) }, ReaderAt: bytes.NewReader(p.body)}
		got, err := ra.InspectFill(t.Context(), rc, formats.Path{Path: openwrtFeed + "/" + file}, formattest.SpoolOf(in))
		if err != nil || got == nil {
			t.Fatalf("%s: %v", file, err)
		}
		if got.Properties["apk.arch"] != "x86_64" || got.Properties["apk.path"] != "" {
			t.Errorf("%s has the properties %v; want apk.arch x86_64 and no apk.path", file, got.Properties)
		}
	}
	if got := directoryIndexes(openwrtFeed); !slices.Equal(got, []string{openwrtFeed + "/" + IndexV2, openwrtFeed + "/" + IndexV3, index}) {
		t.Errorf("a package is looked up in %v", got)
	}
}

// TestR_APK_017_TheOpenWrtPresetVerifiesItsProbe: the preset openwrt carries OpenWrt's two keys and probes a v3 index of a release, whose
// ECDSA P-256 signature the stage Signature verifies with the form's keys and names (R-APK-017, Q-APK-53).
func TestR_APK_017_TheOpenWrtPresetVerifiesItsProbe(t *testing.T) {
	i := slices.IndexFunc(upstreamPresets(), func(p catalog.UpstreamPreset) bool { return p.ID == "openwrt" })
	if i < 0 {
		t.Fatal("no preset openwrt")
	}
	p := upstreamPresets()[i]
	if p.URL != "https://downloads.openwrt.org/" || p.ProbePath != OpenWrtProbePath || p.Default ||
		SettingsOf(p.Settings).UpstreamKeys != strings.TrimSpace(openwrtkeys.PEM()) {
		t.Fatalf("the preset openwrt: %+v", p)
	}
	if _, v3, ok := remoteIndex(formats.Path{Path: p.ProbePath}); !ok || !v3 {
		t.Fatalf("the probe %s is no v3 index of the layout", p.ProbePath)
	}
	a := formats.ProbeAnswer{Address: p.URL + p.ProbePath, Status: http.StatusOK, Body: openwrtIndex(t, openwrtPkgs(t))}
	v := remoteAdapter{f: New()}.ProbeVerify(a, ecdsaMember(openwrtKey()))
	if v.Code != "" || len(v.Facts) == 0 || v.Facts[0].Value != "ECDSA P-256 256" {
		t.Fatalf("the stage: %+v", v)
	}
	if v := (remoteAdapter{f: New()}).ProbeVerify(a, p.Settings); v.Code == "" {
		t.Fatal("OpenWrt's own keys verify the index of a test key")
	}
}
