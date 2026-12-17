package dirindex

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

func key(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func row(name, v, format, arch string, identity byte) rows.Package {
	n := 20
	if format == rows.FormatV3 {
		n = 32
	}
	return rows.Package{
		Name: name, Version: v, Format: format, PackageArch: arch, Identity: bytes.Repeat([]byte{identity}, n), Size: 1024,
		InstalledSize: 4096, Description: name + " for the test", License: "MIT", Origin: name, Depends: []string{"so:libc.musl-x86_64.so.1"},
	}
}

func read(t *testing.T, ix Indexes) (*apkindex.Index, *adb.Index) {
	t.Helper()
	v2, err := apkindex.Read(bytes.NewReader(ix.V2), untrusted.Limits{})
	if err != nil {
		t.Fatalf("read the v2 index: %v", err)
	}
	v3, err := adb.ReadIndex(bytes.NewReader(ix.V3), untrusted.Limits{})
	if err != nil {
		t.Fatalf("read the v3 index: %v", err)
	}
	return v2, v3
}

// TestR_APK_006_TheV2IndexListsTheV2PackagesTheV3IndexAll renders a directory of one v2 and one v3 package: APKINDEX.tar.gz lists the
// v2 package with the directory's architecture, Packages.adb both with their own, and both carry the description and the spec of
// R-APK-007 and R-APK-008.
func TestR_APK_006_TheV2IndexListsTheV2PackagesTheV3IndexAll(t *testing.T) {
	k := key(t)
	pkgs := []rows.Package{row("hello", "1.0-r0", rows.FormatV2, "noarch", 1), row("tool", "2.0-r1", rows.FormatV3, "x86_64", 2)}
	desc := Description("team/alpine-local", "v3.25/main/x86_64")
	ix, err := Render(desc, "v3.25/main/x86_64", pkgs, []Signer{{KeyName: "alpine-local-00000000.rsa.pub", Key: k}})
	if err != nil {
		t.Fatal(err)
	}
	v2, v3 := read(t, ix)
	if desc != "team/alpine-local v3.25/main" || v2.Description != desc || v3.Description != desc {
		t.Errorf("descriptions %q, %q, %q", desc, v2.Description, v3.Description)
	}
	if len(v2.Packages) != 1 || v2.Packages[0].Name != "hello" || v2.Packages[0].Arch != "x86_64" {
		t.Errorf("v2 packages %+v, want hello with the directory's architecture", v2.Packages)
	}
	if len(v3.Packages) != 2 || v3.Packages[0].Arch != "noarch" || v3.Packages[1].Name != "tool" {
		t.Errorf("v3 packages %+v, want hello (noarch) and tool", v3.Packages)
	}
	if v3.PkgnameSpec != "x86_64/${name}-${version}.apk" {
		t.Errorf("pkgname-spec %q", v3.PkgnameSpec)
	}
	if Description("team/alpine-local", "x86_64") != "team/alpine-local" {
		t.Error("a directory at the top is described by the repository alone")
	}
}

// TestR_APK_012_AnIndexCoSignedByTwoKeysVerifiesWithEither renders a directory signed by the active key A and the next key B: each
// index verifies with A alone and with B alone, and A's signature comes first.
func TestR_APK_012_AnIndexCoSignedByTwoKeysVerifiesWithEither(t *testing.T) {
	a, b := key(t), key(t)
	ix, err := Render("team/alpine-local", "x86_64", []rows.Package{row("hello", "1.0-r0", rows.FormatV2, "x86_64", 1)},
		[]Signer{{KeyName: "alpine-local-aaaaaaaa.rsa.pub", Key: a}, {KeyName: "alpine-local-bbbbbbbb.rsa.pub", Key: b}})
	if err != nil {
		t.Fatal(err)
	}
	v2, v3 := read(t, ix)
	if len(v2.Signatures) != 2 || v2.Signatures[0].KeyName != "alpine-local-aaaaaaaa.rsa.pub" {
		t.Errorf("v2 signatures %+v, want A's then B's", v2.Signatures)
	}
	if len(v3.Signatures) != 2 {
		t.Errorf("v3 signature blocks %d, want 2", len(v3.Signatures))
	}
	for name, k := range map[string]*rsa.PrivateKey{"A": a, "B": b} {
		if _, err := v2.Verify([]*rsa.PublicKey{&k.PublicKey}); err != nil {
			t.Errorf("the v2 index does not verify with %s alone: %v", name, err)
		}
		if _, err := v3.Verify([]crypto.PublicKey{&k.PublicKey}); err != nil {
			t.Errorf("the v3 index does not verify with %s alone: %v", name, err)
		}
	}
	if _, err := v2.Verify([]*rsa.PublicKey{&key(t).PublicKey}); err == nil {
		t.Error("the v2 index verifies with a third key")
	}
}

// TestR_APK_006_ADirectoryOfV3PackagesKeepsASignedEmptyV2Index renders a directory of v3 packages only: its v2 index lists nothing
// and is signed, so a v2 line reads an empty directory rather than a missing one.
func TestR_APK_006_ADirectoryOfV3PackagesKeepsASignedEmptyV2Index(t *testing.T) {
	k := key(t)
	ix, err := Render("team/alpine-local", "x86_64", []rows.Package{row("tool", "2.0-r1", rows.FormatV3, "x86_64", 2)},
		[]Signer{{KeyName: "alpine-local-00000000.rsa.pub", Key: k}})
	if err != nil {
		t.Fatal(err)
	}
	v2, _ := read(t, ix)
	if len(v2.Packages) != 0 {
		t.Errorf("v2 packages %+v, want none", v2.Packages)
	}
	if _, err := v2.Verify([]*rsa.PublicKey{&k.PublicKey}); err != nil {
		t.Errorf("the empty v2 index does not verify: %v", err)
	}
}
