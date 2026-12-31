package adb

import (
	"bytes"
	"compress/flate"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/binary"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	"github.com/guided-traffic/quader/internal/formats/scripttext"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// limits are the format's bounds of R-APK-001.
var limits = untrusted.Limits{Entries: 1000, UncompressedBytes: 64 << 20, Ratio: 100, ManifestEntryBytes: 1 << 20}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// readIndex opens and decodes a v3 index as the remote does, without a charge.
func readIndex(doc []byte) (*Index, error) {
	x, err := OpenIndex(bytes.NewReader(doc), limits, nil)
	if err != nil {
		return nil, err
	}
	return x.Decode(apkfile.NewBudget(apkfile.MaxDecodedBytes, nil))
}

func publicKey(t testing.TB, name string) crypto.PublicKey {
	t.Helper()
	blk, _ := pem.Decode(fixture(t, "testdata/"+name))
	k, err := x509.ParsePKIXPublicKey(blk.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

// TestR_APK_004_OpenWrtsPackageReads: OpenWrt 25.12.6's 464xlat-13.apk reads its package info, and its identity is the SHA-256 that
// OpenWrt's own packages.adb of releases/25.12.6/packages/x86_64/base names for it (read there on 2026-12-17).
func TestR_APK_004_OpenWrtsPackageReads(t *testing.T) {
	raw := fixture(t, "testdata/464xlat-13.apk")
	p, err := ReadPackage(bytes.NewReader(raw), limits, nil)
	if err != nil {
		t.Fatal(err)
	}
	if hex.EncodeToString(p.Hash) != "6fe21528b5ce58b2243352fe98b90f5fa09b05b330f5c8e4fc92912c4d4faaff" {
		t.Errorf("identity %x", p.Hash)
	}
	if p.Name != "464xlat" || p.Version != "13" || p.Arch != "x86_64" || p.License != "GPL-2.0" || p.InstalledSize != 14975 ||
		p.FileSize != int64(len(raw)) || p.Origin != "feeds/base/network/ipv6/464xlat" || p.Maintainer != "Hans Dedecker <dedeckeh@gmail.com>" ||
		!strings.HasPrefix(p.Description, "464xlat provides support") {
		t.Errorf("%+v", p.Info)
	}
	if deps(p.Depends) != "ip kmod-nat46 libc" || deps(p.Provides) != "464xlat-any" || !slices.Equal(p.Tags, []string{"openwrt:section=net"}) {
		t.Errorf("lists %q %q %q", deps(p.Depends), deps(p.Provides), p.Tags)
	}
	var names []string
	for _, s := range p.Scripts {
		names = append(names, s.Name)
		if s.Kind != scripttext.Text || s.Size == 0 || !strings.HasPrefix(s.Text, "#!/bin/sh\n") {
			t.Errorf("the script %+v, want its text", s)
		}
	}
	if !p.ScriptsRead || !slices.Equal(names, []string{"post-install", "post-upgrade", "pre-deinstall"}) || p.DataBlocks != 3 || len(p.Signatures) != 0 {
		t.Errorf("scripts %v, %d data blocks, %d signatures", names, p.DataBlocks, len(p.Signatures))
	}
}

// TestR_APK_004_RefusedFiles: the refusals of R-APK-004 on the uncompressed form of 464xlat-13.apk.
func TestR_APK_004_RefusedFiles(t *testing.T) {
	plain := inflate(t, fixture(t, "testdata/464xlat-13.apk"))
	if _, err := ReadPackage(bytes.NewReader(plain), limits, nil); err != nil {
		t.Fatalf("the uncompressed form: %v", err)
	}
	blocks := splitBlocks(t, plain)
	adb, data := blocks[0], blocks[1]
	sig := block(blockSIG, append([]byte{0, 4}, make([]byte, 16+64)...))
	head := []byte("ADB.pckg")
	header := func(typ, size uint32) []byte { return binary.LittleEndian.AppendUint32(nil, typ<<30|size) }

	for _, c := range []struct {
		name   string
		file   []byte
		status int
	}{
		{"a block that overruns the file", plain[:len(plain)-16], 422},
		{"a second ADB block", slices.Concat(head, adb, adb, data), 422},
		{"an ADB block of 64 MiB + 1", slices.Concat(head, header(blockADB, 64<<20+1+4)), 413},
		{"a DATA block first", slices.Concat(head, data, adb), 422},
		{"an extended block", slices.Concat(head, adb, header(blockEXT, 8), make([]byte, 4)), 422},
		{"a signature after a data block", slices.Concat(head, adb, data, sig), 422},
		{"nine signature blocks", slices.Concat(head, adb, bytes.Repeat(sig, 9)), 422},
		{"a signature block of 65 KiB", slices.Concat(head, adb, header(blockSIG, 65<<10+4)), 413},
		{"padding that is not zero", slices.Concat(head, adb, data[:len(data)-1], []byte{1}), 422},
		{"another schema", slices.Concat([]byte("ADB.indx"), adb), 422},
		{"a compression named in the file", slices.Concat([]byte("ADBc"), plain[4:]), 422},
		{"no ADB magic", []byte("PK\x03\x04 not an apk"), 422},
		{"a v2 package", fixture(t, "../apkfile/testdata/libjpeg-9f-r0.apk"), 422},
		{"bytes after the compressed stream", append(fixture(t, "testdata/464xlat-13.apk"), 0), 422},
		{"an object that overruns the block", slices.Concat(head, corrupt(adb, 8, 0xe0000000|uint32(len(adb)))), 422},
		{"a name outside the grammar", slices.Concat(head, rename(t, adb, "464xlat", "-64xlat")), 422},
		{"a dependency whose name holds an operator", slices.Concat(head, rename(t, adb, "kmod-nat46", "kmod-nat4=")), 422},
	} {
		_, err := ReadPackage(bytes.NewReader(c.file), limits, nil)
		var e *errs.Error
		if !errors.As(err, &e) || e.Status() != c.status || (c.status == 422 && e.Code != errs.CodeAPKPackageInvalid) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// TestR_APK_008_ApkMkndxIndexesRead: the two indexes apk mkndx of apk-tools 3.0.12 wrote over libjpeg-9f-r0.apk (v2) and
// 464xlat-13.apk (v3) read: their entries are the package info Quader's two package readers give for the same files, a v2 package
// listed by its 20-byte identity and a v3 package by its 32-byte one; each verifies with its test key in Go's crypto/rsa or
// crypto/ecdsa over the message Quader computes, and with no other key; the key ids are the ones apk adbdump printed.
func TestR_APK_008_ApkMkndxIndexesRead(t *testing.T) {
	want := []apkfile.Info{v3Info(t), v2Info(t)}
	keyids := string(fixture(t, "testdata/keyids.txt"))
	for _, c := range []struct{ file, key, other string }{
		{"Packages-rsa.adb", "test-rsa.pub", "test-ecdsa.pub"},
		{"Packages-ecdsa.adb", "test-ecdsa.pub", "test-rsa.pub"},
	} {
		ix, err := readIndex(fixture(t, "testdata/"+c.file))
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		if ix.Description != "quader test index" || ix.PkgnameSpec != "x86_64/${name}-${version}.apk" {
			t.Errorf("%s: %q %q", c.file, ix.Description, ix.PkgnameSpec)
		}
		if !reflect.DeepEqual(ix.Packages, want) {
			t.Errorf("%s:\n got %+v\nwant %+v", c.file, ix.Packages, want)
		}
		key, other := publicKey(t, c.key), publicKey(t, c.other)
		if i, err := ix.Verify([]crypto.PublicKey{other, key}); err != nil || i != 1 {
			t.Errorf("%s: verified by %d, %v", c.file, i, err)
		}
		if _, err := ix.Verify([]crypto.PublicKey{other}); !errors.Is(err, ErrNoTrustedSignature) {
			t.Errorf("%s with another key: %v", c.file, err)
		}
		id, err := KeyID(key)
		if err != nil || len(ix.Signatures) != 1 || ix.Signatures[0].KeyID != id || !strings.Contains(keyids, "h04 "+hex.EncodeToString(id[:])) {
			t.Errorf("%s: key id %x, %v", c.file, id, err)
		}
	}
}

// TestR_APK_008_OpenWrtsKeyID: the key id of OpenWrt 25.12's ECDSA P-256 key is the one the signature block of OpenWrt's own
// packages.adb of releases/25.12.6/packages/x86_64/base names (read there on 2026-12-17).
func TestR_APK_008_OpenWrtsKeyID(t *testing.T) {
	id, err := KeyID(publicKey(t, "openwrt-25.12.pem"))
	if err != nil || hex.EncodeToString(id[:]) != "026c4bef63b5dcffaf46115a5f610f76" {
		t.Errorf("%x %v", id, err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := KeyID(&p384.PublicKey); !errors.Is(err, ErrUnsupportedKey) {
		t.Errorf("P-384: %v", err)
	}
}

// TestR_APK_008_AWrittenIndexReadsBack: an index Quader writes, co-signed by an RSA key and an ECDSA P-256 key, reads back with the
// same entries, sorted by name and version, and verifies with either key alone (R-APK-012).
func TestR_APK_008_AWrittenIndexReadsBack(t *testing.T) {
	rsaKey, ecKey := signers(t)
	big := v2Info(t)
	big.Name, big.Version, big.Description = "libjpeg", "9f-r1", strings.Repeat("d", 300) // a blob16
	big.BuildTime, big.InstalledSize = 1<<33, 1<<30                                       // a 64-bit and a 32-bit integer
	big.Tags, big.Layer, big.ProviderPriority = []string{"a:b"}, 1, 10
	pkgs := []apkfile.Info{big, v2Info(t), v3Info(t)}
	var buf bytes.Buffer
	doc := IndexDoc{Description: "web/alpine-local v3.25/main", PkgnameSpec: "x86_64/${name}-${version}.apk", Packages: pkgs}
	if err := WriteIndex(&buf, doc, []crypto.Signer{rsaKey, ecKey}); err != nil {
		t.Fatal(err)
	}
	ix, err := readIndex(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	want := []apkfile.Info{v3Info(t), v2Info(t), big}
	if !reflect.DeepEqual(ix.Packages, want) || ix.Description != doc.Description || ix.PkgnameSpec != doc.PkgnameSpec {
		t.Errorf("read back\n got %+v\nwant %+v", ix.Packages, want)
	}
	for i, k := range []crypto.PublicKey{rsaKey.Public(), ecKey.Public()} {
		if n, err := ix.Verify([]crypto.PublicKey{k}); err != nil || n != 0 {
			t.Errorf("key %d: %v", i, err)
		}
	}
	if len(ix.Signatures) != 2 {
		t.Errorf("%d signature blocks", len(ix.Signatures))
	}
}

// TestR_APK_018_AnIndexIsSignedAgainByteForByte: a virtual repository signs a member's v3 index again (R-APK-018): the ADB block stays
// byte for byte, so the description, the pkgname-spec and the packages read back unchanged, and only the new key verifies it.
func TestR_APK_018_AnIndexIsSignedAgainByteForByte(t *testing.T) {
	rsaKey, ecKey := signers(t)
	ix, err := readIndex(fixture(t, "testdata/Packages-rsa.adb"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ix.Resign(&out, []crypto.Signer{rsaKey}); err != nil {
		t.Fatal(err)
	}
	re, err := readIndex(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(re.f.adb, ix.f.adb) || re.PkgnameSpec != ix.PkgnameSpec || !reflect.DeepEqual(re.Packages, ix.Packages) || len(re.Signatures) != 1 {
		t.Fatalf("%+v", re)
	}
	if n, err := re.Verify([]crypto.PublicKey{ecKey.Public(), rsaKey.Public()}); err != nil || n != 1 {
		t.Errorf("the new key: %d %v", n, err)
	}
	if _, err := re.Verify([]crypto.PublicKey{publicKey(t, "test-rsa.pub")}); !errors.Is(err, ErrNoTrustedSignature) {
		t.Errorf("the member's key still verifies: %v", err)
	}
}

// FuzzR_APK_004_ReadPackage: the package reader never panics.
func FuzzR_APK_004_ReadPackage(f *testing.F) {
	f.Add(fixture(f, "testdata/464xlat-13.apk"))
	f.Add(inflate(f, fixture(f, "testdata/464xlat-13.apk")))
	f.Add(inflate(f, fixture(f, "testdata/mkpkg-files.apk")))
	f.Fuzz(func(t *testing.T, b []byte) {
		p, err := ReadPackage(bytes.NewReader(b), limits, nil)
		if err == nil && (p.Check() != nil || len(p.Hash) != 32) {
			t.Fatalf("accepted %+v", p.Info)
		}
	})
}

// FuzzR_APK_008_ReadIndex: opening an index, verifying it and decoding it, verified or not, never panic.
func FuzzR_APK_008_ReadIndex(f *testing.F) {
	f.Add(fixture(f, "testdata/Packages-rsa.adb"))
	f.Add(fixture(f, "testdata/Packages-ecdsa.adb"))
	f.Add(inflate(f, fixture(f, "testdata/Packages-rsa.adb")))
	keys := []crypto.PublicKey{publicKey(f, "test-rsa.pub"), publicKey(f, "test-ecdsa.pub")}
	f.Fuzz(func(t *testing.T, b []byte) {
		x, err := OpenIndex(bytes.NewReader(b), limits, nil)
		if err != nil {
			return
		}
		_, _ = x.Verify(keys)
		_, _ = x.Decode(apkfile.NewBudget(1<<20, nil))
	})
}

func deps(ds []version.Dependency) string {
	out := make([]string, len(ds))
	for i, d := range ds {
		out[i] = d.String()
	}
	return strings.Join(out, " ")
}

func v2Info(t testing.TB) apkfile.Info {
	t.Helper()
	p, err := apkfile.Read(bytes.NewReader(fixture(t, "../apkfile/testdata/libjpeg-9f-r0.apk")), limits)
	if err != nil {
		t.Fatal(err)
	}
	return p.Info
}

func v3Info(t testing.TB) apkfile.Info {
	t.Helper()
	p, err := ReadPackage(bytes.NewReader(fixture(t, "testdata/464xlat-13.apk")), limits, nil)
	if err != nil {
		t.Fatal(err)
	}
	return p.Info
}

var (
	keysOnce sync.Once
	rsaKey   *rsa.PrivateKey
	ecKey    *ecdsa.PrivateKey
	keysErr  error
)

// signers are a 2,048-bit RSA key and an ECDSA P-256 key, generated once per test binary (R-APK-026).
func signers(t testing.TB) (*rsa.PrivateKey, *ecdsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		if rsaKey, keysErr = rsa.GenerateKey(rand.Reader, 2048); keysErr == nil {
			ecKey, keysErr = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		}
	})
	if keysErr != nil {
		t.Fatal(keysErr)
	}
	return rsaKey, ecKey
}

// inflate returns the uncompressed form of an ADBd file.
func inflate(t testing.TB, b []byte) []byte {
	t.Helper()
	out, err := io.ReadAll(flate.NewReader(bytes.NewReader(b[4:])))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// splitBlocks returns the blocks of an uncompressed file, each with its header and padding.
func splitBlocks(t *testing.T, plain []byte) [][]byte {
	t.Helper()
	var out [][]byte
	for i := 8; i < len(plain); {
		size := int(binary.LittleEndian.Uint32(plain[i:]) & blockSizeMax)
		end := i + size + (8-size%8)%8
		out = append(out, plain[i:end])
		i = end
	}
	return out
}

func block(typ uint32, payload []byte) []byte {
	var b bytes.Buffer
	writeBlock(&b, typ, payload)
	return b.Bytes()
}

// corrupt returns a copy of b with the 32-bit word at off set to v.
func corrupt(b []byte, off int, v uint32) []byte {
	out := slices.Clone(b)
	binary.LittleEndian.PutUint32(out[off:], v)
	return out
}

// rename returns a copy of an ADB block with the first blob old replaced by new, of the same length.
func rename(t *testing.T, b []byte, old, new string) []byte {
	t.Helper()
	i := bytes.Index(b, append([]byte{byte(len(old))}, old...))
	if i < 0 || len(old) != len(new) {
		t.Fatal("no such blob")
	}
	out := slices.Clone(b)
	copy(out[i+1:], new)
	return out
}
