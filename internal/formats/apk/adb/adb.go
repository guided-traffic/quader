// Package adb reads and writes apk's v3 files (apk-v3(5), formats/alpine.md R-APK-004 and R-APK-008): a v3 package, an ADB file of
// the schema pckg, and a v3 index (Packages.adb), one of the schema indx, with their signature blocks of version 0. A file is the
// magic ADB. (uncompressed) or ADBd (the rest a raw deflate stream that starts with ADB. again), the schema, then blocks of a 32-bit
// little-endian header (two bits of type, 30 bits of size including the header) padded to 8 bytes: one ADB block, zero to eight
// SIG blocks, zero or more DATA blocks. The ADB block holds an 8-byte header (compatibility and format version, reserved bytes, the
// root value) and the values; a value is a 32-bit tag of a type in its high 4 bits and an immediate or an offset from the block's
// payload in its low 28. It is written from the manual pages and observed bytes, not from apk-tools' code (Q-APK-13), and it imports
// only the standard library, errs, untrusted, scripttext and the apk leaves.
package adb

import (
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
)

// The schemas of the files this package reads.
const (
	SchemaPackage = "pckg"
	SchemaIndex   = "indx"
)

// Block types.
const (
	blockADB  = 0
	blockSIG  = 1
	blockDATA = 2
	blockEXT  = 3 // illegal in apk-v3(5)
)

// Value types, the high 4 bits of a tag.
const (
	typeSpecial = 0x0
	typeInt     = 0x1
	typeInt32   = 0x2
	typeInt64   = 0x3
	typeBlob8   = 0x8
	typeBlob16  = 0x9
	typeBlob32  = 0xa
	typeArray   = 0xd
	typeObject  = 0xe
)

const (
	immediateMax = 0x0fffffff
	blockSizeMax = 0x3fffffff
	adbHeader    = 8 // compatibility version, version, two reserved bytes, the root value
)

// The fields of the package info object (apk-package(5), in the order of R-APK-004).
const (
	piName = iota + 1
	piVersion
	piHashes
	piDescription
	piArch
	piLicense
	piOrigin
	piMaintainer
	piURL
	piRepoCommit
	piBuildTime
	piInstalledSize
	piFileSize
	piProviderPriority
	piDepends
	piProvides
	piReplaces
	piInstallIf
	piRecommends
	piLayer
	piTags
)

// The fields of a dependency object.
const (
	depName = iota + 1
	depVersion
	depMatch
)

// The fields of the root of an index.
const (
	ndxDescription = iota + 1
	ndxPackages
	ndxPkgnameSpec
)

// The fields of the root of a package.
const (
	pkgInfo = iota + 1
	pkgPaths
	pkgScripts
	pkgTriggers
	pkgReplacesPriority
)

// The fields of a directory object of a package's paths, and of a file object of its files.
const (
	dirName = iota + 1
	dirACL
	dirFiles
)

const (
	fileName = iota + 1
	fileACL
	fileSize
	fileMTime
	fileHash
	fileTarget // of a link, a device or a pipe
)

// scriptNames are the fields of a package's scripts object, in order.
var scriptNames = [...]string{"trigger", "pre-install", "post-install", "pre-deinstall", "post-deinstall", "pre-upgrade", "post-upgrade"}

// doc decodes the values of one ADB block's payload. Two bounds hold it, since values are shared by reference: every slot read counts
// against slots, a small multiple of the payload, which ends a file whose values refer to each other without end; and what the decode
// builds is spent from the budget before it is built, however little of the file names it. Strings are slices of one copy of the payload.
type doc struct {
	p      []byte
	s      string
	slot   int
	budget *apkfile.Budget
}

// errTooOften ends the read of a file whose values refer to each other without end: it is the block's, not that of the value read last.
var errTooOften = errors.New("the ADB block's values refer to each other too often")

func newDoc(p []byte, b *apkfile.Budget) (*doc, error) {
	if err := b.Spend(int64(len(p))); err != nil {
		return nil, err
	}
	return &doc{p: p, s: string(p), slot: len(p) + 4096, budget: b}, nil
}

func (d *doc) u32(off uint32) (uint32, error) {
	if uint64(off)+4 > uint64(len(d.p)) {
		return 0, fmt.Errorf("a value at %d lies outside the ADB block", off)
	}
	return binary.LittleEndian.Uint32(d.p[off:]), nil
}

// slotList is the slots of an array or an object, without the count in the first one, read where they stand.
type slotList []byte

func (l slotList) len() int { return len(l) / 4 }

