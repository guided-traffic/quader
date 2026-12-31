package apk

import (
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/alpinekeys"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/signatures"
	"github.com/guided-traffic/quader/internal/signatures/anchors"
	"github.com/guided-traffic/quader/internal/signatures/scheme"
	"github.com/guided-traffic/quader/internal/signatures/scheme/all"
)

// signedPath is where the kit and the tests store Alpine's libjpeg-9f-r0.apk.
const signedPath = "v3.25/main/x86_64/libjpeg-9f-r0.apk"

// libjpeg is Alpine's libjpeg-9f-r0.apk (1,268 bytes), signed by abuild-sign with the key 6165ee59.
func libjpeg() []byte {
	b, err := os.ReadFile("apkfile/testdata/libjpeg-9f-r0.apk")
	if err != nil {
		panic(err)
	}
	return b
}

// stored is a seed step: the PUT of a package file that must store it.
func stored(p string, body []byte) func(h *formattest.Host) error {
	return func(h *formattest.Host) error {
		r, err := put(h, p, body)
		if err == nil && r.Code != http.StatusCreated {
			err = fmt.Errorf("upload %s: %d %s", p, r.Code, r.Body.String())
		}
		return err
	}
}

// libjpegMember is the signature member libjpeg-9f-r0.apk starts with, the object the detector names: the gzip member of
// .SIGN.RSA.alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub.
func libjpegMember(body []byte) []byte {
	sigs, err := apkfile.ReadSignatures(bytes.NewReader(body))
	if err != nil || len(sigs) != 1 || sigs[0].Type != apkfile.SigRSA || sigs[0].KeyName != "alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub" {
		panic(fmt.Sprintf("libjpeg's signature members: %+v %v", sigs, err))
	}
	return body[sigs[0].Offset : sigs[0].Offset+sigs[0].Size]
}

// signatureCases is check 18's sample of the one kind (R-APK-024): Alpine's libjpeg, uploaded, names its signature member, with the
// package as the subject and its control member as the signed content.
func signatureCases() []formattest.SignatureCase {
	body := libjpeg()
	pkg := sha256.Sum256(body)
	return []formattest.SignatureCase{{
		Kind: kindPackageSignature, Path: signedPath, Commit: stored(signedPath, body),
		Want: []formats.SignatureCandidate{{
			Object: formats.SignatureLocator{Raw: libjpegMember(body)}, Subject: pkg, Role: formats.SignatureRolePublisher,
			SchemeHint: formats.SignatureSchemeAPKRSA, Source: formats.SignatureSourceEmbedded, Location: signedPath,
			SignedContent: formats.SignatureLocator{Blob: pkg, Locator: formats.SignatureLocatorAPKControl},
		}},
	}}
}

// gateCases is check 18's classification (R-SIG-063, R-SIG-044): a package, signed or not, is an artifact Quader attests; an index and a
// key file are nothing of their own.
func gateCases(held func(h *formattest.Host) error, dir string) []formattest.GateCase {
	index := func(file string) formattest.GateCase {
		return formattest.GateCase{
			Name: "an index is nothing of its own: " + file, Path: dir + "/" + file, Want: formats.GateNone,
			Seed: func(h *formattest.Host) error {
				h.PutItem(dir+"/"+file, "application/octet-stream", []byte("an index"))
				return nil
			},
		}
	}
	return []formattest.GateCase{
		{Name: "a package is an artifact", Seed: held, Path: dir + "/" + FileName("libfoo", "1.0-r0"), Want: formats.GateArtifact, Attested: true},
		{Name: "a signed package is an artifact", Seed: stored(signedPath, libjpeg()), Path: signedPath, Want: formats.GateArtifact, Attested: true},
		index(IndexV2), index(IndexV3),
	}
}

