package apkindex

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"fmt"
	"io"
	"os"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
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

// read opens and decodes a v2 index as the remote does, without a charge.
func read(doc []byte) (*Index, error) {
	x, err := Open(doc, limits)
	if err != nil {
		return nil, err
	}
	return x.Decode(apkfile.NewBudget(apkfile.MaxDecodedBytes, nil))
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
// the fields in their order, the noarch libjpeg with A:x86_64. Decode gives the same packages back from apk's file.
func TestR_APK_007_TheIndexEqualsApkIndex(t *testing.T) {
	golden := fixture(t, "testdata/APKINDEX.tar.gz")
	want := entries(t, golden)
	pkgs := packages(t)
	member, err := IndexMember("quader test index", "x86_64", pkgs, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := entries(t, member)
	if got["APKINDEX"] != want["APKINDEX"] || got["DESCRIPTION"] != want["DESCRIPTION"] || len(got) != 2 {
		t.Errorf("APKINDEX\n got %q\nwant %q", got["APKINDEX"], want["APKINDEX"])
	}
	ix, err := read(golden)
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
	if err := Write(&buf, strings.Repeat("d", 200), "x86_64", packages(t), signers, nil); err != nil {
		t.Fatal(err)
	}
	ix, err := read(buf.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if len(ix.Signatures) != 2 || ix.Signatures[0].KeyName != "alpine-local-1a2b3c4d.rsa.pub" || ix.Signatures[0].Type != apkfile.SigRSA256 ||
		ix.Signatures[1].KeyName != "alpine-local-5e6f7a8b.rsa.pub" || len(ix.Description) != MaxDescriptionBytes || len(ix.Packages) != 2 {
		t.Fatalf("%+v", ix)
	}
	for i, k := range []*rsa.PublicKey{&a.PublicKey, &b.PublicKey} {
		if n, _, err := ix.Verify([]*rsa.PublicKey{&c.PublicKey, k}); err != nil || n != 1 {
			t.Errorf("key %d: %d %v", i, n, err)
		}
	}
	if _, _, err := ix.Verify([]*rsa.PublicKey{&c.PublicKey}); !errors.Is(err, ErrNoTrustedSignature) {
		t.Errorf("another key: %v", err)
	}
}

// TestR_APK_018_AnIndexIsSignedAgainByteForByte: a virtual repository signs a member's index again (R-APK-018): its index member stays
// byte for byte, the member's signature is replaced by one per signer in their order, and the result verifies with the new keys alone.
func TestR_APK_018_AnIndexIsSignedAgainByteForByte(t *testing.T) {
	a, b, c := keys(t)
	var buf bytes.Buffer
	if err := Write(&buf, "upstream", "x86_64", packages(t), []Signer{{"upstream.rsa.pub", a}}, nil); err != nil {
		t.Fatal(err)
	}
	doc := buf.Bytes()
	ix, err := read(doc)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := ix.Resign(&out, []Signer{{"virtual-1.rsa.pub", b}, {"virtual-2.rsa.pub", c}}); err != nil {
		t.Fatal(err)
	}
	re, err := read(out.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasSuffix(out.Bytes(), ix.member) || !bytes.Equal(re.Signed.SHA256, ix.Signed.SHA256) || len(re.Signatures) != 2 ||
		re.Signatures[0].KeyName != "virtual-1.rsa.pub" || re.Description != "upstream" || len(re.Packages) != 2 {
		t.Fatalf("%+v", re)
	}
	if _, _, err := re.Verify([]*rsa.PublicKey{&a.PublicKey}); !errors.Is(err, ErrNoTrustedSignature) {
		t.Errorf("the member's key still verifies: %v", err)
	}
	if n, _, err := re.Verify([]*rsa.PublicKey{&c.PublicKey}); err != nil || n != 0 {
		t.Errorf("the second signer: %d %v", n, err)
	}
}

// TestR_APK_007_RefusedIndexes: what Open and Decode refuse, each 422 content_refused or 413.
func TestR_APK_007_RefusedIndexes(t *testing.T) {
	a, _, _ := keys(t)
	pkgs := packages(t)
	member, err := IndexMember("d", "x86_64", pkgs, nil)
	if err != nil {
		t.Fatal(err)
	}
	var signed bytes.Buffer
	if err := Write(&signed, "d", "x86_64", pkgs, []Signer{{"k.rsa.pub", a}}, nil); err != nil {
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
		{"a signature that names its key by more than a file name can hold", slices.Concat(tarGz(".SIGN.RSA256."+strings.Repeat("k", 256), "s"), member), 422},
		{"no index member", sig, 422},
		{"no entry but one without C:", tarGz("APKINDEX", "P:a\nV:1.0-r0\nA:x86_64\n\n"), 422},
		{"a third entry in the tar", tarGz("DESCRIPTION", "d", "APKINDEX", text, "EXTRA", "x"), 422},
		{"APKINDEX twice", tarGz("APKINDEX", text, "APKINDEX", text), 422},
		{"no APKINDEX", tarGz("DESCRIPTION", "d"), 422},
		{"not gzip", []byte("APKINDEX"), 422},
		{"an index member of more than the bound", tarGz("APKINDEX", text+strings.Repeat("\n", 2<<20)), 413},
	} {
		_, err := read(c.file)
		var e *errs.Error
		if !errors.As(err, &e) || e.Status() != c.status || (c.status == 422 && e.Code != errs.CodeContentRefused) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}

// TestR_APK_007_EveryMemberIsHeldToTheTarRules: the tar of a signature member and of the index member is held to the rules of the shared
// tar reader: one extension header of a kind before an entry, nothing but zeros after the archive's end, of which any number is read, and a
// regular file of the type 0 alone (Q-APK-4662, Q-ARCH-48930). Unit tier, archives of a few KB.
func TestR_APK_007_EveryMemberIsHeldToTheTarRules(t *testing.T) {
	entry := func(name, body string, close bool) []byte {
		var b bytes.Buffer
		tw := tar.NewWriter(&b)
		_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(body))
		_ = tw.Flush()
		if close {
			_ = tw.Close()
		}
		return b.Bytes()
	}
	member := func(parts ...[]byte) []byte {
		var b bytes.Buffer
		zw, _ := gzip.NewWriterLevel(&b, gzip.NoCompression)
		_, _ = zw.Write(slices.Concat(parts...))
		_ = zw.Close()
		return b.Bytes()
	}
	// typed is an archive whose first header has a type Go's writer does not write so.
	typed := func(typ byte, archive []byte) []byte {
		out := slices.Clone(archive)
		out[156] = typ
		var sum int64
		copy(out[148:156], "        ")
		for _, c := range out[:512] {
			sum += int64(c)
		}
		copy(out[148:156], fmt.Sprintf("%06o\x00 ", sum))
		return out
	}
	// A GNU long name is an extension header Go's writer makes no two of.
	long := typed(tar.TypeGNULongName, entry("././@LongLink", "APKINDEX\x00", false))

	sig, index := entry(".SIGN.RSA256.k.rsa.pub", "s", false), entry("APKINDEX", "", true)
	zeros, data := make([]byte, 4<<10), []byte("data")
	for _, c := range []struct {
		name, want string
		file       []byte
	}{
		{"zeros after both", "", slices.Concat(member(sig, zeros), member(index, zeros))},
		{"one long name", "", member(long, index)},
		{"two long names", `entry "APKINDEX" has two GNU long names`, member(long, long, index)},
		{"two long names before a signature", "has two GNU long names", slices.Concat(member(long, long, sig), member(index))},
		{"data after the index", "a member holds data after the end of its tar", member(index, zeros, data)},
		{"an index of the old type of a file", "APKINDEX is not a regular file", member(typed(0, index))},
		{"a signature of the old type of a file", "a signature is not a regular file", slices.Concat(member(typed(0, sig)), member(index))},
		{"data after a signature", "a member holds data after the end of its tar", slices.Concat(member(sig, zeros, data), member(index))},
	} {
		_, err := read(c.file)
		if c.want == "" {
			if err != nil {
				t.Errorf("%s: %v, want it read", c.name, err)
			}
			continue
		}
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeContentRefused || !strings.Contains(e.Detail, c.want) {
			t.Errorf("%s: %v, want %q", c.name, err, c.want)
		}
	}
}

// TestR_APK_015_AnIndexIsHeldToItsSizesAlone: an index that compresses by more than a package may is read, one past the uncompressed bytes is
// 413, and a signature member holds a signature and the end of its tar, not the index's bytes (Q-APK-16630). Unit tier, 900 KB of text
// built in memory.
func TestR_APK_015_AnIndexIsHeldToItsSizesAlone(t *testing.T) {
	a, _, _ := keys(t)
	pkgs := slices.Repeat([]apkfile.Info{{
		Name: "a", Version: "1.0-r0", Arch: "x86_64", Hash: make([]byte, 20), Description: strings.Repeat("d", 1000),
	}}, 800)
	var doc bytes.Buffer
	if err := Write(&doc, "d", "x86_64", pkgs, []Signer{{"k.rsa.pub", a}}, nil); err != nil {
		t.Fatal(err)
	}
	if text := len(Text("x86_64", pkgs)); text < 200*doc.Len() {
		t.Fatalf("%d bytes in %d: the index does not compress as the test needs it", text, doc.Len())
	}
	if ix, err := read(doc.Bytes()); err != nil || len(ix.Packages) != len(pkgs) {
		t.Errorf("an index within its sizes: %v", err)
	}
	_, err := Open(doc.Bytes(), untrusted.Limits{UncompressedBytes: 800 << 10})
	if b, ok := errs.BoundIs(err, errs.BoundAPKIndexBytes); !untrusted.IsTooLarge(err) || !ok || b.Limit != 800<<10 || b.Value != 800<<10+1 {
		t.Errorf("an index past its uncompressed bytes: %v, bound %+v, want 413 with the index's bound", err, b)
	}

	signature := func(zeros int) []byte {
		var b bytes.Buffer
		zw := gzip.NewWriter(&b)
		tw := tar.NewWriter(zw)
		_ = tw.WriteHeader(&tar.Header{Name: ".SIGN.RSA256.k.rsa.pub", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte("s"))
		_ = tw.Close()
		_, _ = zw.Write(make([]byte, zeros))
		_ = zw.Close()
		return b.Bytes()
	}
	index := memberOf("", nil)
	if _, err := Open(slices.Concat(signature(20<<10), index), limits); err != nil {
		t.Errorf("a signature in a record of tar's: %v", err)
	}
	_, err = Open(slices.Concat(signature(apkfile.MaxSignatureBytes+8<<10), index), limits)
	if b, ok := errs.BoundIs(err, errs.BoundSignatureBytes); !untrusted.IsTooLarge(err) || !ok || b.Value <= b.Limit {
		t.Errorf("a signature member past a signature's bytes: %v, bound %+v, want 413 with the signature's bound", err, b)
	}
}

// memberOf is an index member of an APKINDEX of text, stored uncompressed. sparse are the records of a sparse file, "map" and so on, which
// Go's writer drops under their own name: they are written as XNU.sparse and renamed.
func memberOf(text string, sparse map[string]string) []byte {
	rec := map[string]string{}
	for k, v := range sparse {
		rec["XNU.sparse."+k] = v
	}
	var plain, buf bytes.Buffer
	tw := tar.NewWriter(&plain)
	_ = tw.WriteHeader(&tar.Header{Name: "APKINDEX", Mode: 0o644, Size: int64(len(text)), Typeflag: tar.TypeReg, PAXRecords: rec})
	_, _ = tw.Write([]byte(text))
	_ = tw.Close()
	zw, _ := gzip.NewWriterLevel(&buf, gzip.NoCompression)
	_, _ = zw.Write(bytes.ReplaceAll(plain.Bytes(), []byte("XNU.sparse."), []byte("GNU.sparse.")))
	_ = zw.Close()
	return buf.Bytes()
}

// TestR_APK_007_AListGoesOnOnAFurtherLine: the lines of a list's letter are one list, as Alpine's community writes the provides of
// ocaml-compiler-libs; every other letter stands once. Unit tier, an entry of 100 bytes.
func TestR_APK_007_AListGoesOnOnAFurtherLine(t *testing.T) {
	const head = "C:Q1AAAAAAAAAAAAAAAAAAAAAAAAAAA=\nP:a\nV:1.0-r0\nA:x86_64\n"
	ix, err := read(memberOf(head+"D:b\np:c=1 d\ni:f\nD:g>2\np:e\ni:h\n\n", nil))
	if err != nil {
		t.Fatal(err)
	}
	p := ix.Packages[0]
	want := [][]version.Dependency{relations(t, "b", "g>2"), relations(t, "c=1", "d", "e"), relations(t, "f", "h")}
	if got := [][]version.Dependency{p.Depends, p.Provides, p.InstallIf}; !reflect.DeepEqual(got, want) {
		t.Errorf("the lists read %v", got)
	}
	if _, err := read(memberOf(head+"V:1.0-r1\n\n", nil)); err == nil || !strings.Contains(err.Error(), "the field V: stands twice") {
		t.Errorf("a version twice: %v", err)
	}
}

// relations parses dependencies.
func relations(t *testing.T, s ...string) (out []version.Dependency) {
	t.Helper()
	for _, d := range s {
		p, err := version.ParseDependency(d)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p)
	}
	return out
}

// TestR_APK_007_NoLineIsLongerThanApkReads: a long list is written on lines of its letter of at most 32 KiB each, reads back whole and is
// counted as it is written; a value that is no list and a single dependency are named where their line is longer than MaxLineBytes, not at
// it, and so is an index that holds such a line. Unit tier, entries of up to 130 KB, since their size is what is tested.
func TestR_APK_007_NoLineIsLongerThanApkReads(t *testing.T) {
	bare := apkfile.Info{Name: "a", Version: "1-r0", Arch: "x86_64", Hash: bytes.Repeat([]byte{7}, 20)}
	long := bare
	for i := range 3000 {
		long.Provides = append(long.Provides, relations(t, "cmd:tool-"+strconv.Itoa(i)+"=1")...)
	}
	long.Depends, long.InstallIf = long.Provides, long.Provides
	text := Text("x86_64", []apkfile.Info{long})
	lines := map[byte]int{}
	for line := range bytes.Lines(text) {
		lines[line[0]]++
		if len(line) > listLineBytes {
			t.Errorf("a line %c: of %d bytes", line[0], len(line))
		}
	}
	if lines['D'] != 2 || lines['p'] != 2 || lines['i'] != 2 || lines['P'] != 1 {
		t.Errorf("the lines by their letter: %v", lines)
	}
	var got Index
	err := got.decodeEntries(bytes.NewReader(text), apkfile.NewBudget(apkfile.MaxDecodedBytes, nil))
	if err != nil || got.LongLines || len(got.Packages) != 1 || !reflect.DeepEqual(got.Packages[0], long) {
		t.Errorf("the entry does not read back: %v", err)
	}
	if size, _ := EntrySize("x86_64", long); size != int64(len(text)) {
		t.Errorf("%d bytes are counted, %d written", size, len(text))
	}

	for letter, with := range map[byte]func(value string) apkfile.Info{
		'T': func(v string) apkfile.Info { i := bare; i.Description = v; return i },
		'D': func(v string) apkfile.Info { i := bare; i.Depends = relations(t, "b", v, "c"); return i },
	} {
		for over := range 2 {
			p := with(strings.Repeat("x", MaxLineBytes-len("T:\n")+over))
			k, size, ok := LongLine(p)
			if ok != (over == 1) || ok && (k != letter || size != MaxLineBytes+1) {
				t.Errorf("a line %c: %d bytes past the bound: %c %d %t", letter, over, k, size, ok)
			}
			var ix Index
			err := ix.decodeEntries(bytes.NewReader(Text("x86_64", []apkfile.Info{p})), apkfile.NewBudget(apkfile.MaxDecodedBytes, nil))
			if err != nil || ix.LongLines != ok {
				t.Errorf("an index with a line %c: %d bytes past the bound: long %t, %v", letter, over, ix.LongLines, err)
			}
		}
	}
}

// TestR_APK_015_AnIndexIsReadWithoutItsTextInMemory: an APKINDEX of 500,000 line feeds, which holds no package, is opened and decoded with
// less memory than it has bytes; what an entry builds is spent from the budget, one long line included, and more than the budget is 413
// with the bound's key; a sparse APKINDEX, whose holes no bound counts, is refused (SR-054). Unit tier, 500 KB of line
// feeds: more than twice what the reader's own buffers take, which do not grow with the index.
func TestR_APK_015_AnIndexIsReadWithoutItsTextInMemory(t *testing.T) {
	const feeds = 500_000
	doc := memberOf(strings.Repeat("\n", feeds), nil)
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	ix, err := read(doc)
	runtime.ReadMemStats(&b)
	if err != nil || len(ix.Packages) != 0 {
		t.Fatalf("an index of line feeds: %v", err)
	}
	if n := b.TotalAlloc - a.TotalAlloc; n >= feeds {
		t.Errorf("an APKINDEX of %d line feeds allocates %d bytes", feeds, n)
	}

	const entry = "C:Q1AAAAAAAAAAAAAAAAAAAAAAAAAAA=\nP:a\nV:1.0-r0\nA:x86_64\n"
	for name, text := range map[string]string{
		"100 entries":            strings.Repeat(entry+"\n", 100),
		"an entry of one line":   entry + "T:" + strings.Repeat("d", 64<<10) + "\n\n",
		"a list of 1,000 names":  entry + "D:" + strings.Repeat("b ", 1000) + "\n\n",
		"a line without its end": strings.Repeat("d", 64<<10),
	} {
		x, err := Open(memberOf(text, nil), limits)
		if err != nil {
			t.Fatal(err)
		}
		_, err = x.Decode(apkfile.NewBudget(64<<10, nil))
		if e, _ := errs.As(err); e == nil || e.Status() != 413 || e.Bound == nil || e.Bound.Key != errs.BoundAPKDecodedBytes {
			t.Errorf("%s beyond a budget of 64 KiB: %v, want 413 with the bound", name, err)
		}
	}

	hole := memberOf(entry+"\n", map[string]string{
		"numblocks": "1", "map": "0," + strconv.Itoa(len(entry)+1), "size": "1000000000",
	})
	if _, err := Open(hole, limits); err == nil || !strings.Contains(err.Error(), "is a sparse file") {
		t.Errorf("an APKINDEX of 1 GB of holes: %v", err)
	}
}

// TestR_APK_007_AnUnreadableEntryCostsOnlyItself: of an index of three entries whose second does not read, whatever makes it so, the other two
// are read, and the one left out is counted with its reason (Q-APK-8170); an index none of whose entries reads is refused, and a budget
// that ends inside an entry ends the whole read. Unit tier, indexes of under 1 KB, one of 2 KB.
func TestR_APK_007_AnUnreadableEntryCostsOnlyItself(t *testing.T) {
	entry := func(name, more string) string {
		return "C:Q1AAAAAAAAAAAAAAAAAAAAAAAAAAA=\nP:" + name + "\nV:1.0-r0\nA:x86_64\n" + more + "\n"
	}
	first, last := entry("first", ""), entry("last", "")
	for _, c := range []struct{ bad, reason string }{
		{"P:bad\nV:1.0-r0\nA:x86_64\n\n", "the entry has no identity (C:)"},
		{strings.Replace(entry("bad", ""), "C:Q1A", "C:Q9A", 1), "the field C: not an apk identity"},
		{entry("-bad", ""), `the name "-bad" is not an apk package name`},
		{strings.Replace(entry("bad", ""), "1.0-r0", "1.0-1", 1), `the version "1.0-1" is not an apk version`},
		{strings.Replace(entry("bad", ""), "A:x86_64", "A:../x", 1), `the architecture "../x" is not an architecture name`},
		{entry("bad", "D:a=\n"), `the field D: "a=" is not a dependency`},
		{entry("bad", "S:-1\n"), `the field S: "-1" is not a number`},
		{entry("bad", "V:1.1-r0\n"), "the field V: stands twice"},
		{entry("bad", "no field\n"), `the line "no field" is not <letter>:<value>`},
	} {
		ix, err := read(memberOf(first+c.bad+last, nil))
		if err != nil {
			t.Errorf("%s: %v, want the others read", c.reason, err)
			continue
		}
		if len(ix.Packages) != 2 || ix.Packages[0].Name != "first" || ix.Packages[1].Name != "last" ||
			ix.Skipped.Count != 1 || ix.Skipped.First.Error() != "entry 2: "+c.reason {
			t.Errorf("%s: %d packages read, skipped %+v", c.reason, len(ix.Packages), ix.Skipped)
		}
		_, err = read(memberOf(c.bad+c.bad, nil))
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeContentRefused || !strings.Contains(e.Detail, "none of the index's 2 entries reads; entry 1: "+c.reason) {
			t.Errorf("%s, in every entry: %v", c.reason, err)
		}
	}

	x, err := Open(memberOf(first+entry("bad", "D:"+strings.Repeat("b ", 1000)+"\n")+last, nil), limits)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.Decode(apkfile.NewBudget(64<<10, nil)); err == nil || !untrusted.IsTooLarge(err) {
		t.Errorf("a budget that ends inside the second entry: %v, want 413", err)
	}
}

// FuzzR_APK_007_Read: the reader and its verification never panic, and what it accepts has valid names, versions and identities.
func FuzzR_APK_007_Read(f *testing.F) {
	f.Add(fixture(f, "testdata/APKINDEX.tar.gz"))
	a, _, _ := keys(f)
	var buf bytes.Buffer
	if err := Write(&buf, "d", "x86_64", packages(f), []Signer{{"k.rsa.pub", a}}, nil); err != nil {
		f.Fatal(err)
	}
	f.Add(buf.Bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		ix, err := read(b)
		if err != nil {
			return
		}
		for _, p := range ix.Packages {
			if p.Check() != nil || len(p.Hash) == 0 {
				t.Fatalf("accepted %+v", p)
			}
		}
		_, _, _ = ix.Verify([]*rsa.PublicKey{&a.PublicKey})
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

// TestR_APK_009_AnEntrysSizeIsWhatIsWrittenAndRead: what EntrySize says an entry takes is what Text writes of it and what its decode
// spends, field by field and for the fixtures' packages. Unit tier, a few KB.
func TestR_APK_009_AnEntrysSizeIsWhatIsWrittenAndRead(t *testing.T) {
	bare := apkfile.Info{Name: "a", Version: "1-r0", Arch: "noarch", Hash: bytes.Repeat([]byte{7}, 20)}
	full := bare
	full.Description, full.URL, full.License, full.Origin, full.Maintainer, full.Commit = "ünï", "https://a.example", "MIT", "o", "m <m@a.example>", "0a0b"
	full.FileSize, full.InstalledSize, full.BuildTime, full.ProviderPriority = 1<<33, 1<<40, 1765960800, 5
	full.Depends, full.Provides = relations(t, "b", "c>=1.2-r3", "!d"), relations(t, "so:a.so.1=1.0")
	full.InstallIf, full.Replaces = relations(t, "e=2", "f"), relations(t, "g")
	pkgs := append(packages(t), bare, full)
	var decoded, largest int64
	for _, p := range pkgs {
		size, spends := EntrySize("x86_64", p)
		text := Text("x86_64", []apkfile.Info{p})
		if size != int64(len(text)) {
			t.Errorf("%s: %d bytes, written are %d", p.Name, size, len(text))
		}
		var spent int64
		if _, err := entry(text[:len(text)-2], apkfile.NewBudget(1<<20, func(n int64) error { spent += n; return nil })); err != nil || spent != spends {
			t.Errorf("%s: %d bytes to decode, spent are %d: %v", p.Name, spends, spent, err)
		}
		decoded, largest = decoded+spends, max(largest, size)
	}
	var spent int64
	b := apkfile.NewBudget(1<<20, func(n int64) error { spent += n; return nil })
	if err := new(Index).decodeEntries(bytes.NewReader(Text("x86_64", pkgs)), b); err != nil || spent < decoded || spent >= decoded+4*largest {
		t.Errorf("the whole index spends %d, its entries %d and the largest is %d: %v", spent, decoded, largest, err)
	}
}

// TestR_APK_018_AnIndexIsWrittenIntoWhatItCharged: writing an index charges its sorted list, its text, which fits that room, and its
// compressed member before each is made; an error of the charge ends the write as it is, with nothing written. Unit tier, a few KB.
func TestR_APK_018_AnIndexIsWrittenIntoWhatItCharged(t *testing.T) {
	pkgs := packages(t)
	var charges []int64
	var buf bytes.Buffer
	if err := Write(&buf, "d", "x86_64", pkgs, nil, func(n int64) error { charges = append(charges, n); return nil }); err != nil {
		t.Fatal(err)
	}
	text := Text("x86_64", pkgs)
	if len(charges) < 2 || charges[0] != int64(len(text))+apkfile.InfoSize*int64(len(pkgs)) || cap(text) != len(text) {
		t.Errorf("charged %v for a text of %d bytes in a room of %d and %d entries", charges, len(text), cap(text), len(pkgs))
	}
	var member int64
	for _, n := range charges[1:] {
		member += n
	}
	if member < int64(buf.Len()) {
		t.Errorf("%d bytes charged for a member of %d", member, buf.Len())
	}

	full := errors.New("no room")
	for refused := range len(charges) {
		var out bytes.Buffer
		asked := 0
		err := Write(&out, "d", "x86_64", pkgs, nil, func(int64) error {
			if asked++; asked > refused {
				return full
			}
			return nil
		})
		if !errors.Is(err, full) || out.Len() != 0 {
			t.Errorf("without room for charge %d: %v, %d bytes written", refused, err, out.Len())
		}
	}
}
