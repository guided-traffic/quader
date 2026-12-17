package apkindex

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"io"
	"os"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

var limits = untrusted.Limits{UncompressedBytes: 1 << 20, Ratio: 100}

func fixture(t testing.TB, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// packages reads libjpeg-9f-r0.apk (noarch) and kea-3.2.1-r1.apk (x86_64) with Quader's package reader.
func packages(t testing.TB) []apkfile.Info {
	t.Helper()
	var out []apkfile.Info
	for _, f := range []string{"libjpeg-9f-r0.apk", "kea-3.2.1-r1.apk"} {
		p, err := apkfile.Read(bytes.NewReader(fixture(t, "../apkfile/testdata/"+f)), untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p.Info)
	}
	return out
}

// members returns the entries of an index member.
func entries(t *testing.T, member []byte) map[string]string {
	t.Helper()
	zr, err := gzip.NewReader(bytes.NewReader(member))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(zr)
	out := map[string]string{}
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(tr)
		out[h.Name] = string(b)
	}
}

// TestR_APK_007_TheIndexEqualsApkIndex: for libjpeg-9f-r0.apk and kea-3.2.1-r1.apk, Quader writes the DESCRIPTION and the APKINDEX
// that apk index --rewrite-arch x86_64 of apk-tools 2.14.13 wrote (testdata/make-fixtures.sh), byte for byte: the entries sorted,
// the fields in their order, the noarch libjpeg with A:x86_64. Read gives the same packages back from apk's file.
func TestR_APK_007_TheIndexEqualsApkIndex(t *testing.T) {
	golden := fixture(t, "testdata/APKINDEX.tar.gz")
	want := entries(t, golden)
	pkgs := packages(t)
	member, err := IndexMember("quader test index", "x86_64", pkgs)
	if err != nil {
		t.Fatal(err)
	}
	got := entries(t, member)
	if got["APKINDEX"] != want["APKINDEX"] || got["DESCRIPTION"] != want["DESCRIPTION"] || len(got) != 2 {
		t.Errorf("APKINDEX\n got %q\nwant %q", got["APKINDEX"], want["APKINDEX"])
	}
	ix, err := Read(bytes.NewReader(golden), limits)
	if err != nil {
		t.Fatal(err)
	}
	for i := range pkgs {
		pkgs[i].Arch = "x86_64"
	}
	if ix.Description != "quader test index" || len(ix.Signatures) != 0 || !reflect.DeepEqual(ix.Packages, []apkfile.Info{pkgs[1], pkgs[0]}) {
		t.Errorf("read back %q %+v", ix.Description, ix.Packages)
	}
}

// TestR_APK_007_ASignedIndexVerifies: an index Quader writes and co-signs with two keys reads back, verifies with either key alone
// (R-APK-012) and not with a third; its signature members are .SIGN.RSA256.<key file> in the signers' order, and the description is
// cut to 160 bytes.
func TestR_APK_007_ASignedIndexVerifies(t *testing.T) {
	a, b, c := keys(t)
	var buf bytes.Buffer
	signers := []Signer{{"alpine-local-1a2b3c4d.rsa.pub", a}, {"alpine-local-5e6f7a8b.rsa.pub", b}}
	if err := Write(&buf, strings.Repeat("d", 200), "x86_64", packages(t), signers); err != nil {
		t.Fatal(err)
	}
	ix, err := Read(bytes.NewReader(buf.Bytes()), limits)
	if err != nil {
		t.Fatal(err)
	}
	if len(ix.Signatures) != 2 || ix.Signatures[0].KeyName != "alpine-local-1a2b3c4d.rsa.pub" || ix.Signatures[0].Type != apkfile.SigRSA256 ||
		ix.Signatures[1].KeyName != "alpine-local-5e6f7a8b.rsa.pub" || len(ix.Description) != MaxDescriptionBytes || len(ix.Packages) != 2 {
		t.Fatalf("%+v", ix)
	}
	for i, k := range []*rsa.PublicKey{&a.PublicKey, &b.PublicKey} {
		if n, err := ix.Verify([]*rsa.PublicKey{&c.PublicKey, k}); err != nil || n != 1 {
			t.Errorf("key %d: %d %v", i, n, err)
		}
	}
	if _, err := ix.Verify([]*rsa.PublicKey{&c.PublicKey}); !errors.Is(err, ErrNoTrustedSignature) {
		t.Errorf("another key: %v", err)
	}
}

