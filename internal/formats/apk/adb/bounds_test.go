package adb

import (
	"bytes"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
)

// indexOf is an unsigned v3 index whose list of packages holds the values items returns.
func indexOf(items func(e *encoder) []uint32) []byte {
	e := newEncoder()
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
