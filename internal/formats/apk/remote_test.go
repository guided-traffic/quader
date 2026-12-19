package apk

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/crafted"
	"github.com/guided-traffic/quader/internal/repository"
)

// The remote's own rules beside the kit (R-APK-015, R-APK-016, R-APK-017): every case reads indexes of three packages and packages of
// about 600 bytes; the keys are made once per run.

const remoteDir = "v3.25/main/x86_64"

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	return ""
}

func prepare(t *testing.T, path string, doc []byte, settings json.RawMessage) (*indexFill, error) {
	t.Helper()
	p, err := remoteAdapter{f: New()}.PrepareFill(t.Context(), formats.RemoteContext{Settings: settings}, formats.Path{Path: path}, "", bytes.NewReader(doc), int64(len(doc)))
	if err != nil {
		return nil, err
	}
	fill, _ := p.Data.(*indexFill)
	return fill, nil
}

// TestR_APK_016_AnIndexIsStoredOnlyIfAnUpstreamKeyVerifiesIt: a v2 and a v3 index that a key of apk.upstreamKeys signs is prepared with
// its rows and the keys' sum; one another key signs, one of a remote without keys and one that does not parse are refused with 502
// before anything is stored, the signature's refusal naming the key the index names.
func TestR_APK_016_AnIndexIsStoredOnlyIfAnUpstreamKeyVerifiesIt(t *testing.T) {
	a, b := newRemotePkg("libfoo", "1.0-r0", "x86_64"), newRemotePkg("libbar", "2.0-r0", "x86_64")
	trusted := keyMember(upstreamKey())
	for _, c := range []struct {
		name string
		path string
		doc  []byte
	}{
		{"v2", remoteDir + "/" + IndexV2, indexV2("x86_64", upstreamKey(), a, b)},
		{"v3", remoteDir + "/" + IndexV3, indexV3(upstreamKey(), a, b)},
	} {
		fill, err := prepare(t, c.path, c.doc, trusted)
		if err != nil || fill == nil || len(fill.entries) != 2 || fill.record.Dir != remoteDir || fill.record.KeysSHA256 != sha256Of([]byte(SettingsOf(trusted).UpstreamKeys)) {
			t.Fatalf("%s signed by the upstream's key: %+v, %v", c.name, fill, err)
		}
	}

	otherID, err := adb.KeyID(&otherKey().PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name, path string
		doc        []byte
		settings   json.RawMessage
		code, says string
	}{
		{"v2 of another key", remoteDir + "/" + IndexV2, indexV2("x86_64", otherKey(), a), trusted, errs.CodeAPKUpstreamSignatureInvalid, "upstream.rsa.pub"},
		{"v3 of another key", remoteDir + "/" + IndexV3, indexV3(otherKey(), a), trusted, errs.CodeAPKUpstreamSignatureInvalid, hex.EncodeToString(otherID[:])},
		{"a remote without keys", remoteDir + "/" + IndexV2, indexV2("x86_64", upstreamKey(), a), nil, errs.CodeAPKUpstreamSignatureInvalid, "no apk.upstreamKeys"},
		{"no index", remoteDir + "/" + IndexV2, []byte("\x1f\x8b\x08\x00 not an index"), trusted, errs.CodeUpstreamError, ""},
	} {
		_, err := prepare(t, c.path, c.doc, c.settings)
		if codeOf(err) != c.code || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %s naming %q", c.name, err, c.code, c.says)
		}
	}
}

// fillOf inspects a fetched package file of the directory against the twin's rows.
func fillOf(t *testing.T, tw *twin, file string, body []byte) error {
	t.Helper()
	in := crafted.Input{Name: file, Size: int64(len(body)), Open: func() io.ReadCloser { return io.NopCloser(bytes.NewReader(body)) }, ReaderAt: bytes.NewReader(body)}
	rc := formats.RemoteContext{Repo: &repository.Repository{ID: "1"}, Data: tw}
	_, err := remoteAdapter{f: New()}.InspectFill(t.Context(), rc, formats.Path{Path: remoteDir + "/" + file}, formattest.SpoolOf(in))
	return err
}