// TestR_APK_018_AnIndexIsSignedAgainByteForByte: a virtual repository signs a member's index again (R-APK-018): its index member stays
// byte for byte, the member's signature is replaced by one per signer in their order, and the result verifies with the new keys alone; a
// doc that is not the one read is refused.
func TestR_APK_018_AnIndexIsSignedAgainByteForByte(t *testing.T) {
	a, b, c := keys(t)
	var buf bytes.Buffer
	if err := Write(&buf, "upstream", "x86_64", packages(t), []Signer{{"upstream.rsa.pub", a}}); err != nil {
		t.Fatal(err)
	}
	doc := buf.Bytes()
	ix, err := Read(bytes.NewReader(doc), limits)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ix.Resign(&out, doc, []Signer{{"virtual-1.rsa.pub", b}, {"virtual-2.rsa.pub", c}}); err != nil {
		t.Fatal(err)
	}
	re, err := Read(bytes.NewReader(out.Bytes()), limits)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out.Bytes(), doc[ix.memberAt:]) || !bytes.Equal(re.Signed.SHA256, ix.Signed.SHA256) || len(re.Signatures) != 2 ||
		re.Signatures[0].KeyName != "virtual-1.rsa.pub" || re.Description != "upstream" || len(re.Packages) != 2 {
		t.Fatalf("%+v", re)
	}
	if _, err := re.Verify([]*rsa.PublicKey{&a.PublicKey}); !errors.Is(err, ErrNoTrustedSignature) {
		t.Errorf("the member's key still verifies: %v", err)
	}
	if n, err := re.Verify([]*rsa.PublicKey{&c.PublicKey}); err != nil || n != 0 {
		t.Errorf("the second signer: %d %v", n, err)
	}
	if err := ix.Resign(&out, doc[:len(doc)-1], nil); err == nil {
		t.Error("a doc that is not the one read is signed again")
	}
}

// TestR_APK_007_RefusedIndexes: what Read refuses, each 422 content_refused or 413.
func TestR_APK_007_RefusedIndexes(t *testing.T) {
	a, _, _ := keys(t)
	pkgs := packages(t)
	member, err := IndexMember("d", "x86_64", pkgs)
	if err != nil {
		t.Fatal(err)
	}
	var signed bytes.Buffer
	if err := Write(&signed, "d", "x86_64", pkgs, []Signer{{"k.rsa.pub", a}}); err != nil {
		t.Fatal(err)
	}
	sig := signed.Bytes()[:len(signed.Bytes())-len(member)]
	text := string(Text("x86_64", pkgs))
	tarGz := func(files ...string) []byte {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		for i := 0; i < len(files); i += 2 {
			_ = tw.WriteHeader(&tar.Header{Name: files[i], Mode: 0o644, Size: int64(len(files[i+1])), ModTime: time.Unix(0, 0), Typeflag: tar.TypeReg})
			_, _ = tw.Write([]byte(files[i+1]))
		}
		_ = tw.Close()
		_ = zw.Close()
		return buf.Bytes()
	}
	for _, c := range []struct {
		name   string
		file   []byte
		status int
	}{
		{"a signature after the index member", slices.Concat(member, sig), 422},
		{"nine signatures", slices.Concat(bytes.Repeat(sig, 9), member), 422},
		{"no index member", sig, 422},
		{"an entry without C:", tarGz("APKINDEX", "P:a\nV:1.0-r0\nA:x86_64\n\n"), 422},
		{"a field twice", tarGz("APKINDEX", strings.Replace(text, "P:kea\n", "P:kea\nP:kea\n", 1)), 422},
		{"a version outside the grammar", tarGz("APKINDEX", strings.Replace(text, "V:3.2.1-r1", "V:3.2.1-1", 1)), 422},
		{"a line that is no field", tarGz("APKINDEX", strings.Replace(text, "P:kea\n", "kea\n", 1)), 422},
		{"a third entry in the tar", tarGz("DESCRIPTION", "d", "APKINDEX", text, "EXTRA", "x"), 422},
		{"APKINDEX twice", tarGz("APKINDEX", text, "APKINDEX", text), 422},
		{"no APKINDEX", tarGz("DESCRIPTION", "d"), 422},
		{"not gzip", []byte("APKINDEX"), 422},
		{"an index member of more than the bound", tarGz("APKINDEX", text+strings.Repeat("\n", 2<<20)), 413},
	} {
		_, err := Read(bytes.NewReader(c.file), limits)
		var e *errs.Error
		if !errors.As(err, &e) || e.Status() != c.status || (c.status == 422 && e.Code != errs.CodeContentRefused) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// FuzzR_APK_007_Read: the reader and its verification never panic, and what it accepts has valid names, versions and identities.
func FuzzR_APK_007_Read(f *testing.F) {
	f.Add(fixture(f, "testdata/APKINDEX.tar.gz"))
	a, _, _ := keys(f)
	var buf bytes.Buffer
	if err := Write(&buf, "d", "x86_64", packages(f), []Signer{{"k.rsa.pub", a}}); err != nil {
		f.Fatal(err)
	}
	f.Add(buf.Bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		ix, err := Read(bytes.NewReader(b), limits)
		if err != nil {
			return
		}
		for _, p := range ix.Packages {
			if p.Check() != nil || len(p.Hash) == 0 {
				t.Fatalf("accepted %+v", p)
			}
		}
		_, _ = ix.Verify([]*rsa.PublicKey{&a.PublicKey})
	})
}

var (
	keysOnce sync.Once
	testKeys [3]*rsa.PrivateKey
	keysErr  error
)

// keys are three 2,048-bit keys generated once per test binary (R-APK-026).
func keys(t testing.TB) (a, b, c *rsa.PrivateKey) {
	t.Helper()
	keysOnce.Do(func() {
		for i := range testKeys {
			if testKeys[i], keysErr = rsa.GenerateKey(rand.Reader, 2048); keysErr != nil {
				return
			}
		}
	})
	if keysErr != nil {
		t.Fatal(keysErr)
	}
	return testKeys[0], testKeys[1], testKeys[2]
}