// detect hands a package to the detector as a commit of a local repository stores it.
func detect(t *testing.T, p string, body []byte) []formats.SignatureCandidate {
	t.Helper()
	sum := sha256.Sum256(body)
	got, err := New().Signatures().Detect(context.Background(), formats.SignatureEvent{
		Repo: formats.RepoRef{ID: 1, Class: formats.Local}, Item: formats.ItemRef{ID: 7, Path: p}, Path: formats.Path{Path: p},
		Digests: formats.Digests{SHA256: sum[:]}, Content: formattest.ContentOf(body),
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// check runs the worker's check of a candidate of a stored package with keys.
func check(t *testing.T, c formats.SignatureCandidate, body []byte, keys []anchors.ParsedKey) signatures.Result {
	t.Helper()
	out, err := all.Check(context.Background(), scheme.Input{
		Scheme: c.SchemeHint, Role: c.Role, Raw: c.Object.Raw, ObjectSize: int64(len(c.Object.Raw)), Subject: c.Subject,
		ContentBlob: c.SignedContent.Blob, ContentLocator: c.SignedContent.Locator, Blobs: oneBlob(body),
		Keys: scheme.Keys{Public: keys}, ReceivedAt: time.Now(), Now: time.Now(),
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return out.Result
}

// v3Signed is OpenWrt's 464xlat-13.apk (4,751 bytes, unsigned) written uncompressed with one signature block after its ADB block, as
// `apk mkpkg --sign` places it: the block a detector names and Quader does not verify.
func v3Signed(t *testing.T) (pkg, block []byte) {
	t.Helper()
	raw, err := os.ReadFile("adb/testdata/464xlat-13.apk")
	if err != nil || string(raw[:4]) != "ADBd" {
		t.Fatalf("the v3 fixture: %v", err)
	}
	plain, err := io.ReadAll(flate.NewReader(bytes.NewReader(raw[4:])))
	if err != nil {
		t.Fatal(err)
	}
	pad := func(n int) int { return n + (8-n%8)%8 }
	adbEnd := 8 + pad(int(binary.LittleEndian.Uint32(plain[8:12])&0x3fffffff))
	block = append(append([]byte{0, 2}, bytes.Repeat([]byte{0xab}, 16)...), bytes.Repeat([]byte{0x5a}, 512)...)
	sig := binary.LittleEndian.AppendUint32(nil, 1<<30|uint32(4+len(block)))
	sig = append(append(sig, block...), make([]byte, pad(4+len(block))-4-len(block))...)
	pkg = append(append(append([]byte(nil), plain[:adbEnd]...), sig...), plain[adbEnd:]...)
	return pkg, block
}

// TestR_APK_024_ThePackagesSignaturesAreDetected holds the detector (R-APK-024, signatures.md R-SIG-002): Alpine's libjpeg names its one
// signature member as apk-rsa, which the worker's check finds valid with Alpine's keys of the leaf alpinekeys; a v3 package names its
// signature block as a scheme Quader does not read, which the check answers unsupported; a package without a signature, an index, a key
// file and a file no reader reads name nothing. Unit, the real packages of 1,268 and 4,751 bytes and one of about 600 built; milliseconds.
func TestR_APK_024_ThePackagesSignaturesAreDetected(t *testing.T) {
	body := libjpeg()
	got := detect(t, signedPath, body)
	if len(got) != 1 || got[0].SchemeHint != formats.SignatureSchemeAPKRSA || !bytes.Equal(got[0].Object.Raw, libjpegMember(body)) ||
		got[0].SignedContent.Locator != formats.SignatureLocatorAPKControl || got[0].SignedContent.Blob != sha256.Sum256(body) {
		t.Fatalf("libjpeg's candidates: %+v", got)
	}
	m := &anchors.PublicKeyMaterial{}
	for _, k := range alpinekeys.Keys() {
		m.Keys = append(m.Keys, anchors.PublicKeyEntry{PEM: string(k.PEM)})
	}
	keys, err := anchors.Parse(anchors.KindPublicKey, anchors.Material{PublicKey: m})
	if err != nil {
		t.Fatal(err)
	}
	if r := check(t, got[0], body, keys.Public); r.State != signatures.StateValid {
		t.Fatalf("libjpeg with Alpine's keys: %s (%s)", r.State, r.Reason)
	}

	v3, block := v3Signed(t)
	const v3Path = "releases/25.12.0/packages/aarch64_generic/base/464xlat-13.apk"
	got = detect(t, v3Path, v3)
	if len(got) != 1 || got[0].SchemeHint != formats.SignatureSchemeUnknown || !bytes.Equal(got[0].Object.Raw, block) {
		t.Fatalf("the v3 package's candidates: %+v", got)
	}
	if r := check(t, got[0], v3, keys.Public); r.State != signatures.StateUnsupported || r.Reason != signatures.ReasonSchemeUnknown {
		t.Fatalf("a v3 signature block: %s (%s)", r.State, r.Reason)
	}

	for p, b := range map[string][]byte{
		"v3.25/main/x86_64/" + FileName("libfoo", "1.0-r0"):    apktest.Package("libfoo", "1.0-r0", "x86_64"),
		"releases/25.12.0/packages/aarch64_generic/base/x.apk": mustRead(t, "adb/testdata/464xlat-13.apk"),
		"v3.25/main/x86_64/" + IndexV2:                         body,
		"-/keys/" + testKeyName:                                body,
		"v3.25/main/x86_64/broken-1.0-r0.apk":                  []byte("neither gzip nor ADB"),
		"v3.25/main/x86_64/cut-1.0-r0.apk":                     body[:40],
	} {
		if got := detect(t, p, b); len(got) != 0 {
			t.Errorf("%s names %d candidates", p, len(got))
		}
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// oneBlob is the stored package of a check.
type oneBlob []byte

func (b oneBlob) Content(_ context.Context, d [32]byte) (scheme.Content, error) {
	if d != sha256.Sum256(b) {
		return nil, scheme.ErrBlobMissing
	}
	return blobContent(b), nil
}

type blobContent []byte

func (c blobContent) Size() int64 { return int64(len(c)) }

func (c blobContent) Bytes(limit int64) ([]byte, error) {
	if int64(len(c)) > limit {
		return nil, fmt.Errorf("the blob is larger than %d bytes", limit)
	}
	return c, nil
}

func (c blobContent) Reader() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(c)), nil }
func (c blobContent) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(c), nil }

// TestR_ARCH_028_ThePackagesSignaturesAreReadAsLongAsTheUploadLasts: the detector of an upload that ended reads neither form of a package.
func TestR_ARCH_028_ThePackagesSignaturesAreReadAsLongAsTheUploadLasts(t *testing.T) {
	v3, _ := v3Signed(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	for name, body := range map[string][]byte{"v2": libjpeg(), "v3": v3} {
		sum := sha256.Sum256(body)
		got, err := New().Signatures().Detect(ctx, formats.SignatureEvent{
			Repo: formats.RepoRef{ID: 1, Class: formats.Local}, Item: formats.ItemRef{ID: 7, Path: "x86_64/a-1-r0.apk"},
			Path: formats.Path{Path: "x86_64/a-1-r0.apk"}, Digests: formats.Digests{SHA256: sum[:]}, Content: formattest.ContentOf(body),
		})
		if !errors.Is(err, context.Canceled) || len(got) != 0 {
			t.Errorf("%s: %d signatures, %v", name, len(got), err)
		}
	}
}