// TestR_APK_015_AFetchedPackageIsTheOneItsIndexLists: a package whose identity a stored index of its directory lists for its name and
// version passes; one with the same name and version and other bytes, one its file name does not name and one no index lists are
// refused with 502 apk_identity_mismatch, so nothing is stored.
func TestR_APK_015_AFetchedPackageIsTheOneItsIndexLists(t *testing.T) {
	tw := newTwin()
	listedPkg := newRemotePkg("libfoo", "1.0-r0", "x86_64")
	path := remoteDir + "/" + IndexV2
	if err := tw.PutRemoteIndex(t.Context(), nil, 1, rows.RemoteIndex{Path: path, Dir: remoteDir}, entriesOf(path, remoteDir, infosOf([]remotePkg{listedPkg}))); err != nil {
		t.Fatal(err)
	}
	if err := fillOf(t, tw, FileName("libfoo", "1.0-r0"), listedPkg.body); err != nil {
		t.Fatalf("the listed package: %v", err)
	}
	forged := apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Data: "other bytes\n"})
	for name, c := range map[string]struct {
		file string
		body []byte
	}{
		"other bytes":       {FileName("libfoo", "1.0-r0"), forged},
		"another file name": {FileName("libfoo", "1.1-r0"), listedPkg.body},
		"no index lists it": {FileName("libbaz", "1.0-r0"), apktest.Package("libbaz", "1.0-r0", "x86_64")},
		"no package at all": {FileName("libfoo", "1.0-r0"), []byte("not a package")},
	} {
		if err := fillOf(t, tw, c.file, c.body); codeOf(err) != errs.CodeAPKIdentityMismatch {
			t.Errorf("%s: %v, want %s", name, err, errs.CodeAPKIdentityMismatch)
		}
	}
}

// TestR_APK_015_NoChecksumPolicyButTheDefaultApplies: every package is held to its index's identity whatever the policy says, so ignore
// and pass-through are not applicable, and require is not either: an index names no digest of a package's file, and the engine would
// refuse every package before its fetch (Q-APK-78). The repository validation's 422 for each is its own test's; that the gate announces
// no SHA-256 is the kit's check 28. Unit tier, microseconds.
func TestR_APK_015_NoChecksumPolicyButTheDefaultApplies(t *testing.T) {
	if d := New().Descriptor(); !d.ChecksumAlwaysVerified || !d.VerifyAnnouncedDigests || !d.ChecksumRequireUnsupported {
		t.Errorf("ChecksumAlwaysVerified %t, VerifyAnnouncedDigests %t, ChecksumRequireUnsupported %t, want all three",
			d.ChecksumAlwaysVerified, d.VerifyAnnouncedDigests, d.ChecksumRequireUnsupported)
	}
}

// TestR_APK_016_AKeyChangeReverifiesTheStoredIndex: a stored index whose record names other keys than the remote's is verified again
// when it is served (Q-APK-37): with keys that verify it the record takes their sum and the index is served; with keys that do not,
// the answer is 502 apk_upstream_signature_invalid.
func TestR_APK_016_AKeyChangeReverifiesTheStoredIndex(t *testing.T) {
	doc := indexV2("x86_64", upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))
	path := remoteDir + "/" + IndexV2
	serve := func(member json.RawMessage) (*formattest.Response, *twin) {
		tw := newTwin()
		if err := tw.PutRemoteIndex(t.Context(), nil, 1, rows.RemoteIndex{Path: path, Dir: remoteDir, DocSHA256: sha256Of(doc), KeysSHA256: [32]byte{1}}, nil); err != nil {
			t.Fatal(err)
		}
		o := hostOptions()
		o.Data, o.Class, o.RemoteURL = tw, formats.Remote, "https://apk.upstream.test/"
		o.Document = map[string]any{"apk": member}
		o.Remote = &formattest.MemRemote{Docs: map[string][]byte{path: doc}}
		res, err := formattest.NewHost(New(), o).Serve(context.Background(), http.MethodGet, path, nil, false)
		if err != nil {
			t.Fatal(err)
		}
		return res, tw
	}
	trusted := keyMember(otherKey(), upstreamKey())
	res, tw := serve(trusted)
	if res.Code != http.StatusOK || !bytes.Equal(res.Body.Bytes(), doc) || tw.indexes[path].KeysSHA256 != sha256Of([]byte(SettingsOf(trusted).UpstreamKeys)) {
		t.Fatalf("keys that verify it: %d %s, record %x", res.Code, res.Body.String(), tw.indexes[path].KeysSHA256)
	}
	res, tw = serve(keyMember(otherKey()))
	if res.Code != http.StatusBadGateway || !strings.Contains(res.Body.String(), errs.CodeAPKUpstreamSignatureInvalid) || tw.indexes[path].KeysSHA256 != [32]byte{1} {
		t.Fatalf("keys that do not verify it: %d %s", res.Code, res.Body.String())
	}
}

