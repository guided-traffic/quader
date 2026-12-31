package adb

import (
	"bytes"
	"compress/flate"
	"errors"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// indexOf is an unsigned v3 index whose list of packages holds the values items returns.
func indexOf(items func(e *encoder) []uint32) []byte {
	e := newEncoder(4096)
	list := e.array(items(e))
	return append([]byte("ADB."+SchemaIndex), block(blockADB, e.finish(e.object([]uint32{0, list})))...)
}

// allocated is what f allocates in bytes, all goroutines counted.
func allocated(f func()) uint64 {
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	f()
	runtime.ReadMemStats(&b)
	return b.TotalAlloc - a.TotalAlloc
}

// TestR_APK_015_ADecodeIsBoundedInWhatItBuilds: a v3 index can name one value many times and declare more than it holds. An identity and a
// commit are at most 64 bytes, refused before they are copied; a list of 10,000 packages that are none builds no 10,000 packages; and
// 500 references to one package, 2 KiB of a file, end with 413 and the bound's key once they decode to more than the budget (SR-017).
// Unit tier, files of 100 bytes to 40 KiB.
func TestR_APK_015_ADecodeIsBoundedInWhatItBuilds(t *testing.T) {
	pkg := func(hash, commit int) func(e *encoder) []uint32 {
		return func(e *encoder) []uint32 {
			obj := make([]uint32, piRepoCommit)
			obj[piName-1], obj[piVersion-1], obj[piArch-1] = e.blob("libfoo"), e.blob("1.0-r0"), e.blob("x86_64")
			obj[piHashes-1], obj[piRepoCommit-1] = e.blob(strings.Repeat("h", hash)), e.blob(strings.Repeat("c", commit))
			return []uint32{e.object(obj)}
		}
	}
	for _, c := range []struct {
		name         string
		hash, commit int
		refusal      string
	}{
		{"the longest digests", 64, 64, ""},
		{"an identity of 65 bytes", 65, 20, "an identity is longer than 64 bytes"},
		{"a commit of 1 KiB", 32, 1 << 10, "a commit is longer than 64 bytes"},
	} {
		_, err := readIndex(indexOf(pkg(c.hash, c.commit)))
		if (err == nil) != (c.refusal == "") || (err != nil && !strings.Contains(err.Error(), c.refusal)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.refusal)
		}
	}

	nulls := indexOf(func(*encoder) []uint32 { return make([]uint32, 10_000) })
	if n := allocated(func() {
		if _, err := readIndex(nulls); err == nil {
			t.Error("a list of nulls reads as packages")
		}
	}); n > 1<<20 {
		t.Errorf("an index of %d bytes that lists 10,000 nulls allocates %d bytes", len(nulls), n)
	}

	shared := indexOf(func(e *encoder) []uint32 { return slices.Repeat(pkg(32, 20)(e), 500) })
	x, err := OpenIndex(bytes.NewReader(shared), limits, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ix, err := x.Decode(apkfile.NewBudget(apkfile.MaxDecodedBytes, nil)); err != nil || len(ix.Packages) != 500 {
		t.Errorf("500 references within the budget: %v", err)
	}
	_, err = x.Decode(apkfile.NewBudget(64<<10, nil))
	e, _ := errs.As(err)
	if e == nil || e.Status() != http.StatusRequestEntityTooLarge || e.Bound == nil || e.Bound.Key != errs.BoundAPKDecodedBytes {
		t.Errorf("500 references of a file of %d bytes beyond a budget of 64 KiB: %v, want 413 with the bound", len(shared), err)
	}
}

// TestR_APK_015_WhatAnIndexKeepsIsChargedBeforeItIsRead: opening an index charges the ADB block before its bytes are taken, decoding it
// what it builds, and an error of the charge ends either as it is. Unit tier, the index of 1 KiB apk mkndx wrote.
func TestR_APK_015_WhatAnIndexKeepsIsChargedBeforeItIsRead(t *testing.T) {
	doc := fixture(t, "testdata/Packages-rsa.adb")
	var charged int64
	x, err := OpenIndex(bytes.NewReader(doc), limits, func(n int64) error { charged += n; return nil })
	if err != nil || charged < int64(len(x.f.adb)) {
		t.Fatalf("opened with %d bytes charged: %v", charged, err)
	}
	full := errors.New("no room")
	refuse := func(int64) error { return full }
	if _, err := OpenIndex(bytes.NewReader(doc), limits, refuse); !errors.Is(err, full) {
		t.Errorf("opened without room: %v", err)
	}
	if _, err := x.Decode(apkfile.NewBudget(apkfile.MaxDecodedBytes, refuse)); !errors.Is(err, full) {
		t.Errorf("decoded without room: %v", err)
	}
}

// TestR_APK_004_WhatAPackageKeepsIsChargedBeforeItIsRead: reading a v3 package charges its ADB block before its bytes are taken and then
// what is built of it; an error of either charge ends the read as it is, not as a fault of the package. Unit tier, OpenWrt's package of
// 5 KB.
func TestR_APK_004_WhatAPackageKeepsIsChargedBeforeItIsRead(t *testing.T) {
	doc := fixture(t, "testdata/464xlat-13.apk")
	var charges []int64
	if _, err := ReadPackage(bytes.NewReader(doc), limits, func(n int64) error { charges = append(charges, n); return nil }); err != nil {
		t.Fatal(err)
	}
	var charged int64
	for _, n := range charges {
		charged += n
	}
	if len(charges) < 2 || charged < charges[0]+apkfile.InfoBytes {
		t.Fatalf("charged %v, want the block and what is built of it", charges)
	}
	full := errors.New("no room")
	for refused := range len(charges) {
		asked := 0
		_, err := ReadPackage(bytes.NewReader(doc), limits, func(int64) error {
			if asked++; asked > refused {
				return full
			}
			return nil
		})
		if !errors.Is(err, full) {
			t.Errorf("without room for charge %d of %d: %v", refused+1, len(charges), err)
		}
	}
}

// TestR_APK_015_AnIndexIsHeldToItsSizesAlone: a v3 index that compresses by more than a package may is read, one whose ADB block is past the
// uncompressed bytes is 413, and a package of the same block is refused by its ratio (R-APK-004, Q-APK-16630). Unit tier, 800 KB built
// in memory.
func TestR_APK_015_AnIndexIsHeldToItsSizesAlone(t *testing.T) {
	pkgs := slices.Repeat([]apkfile.Info{{Name: "a", Version: "1.0-r0", Arch: "x86_64", Description: strings.Repeat("d", 4000)}}, 200)
	var doc bytes.Buffer
	if err := WriteIndex(&doc, IndexDoc{Packages: pkgs}, nil); err != nil {
		t.Fatal(err)
	}
	plain := inflate(t, doc.Bytes())
	if len(plain) < 100*doc.Len()+2*ratioSlack {
		t.Fatalf("%d bytes in %d: the index does not compress as the test needs it", len(plain), doc.Len())
	}
	if ix, err := readIndex(doc.Bytes()); err != nil || len(ix.Packages) != len(pkgs) {
		t.Errorf("an index within its sizes: %v", err)
	}
	_, err := OpenIndex(bytes.NewReader(doc.Bytes()), untrusted.Limits{UncompressedBytes: 700 << 10}, nil)
	if b, ok := errs.BoundIs(err, errs.BoundAPKIndexBytes); !untrusted.IsTooLarge(err) || !ok || b.Limit != 700<<10 || b.Value <= b.Limit {
		t.Errorf("an ADB block past its bytes: %v, bound %+v, want 413 with the index's bound", err, b)
	}

	pkg := bytes.NewBufferString("ADBd")
	zw, _ := flate.NewWriter(pkg, flate.BestCompression)
	_, _ = zw.Write(bytes.Replace(plain, []byte(SchemaIndex), []byte(SchemaPackage), 1))
	_ = zw.Close()
	file := slices.Clone(pkg.Bytes())
	if _, err := ReadPackage(pkg, limits, nil); !untrusted.IsTooLarge(err) || !strings.Contains(err.Error(), "compresses by more than 100:1") {
		t.Errorf("a package of the same block: %v, want it refused by its ratio", err)
	}
	// A package is an archive, and its bounds are an archive's (R-CUR-034).
	for _, c := range []struct {
		lim   untrusted.Limits
		key   errs.BoundKey
		limit int64
	}{
		{limits, errs.BoundArchiveRatio, 100},
		{untrusted.Limits{UncompressedBytes: 10 << 10}, errs.BoundArchiveEntryBytes, 10 << 10},
		{untrusted.Limits{StreamBytes: 1}, errs.BoundArchiveUnpackedBytes, 1},
	} {
		_, err := ReadPackage(bytes.NewReader(file), c.lim, nil)
		if b, _ := errs.BoundOf(err); b.Key != c.key || b.Limit != c.limit || b.Value <= b.Limit {
			t.Errorf("a package at %s: %v, bound %+v", c.key, err, b)
		}
	}
}

// TestR_APK_008_AnUnreadableEntryCostsOnlyItself: of a v3 index of three entries whose second does not read, whatever makes it so, the other
// two are read, and the one left out is counted with its reason (Q-APK-8170); an index none of whose entries reads is refused. What bounds
// the whole block ends the whole read, wherever it is crossed: the budget, and the values that refer to each other too often. Unit
// tier, indexes of under 10 KB.
func TestR_APK_008_AnUnreadableEntryCostsOnlyItself(t *testing.T) {
	entry := func(e *encoder, name string, more map[int]uint32) uint32 {
		obj := make([]uint32, piRecommends)
		obj[piName-1], obj[piVersion-1], obj[piArch-1] = e.blob(name), e.blob("1.0-r0"), e.blob("x86_64")
		for field, v := range more {
			obj[field-1] = v
		}
		return e.object(obj)
	}
	three := func(bad func(e *encoder) uint32) func(e *encoder) []uint32 {
		return func(e *encoder) []uint32 { return []uint32{entry(e, "first", nil), bad(e), entry(e, "last", nil)} }
	}
	const outside = uint32(typeObject<<28 | immediateMax)
	for _, c := range []struct {
		reason string
		bad    func(e *encoder) uint32
	}{
		{"a null stands where a package info is expected", func(*encoder) uint32 { return 0 }},
		{"lies outside the ADB block", func(*encoder) uint32 { return outside }},
		{`the name "-bad" is not an apk package name`, func(e *encoder) uint32 { return entry(e, "-bad", nil) }},
		{`the version "1.0-1" is not an apk version`, func(e *encoder) uint32 { return entry(e, "bad", map[int]uint32{piVersion: e.blob("1.0-1")}) }},
		{"an identity is longer than 64 bytes", func(e *encoder) uint32 {
			return entry(e, "bad", map[int]uint32{piHashes: e.blob(strings.Repeat("h", 65))})
		}},
		{`a dependency "a=" is not one apk writes`, func(e *encoder) uint32 {
			return entry(e, "bad", map[int]uint32{piDepends: e.array([]uint32{e.object([]uint32{e.blob("a=")})})})
		}},
	} {
		ix, err := readIndex(indexOf(three(c.bad)))
		if err != nil {
			t.Errorf("%s: %v, want the others read", c.reason, err)
			continue
		}
		if len(ix.Packages) != 2 || ix.Packages[0].Name != "first" || ix.Packages[1].Name != "last" ||
			ix.Skipped.Count != 1 || !strings.HasPrefix(ix.Skipped.First.Error(), "entry 2: ") || !strings.Contains(ix.Skipped.First.Error(), c.reason) {
			t.Errorf("%s: %d packages read, skipped %+v", c.reason, len(ix.Packages), ix.Skipped)
		}
		_, err = readIndex(indexOf(func(e *encoder) []uint32 { return []uint32{c.bad(e), c.bad(e)} }))
		if e, _ := errs.As(err); e == nil || e.Code != errs.CodeContentRefused || !strings.Contains(e.Detail, "none of the index's 2 entries reads; entry 1: ") {
			t.Errorf("%s, in every entry: %v", c.reason, err)
		}
	}

	// Entries that share one list of 1,000 nulls: each reads the list and does not read itself, until the block's values are read too often.
	doc := indexOf(func(e *encoder) []uint32 {
		bad := entry(e, "bad", map[int]uint32{piDepends: e.array(make([]uint32, 1000))})
		return slices.Concat([]uint32{entry(e, "first", nil)}, slices.Repeat([]uint32{bad}, 50), []uint32{entry(e, "last", nil)})
	})
	if _, err := readIndex(doc); err == nil || !strings.Contains(err.Error(), "refer to each other too often") {
		t.Errorf("values read too often: %v, want the index refused", err)
	}
	x, err := OpenIndex(bytes.NewReader(doc), limits, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := x.Decode(apkfile.NewBudget(12<<10, nil)); err == nil || !untrusted.IsTooLarge(err) {
		t.Errorf("a budget that ends inside an entry: %v, want 413", err)
	}
}

// TestR_APK_018_AnIndexIsWrittenIntoWhatItCharged: writing an index charges its sorted list and its ADB block before either is made, and the
// block fits that room; an error of the charge ends the write as it is, with nothing written; an index whose entries are past MaxBytes
// ends before anything is charged. Unit tier, entries of a few bytes to 5 KB, and one block of 2 MB built in memory.
func TestR_APK_018_AnIndexIsWrittenIntoWhatItCharged(t *testing.T) {
	var pkgs []apkfile.Info
	for i := range 40 {
		pkgs = append(pkgs, apkfile.Info{
			Name: "lib" + strings.Repeat("a", i+1), Version: "1.0-r0", Arch: "x86_64", Hash: bytes.Repeat([]byte{1}, 32),
			Description: strings.Repeat("d", i*i*3), License: "MIT", Tags: slices.Repeat([]string{"a=b"}, i),
		})
	}
	for n := range len(pkgs) + 1 {
		var charged int64
		doc := IndexDoc{Description: strings.Repeat("v", n), Packages: pkgs[:n], Charge: func(n int64) error { charged += n; return nil }}
		var buf bytes.Buffer
		if err := WriteIndex(&buf, doc, nil); err != nil {
			t.Fatal(err)
		}
		block := inflate(t, buf.Bytes())
		if room := charged - apkfile.InfoSize*int64(n); int64(len(block)-payloadInFile) > room || room > int64(len(block))+int64(14*n)+frameBytes {
			t.Fatalf("%d packages: a block of %d bytes, %d charged for it", n, len(block)-payloadInFile, room)
		}
	}

	// The block never grows out of its room: beside what is charged the write makes the compressor, 1.2 MB, alone.
	var charged int64
	large := slices.Repeat([]apkfile.Info{{Name: "a", Version: "1", Arch: "x86_64", Hash: []byte{1}, Description: strings.Repeat("d", 50_000)}}, 40)
	if n := allocated(func() {
		if err := WriteIndex(io.Discard, IndexDoc{Packages: large, Charge: func(n int64) error { charged += n; return nil }}, nil); err != nil {
			t.Error(err)
		}
	}); n > uint64(charged)+2<<20 { //nolint:gosec // G115: a sum of sizes
		t.Errorf("the write allocates %d bytes, charged are %d", n, charged)
	}

	var buf bytes.Buffer
	full := errors.New("no room")
	if err := WriteIndex(&buf, IndexDoc{Packages: pkgs, Charge: func(int64) error { return full }}, nil); !errors.Is(err, full) || buf.Len() != 0 {
		t.Errorf("without room: %v, %d bytes written", err, buf.Len())
	}
	asked := false
	err := WriteIndex(&buf, IndexDoc{Packages: pkgs, MaxBytes: 1 << 10, Charge: func(int64) error { asked = true; return nil }}, nil)
	if !errors.Is(err, ErrTooLarge) || asked || buf.Len() != 0 {
		t.Errorf("past MaxBytes: %v, charged %v, %d bytes written", err, asked, buf.Len())
	}
}
