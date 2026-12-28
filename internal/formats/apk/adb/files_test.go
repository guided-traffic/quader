package adb

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // G505: a hash a file list may name
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// refusedFor checks a 422 apk_package_invalid whose detail holds why.
func refusedFor(t *testing.T, name string, file []byte, why string) {
	t.Helper()
	_, err := ReadPackage(bytes.NewReader(file), limits, nil)
	var e *errs.Error
	if !errors.As(err, &e) || e.Status() != 422 || e.Code != errs.CodeAPKPackageInvalid || !strings.Contains(e.Detail, why) {
		t.Errorf("%s: %v, want 422 %s with %q", name, err, errs.CodeAPKPackageInvalid, why)
	}
}

// TestR_APK_004_APackagesDataAreTheFilesItsListNames: the package apk mkpkg wrote over files, links, a pipe, a device, empty files and an
// empty directory reads, a DATA block for each of its four files with content and none for the others. With one byte of a block's content
// changed, a block of another length, one left out, one twice, two in another order or one shorter than its header it is refused, though its
// ADB block, and with it its identity, is the same (Q-APK-22660). Unit tier, files of under 2 KB, milliseconds.
func TestR_APK_004_APackagesDataAreTheFilesItsListNames(t *testing.T) {
	raw := fixture(t, "testdata/mkpkg-files.apk")
	p, err := ReadPackage(bytes.NewReader(raw), limits, nil)
	if err != nil || p.Name != "demo" || p.DataBlocks != 4 {
		t.Fatalf("the package apk mkpkg wrote: %+v, %v", p, err)
	}
	blocks := splitBlocks(t, inflate(t, raw)) // the ADB block, then top, etc/ahard, usr/lib/a/x and usr/lib/b/x
	pkg := func(data ...[]byte) []byte {
		return slices.Concat([]byte("ADB.pckg"), blocks[0], slices.Concat(data...))
	}
	top, hard, a, b := blocks[1], blocks[2], blocks[3], blocks[4]
	if _, err := ReadPackage(bytes.NewReader(pkg(top, hard, a, b)), limits, nil); err != nil {
		t.Fatalf("its blocks put together again: %v", err)
	}
	changed := slices.Clone(hard)
	changed[4+dataHeader] ^= 1
	place := func(dir, file uint32) []byte {
		return binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint32(nil, dir), file)
	}
	const next = "a data block is not that of the next file the package lists"
	for _, c := range []struct {
		name string
		file []byte
		why  string
	}{
		{"one changed byte", pkg(top, changed, a, b), `the data of its file "etc/ahard" do not have the hash its file list names`},
		{"a byte more", pkg(block(blockDATA, append(place(1, 1), "top\n\n"...)), hard, a, b), `the data of its file "top" are 5 bytes, its file list names 4`},
		{"the last block left out", pkg(top, hard, a), `it holds no data of its file "usr/lib/b/x"`},
		{"a block left out", pkg(top, a, b), next},
		{"a block twice", pkg(top, top, hard, a, b), next},
		{"a block after the last file's", pkg(top, hard, a, b, b), next},
		{"another order", pkg(top, hard, b, a), next},
		{"a block shorter than its header", pkg(block(blockDATA, []byte("top\n"))), "a data block is shorter than its header"},
	} {
		refusedFor(t, c.name, c.file, c.why)
	}
}

// listing is a package whose paths dirs writes, followed by the DATA blocks.
func listing(dirs func(e *encoder) uint32, data ...[]byte) []byte {
	e := newEncoder(4096)
	info := e.object([]uint32{e.blob("demo"), e.blob("1.0-r0"), 0, 0, e.blob("x86_64")})
	root := e.object([]uint32{info, dirs(e)})
	return slices.Concat([]byte("ADB."+SchemaPackage), block(blockADB, e.finish(root)), slices.Concat(data...))
}

// TestR_APK_004_AFileListIsWalkedWithinBounds: a file list names a file's hash as SHA-1, SHA-256 or SHA-512 by its length, and a package
// that names another or none for a file with content is refused; so is a DATA block of a package without a file list, a list that does not
// read, and one that names one directory so often that a walk would pass the block's bytes. Unit tier, files of under 5 KB, milliseconds.
func TestR_APK_004_AFileListIsWalkedWithinBounds(t *testing.T) {
	const content = "hello\n"
	data := block(blockDATA, append([]byte{1, 0, 0, 0, 1, 0, 0, 0}, content...))
	oneFile := func(sum []byte) func(e *encoder) uint32 {
		return func(e *encoder) uint32 {
			f := e.object([]uint32{e.blob("hello"), 0, e.integer(int64(len(content))), 0, e.blob(string(sum))})
			return e.array([]uint32{e.object([]uint32{0, 0, e.array([]uint32{f})})})
		}
	}
	s1, s256, s512 := sha1.Sum([]byte(content)), sha256.Sum256([]byte(content)), sha512.Sum512([]byte(content)) //nolint:gosec // G401: as at the import
	for _, sum := range [][]byte{s1[:], s256[:], s512[:]} {
		if _, err := ReadPackage(bytes.NewReader(listing(oneFile(sum), data)), limits, nil); err != nil {
			t.Errorf("a hash of %d bytes: %v", len(sum), err)
		}
		other := slices.Clone(sum)
		other[0] ^= 1
		refusedFor(t, "another hash", listing(oneFile(other), data), "do not have the hash")
	}
	refusedFor(t, "a hash of 31 bytes", listing(oneFile(s256[:31]), data), `names no SHA-1, SHA-256 or SHA-512 for its file "hello"`)
	refusedFor(t, "no hash", listing(oneFile(nil), data), `names no SHA-1, SHA-256 or SHA-512 for its file "hello"`)
	refusedFor(t, "no file list", listing(func(*encoder) uint32 { return 0 }, data), "not that of the next file")
	refusedFor(t, "a file list that is a text", listing(func(e *encoder) uint32 { return e.blob("usr") }), "its file list does not read")
	refusedFor(t, "one directory many times", listing(func(e *encoder) uint32 {
		empty := e.object([]uint32{e.blob("empty")})
		dir := e.object([]uint32{e.blob("usr"), 0, e.array(slices.Repeat([]uint32{empty}, 500))})
		return e.array(slices.Repeat([]uint32{dir}, 500))
	}), "refer to each other too often")
}