// TestR_APK_017_TheConnectionTestVerifiesTheProbesIndex: the stage Signature verifies the probe's index with the form's keys (R-APK-017,
// Q-ARCH-1335) and names the key that signed it; another key fails it naming the key the index names, and an answer that is no index
// fails it as unreadable.
func TestR_APK_017_TheConnectionTestVerifiesTheProbesIndex(t *testing.T) {
	ra := remoteAdapter{f: New()}
	doc := indexV2("x86_64", upstreamKey(), newRemotePkg("libfoo", "1.0-r0", "x86_64"))
	a := formats.ProbeAnswer{Address: "https://apk.upstream.test/" + ProbePath, Status: http.StatusOK, Body: doc}
	id, err := adb.KeyID(&upstreamKey().PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	v := ra.ProbeVerify(a, keyMember(otherKey(), upstreamKey()))
	facts := map[string]string{}
	for _, f := range v.Facts {
		facts[f.Name] = f.Value
	}
	if v.Code != "" || facts[factSignedBy] != "RSA 2048" || facts[factKeyID] != hex.EncodeToString(id[:]) || facts[factPackages] != "1" {
		t.Fatalf("the right key: %+v", v)
	}
	if v := ra.ProbeVerify(a, keyMember(otherKey())); v.Code != errs.CodeAPKUpstreamSignatureInvalid || !strings.Contains(v.Message, "upstream.rsa.pub") {
		t.Fatalf("another key: %+v", v)
	}
	if v := ra.ProbeVerify(formats.ProbeAnswer{Address: a.Address, Status: http.StatusOK, Body: []byte("<html>")}, keyMember(upstreamKey())); v.Code != probeIndexUnreadable {
		t.Fatalf("a page: %+v", v)
	}
	if ra.ProbeBodyBytes() < int64(len(doc)) {
		t.Fatal("the probe reads less than an index")
	}
}

// TestR_APK_019_TheShadowingCheckReadsWhatARemoteMemberHolds: a first publish's shadowing check (R-REPO-048) finds a name a remote
// member's stored index lists or whose package it stored, and no other; the answer is always known.
func TestR_APK_019_TheShadowingCheckReadsWhatARemoteMemberHolds(t *testing.T) {
	h := newHost(t)
	tw := twinOf(h)
	if err := tw.PutRemoteIndex(context.Background(), nil, 1, rows.RemoteIndex{Path: testDir + "/" + IndexV2},
		[]rows.RemoteEntry{{IndexPath: testDir + "/" + IndexV2, Dir: testDir, Name: "libfoo", Version: "1.0-r0"}}); err != nil {
		t.Fatal(err)
	}
	if err := tw.PutPackage(context.Background(), nil, rows.Package{RepoID: 1, ItemID: 7, Name: "tool", Version: "2.0-r0", State: rows.StateLive}); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"libfoo": true, "tool": true, "mine": false} {
		served, known, err := remoteAdapter{}.ServesName(context.Background(), h, formats.NameQuery{Remote: formats.RepoRef{ID: 1}, Name: name})
		if err != nil || !known || served != want {
			t.Errorf("%s: served %v, known %v, %v; want served %v and known", name, served, known, err, want)
		}
	}
}