// at returns slot i (counted from 1), 0 (null) when there are fewer.
func (l slotList) at(i int) uint32 {
	if i < 1 || i > l.len() {
		return 0
	}
	return binary.LittleEndian.Uint32(l[4*(i-1):])
}

// list returns the slots of an array or an object in place. The two differ in their schema only: OpenWrt's packages tag their arrays as
// objects, and apk reads either, so the reader takes either where its schema has one; what names the kind is the error's.
func (d *doc) list(v uint32, kind string) (slotList, error) {
	if t := v >> 28; t != typeArray && t != typeObject {
		return nil, fmt.Errorf("a value of type %#x stands where an %s is expected", t, kind)
	}
	off := v & immediateMax
	n, err := d.u32(off)
	if err != nil {
		return nil, err
	}
	end := uint64(off) + 4*uint64(n)
	if n == 0 || end > uint64(len(d.p)) {
		return nil, fmt.Errorf("an %s at %d overruns the ADB block", kind, off)
	}
	return slotList(d.p[off+4 : end]), nil
}

// slots returns the values of a list in a slice of their own, counted and spent.
func (d *doc) slots(v uint32, kind string) ([]uint32, error) {
	l, err := d.list(v, kind)
	if err != nil {
		return nil, err
	}
	n := l.len() + 1 // the count's slot too
	if d.slot -= n; d.slot < 0 {
		return nil, errTooOften
	}
	if err := d.budget.Spend(4 * int64(n)); err != nil {
		return nil, err
	}
	out := make([]uint32, l.len())
	for i := range out {
		out[i] = l.at(i + 1)
	}
	return out, nil
}

// field returns slot i (counted from 1) of an object, 0 (null) when the object has fewer.
func field(obj []uint32, i int) uint32 {
	if i-1 < len(obj) {
		return obj[i-1]
	}
	return 0
}

// blob returns a blob's bytes as a string; null is "".
func (d *doc) blob(v uint32) (string, error) {
	start, end, err := d.span(v)
	if err != nil {
		return "", err
	}
	return d.s[start:end], nil
}

// span returns where a blob's bytes stand in the payload; those of null are none.
func (d *doc) span(v uint32) (start, end uint64, err error) {
	if v == 0 {
		return 0, 0, nil
	}
	off := uint64(v & immediateMax)
	var n uint64
	switch v >> 28 {
	case typeBlob8:
		if off+1 > uint64(len(d.p)) {
			return 0, 0, fmt.Errorf("a blob at %d lies outside the ADB block", off)
		}
		start, n = off+1, uint64(d.p[off])
	case typeBlob16:
		if off+2 > uint64(len(d.p)) {
			return 0, 0, fmt.Errorf("a blob at %d lies outside the ADB block", off)
		}
		start, n = off+2, uint64(binary.LittleEndian.Uint16(d.p[off:]))
	case typeBlob32:
		l, err := d.u32(uint32(off))
		if err != nil {
			return 0, 0, err
		}
		start, n = off+4, uint64(l)
	default:
		return 0, 0, fmt.Errorf("a value of type %#x stands where a blob is expected", v>>28)
	}
	if start+n > uint64(len(d.p)) {
		return 0, 0, fmt.Errorf("a blob at %d overruns the ADB block", off)
	}
	return start, start + n, nil
}

// digest returns a blob that is a digest or a commit, at most apkfile.MaxDigestBytes of it: what a decoder copies for every value that
// names the blob.
func (d *doc) digest(v uint32, what string) (string, error) {
	s, err := d.blob(v)
	if err == nil && len(s) > apkfile.MaxDigestBytes {
		return "", fmt.Errorf("%s is longer than %d bytes", what, apkfile.MaxDigestBytes)
	}
	return s, err
}

// integer returns an integer value; null is 0.
func (d *doc) integer(v uint32) (int64, error) {
	off := v & immediateMax
	var n uint64
	switch v >> 28 {
	case typeSpecial:
		if v != 0 {
			return 0, fmt.Errorf("a value of type %#x stands where an integer is expected", v>>28)
		}
		return 0, nil
	case typeInt:
		return int64(off), nil
	case typeInt32:
		x, err := d.u32(off)
		if err != nil {
			return 0, err
		}
		n = uint64(x)
	case typeInt64:
		if uint64(off)+8 > uint64(len(d.p)) {
			return 0, fmt.Errorf("a value at %d lies outside the ADB block", off)
		}
		n = binary.LittleEndian.Uint64(d.p[off:])
	default:
		return 0, fmt.Errorf("a value of type %#x stands where an integer is expected", v>>28)
	}
	if n > 1<<63-1 {
		return 0, fmt.Errorf("an integer is larger than 63 bits")
	}
	return int64(n), nil
}
