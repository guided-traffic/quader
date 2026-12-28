package adb

import (
	"compress/flate"
	"crypto"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// IndexDoc is what WriteIndex writes: the description, the packages and the pkgname-spec (R-APK-008).
type IndexDoc struct {
	Description string
	// PkgnameSpec is where apk fetches a package relative to the line's URL: <arch>/${name}-${version}.apk for a directory.
	PkgnameSpec string
	Packages    []apkfile.Info
	// MaxBytes bounds the ADB block, 0 for what an offset reaches (MaxIndexBytes).
	MaxBytes int
	// Charge is asked for the memory of the sorted list and of the ADB block before either is made, nil for nobody
	// (formats/alpine.md Q-APK-45341). What reaches the writer is the caller's to charge.
	Charge func(n int64) error
}

// frameBytes is more than an ADB block holds beside its entries, its description and its pkgname-spec: the header, the list's first slot,
// the root object and their padding.
const frameBytes = 128

// blockSize is what the ADB block of ix takes at most, by the sizes of its entries (EntrySize). An index that passes its MaxBytes
// wherever its entries come to stand is ErrTooLarge here, before anything is made for it.
func (ix *IndexDoc) blockSize() (int64, error) {
	size, least := int64(frameBytes+len(ix.Description)+len(ix.PkgnameSpec)), int64(0)
	for i := range ix.Packages {
		n, _, err := EntrySize(ix.Packages[i])
		if err != nil {
			return 0, err
		}
		size += n
		least += n - 2*7 // the padding EntrySize adds, and as much less than it counts
	}
	limit := int64(MaxIndexBytes)
	if ix.MaxBytes > 0 {
		limit = min(limit, int64(ix.MaxBytes))
	}
	if least > limit {
		return 0, ErrTooLarge
	}
	return size, nil
}

// MaxIndexBytes is the most an ADB block holds: an offset in it has 28 bits.
const MaxIndexBytes = immediateMax

// ErrTooLarge is the error of an index that does not fit into one ADB block.
var ErrTooLarge = errors.New("the index is larger than an ADB block can hold")

// WriteIndex writes a v3 index, compressed (ADBd): the packages sorted by name and then by apk's version order, each with the fields
// it has, then one signature block of version 0 over SHA-512 per signer in their order, the active key's first during a rotation
// (R-APK-012). A signer is an RSA key, which is what Quader signs with (Q-APK-4); an ECDSA P-256 key signs too. Values are written
// as apk-v3(5) describes them, aligned as apk-tools aligns them, and nothing is deduplicated: an index apk reads need not be
// byte-equal to apk mkndx's. An index past MaxBytes is ErrTooLarge, an error of ix.Charge or of w is returned as it is.
func WriteIndex(w io.Writer, ix IndexDoc, signers []crypto.Signer) error {
	size, err := ix.blockSize()
	if err != nil {
		return err
	}
	if err := apkfile.Charge(ix.Charge, size+apkfile.InfoSize*int64(len(ix.Packages))); err != nil {
		return err
	}
	pkgs := slices.Clone(ix.Packages)
	slices.SortStableFunc(pkgs, func(a, b apkfile.Info) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return version.Compare(a.Version, b.Version)
	})
	e := newEncoder(size)
	e.max = ix.MaxBytes
	var root [3]uint32
	root[ndxDescription-1] = e.blob(ix.Description)
	items := make([]uint32, 0, len(pkgs))
	for _, p := range pkgs {
		v, err := e.info(p)
		if err != nil {
			return err
		}
		items = append(items, v)
	}
	if len(items) > 0 {
		root[ndxPackages-1] = e.array(items)
	}
	root[ndxPkgnameSpec-1] = e.blob(ix.PkgnameSpec)
	payload := e.finish(e.object(root[:]))
	if e.err == nil && len(payload)+4 > blockSizeMax {
		e.err = ErrTooLarge
	}
	if e.err != nil {
		return e.err
	}
	sum := sha512.Sum512(payload)
	return writeIndexFile(w, payload, sum[:], signers)
}

// Resign writes the index as OpenIndex read it, signed by signers instead of its own signature blocks: its ADB block byte for byte,
// so that its description, its pkgname-spec and every package stay as they are, then one signature block per signer in their order,
// compressed (formats/alpine.md R-APK-018).
func (x *Frame) Resign(w io.Writer, signers []crypto.Signer) error {
	return writeIndexFile(w, x.f.adb, x.f.sha512, signers)
}

// writeIndexFile writes an index file of the ADB block payload, whose SHA-512 is sum, with a signature block per signer, compressed.
func writeIndexFile(w io.Writer, payload, sum []byte, signers []crypto.Signer) error {
	sigs := make([][]byte, len(signers))
	for i, s := range signers {
		var err error
		if sigs[i], err = sign(s, SchemaIndex, sum); err != nil {
			return err
		}
	}
	if _, err := io.WriteString(w, "ADBd"); err != nil {
		return err
	}
	zw, err := flate.NewWriter(w, flate.BestCompression)
	if err != nil {
		return err
	}
	if _, err := io.WriteString(zw, "ADB."+SchemaIndex); err != nil {
		return err
	}
	if err := writeBlock(zw, blockADB, payload); err != nil {
		return err
	}
	for _, sig := range sigs {
		if err := writeBlock(zw, blockSIG, sig); err != nil {
			return err
		}
	}
	return zw.Close()
}

// writeBlock writes a block straight to w: the ADB block may be as large as the index, so no copy of it is made.
func writeBlock(w io.Writer, typ uint32, payload []byte) error {
	size := len(payload) + 4
	var h [4]byte
	binary.LittleEndian.PutUint32(h[:], typ<<30|uint32(size)) //nolint:gosec // G115: WriteIndex keeps a block below blockSizeMax
	for _, b := range [][]byte{h[:], payload, make([]byte, (8-size%8)%8)} {
		if _, err := w.Write(b); err != nil {
			return err
		}
	}
	return nil
}

// encoder appends values to an ADB block's payload. Offsets count from the payload, which starts 12 bytes into an uncompressed
// file (the magic, the schema, the block header); alignment is to the file, as apk-tools aligns: four bytes for objects, arrays and
// 32-bit values, eight for 64-bit ones.
//
// An encoder that only measures (EntrySize) keeps no byte: it counts them, and what a decoder spends beside them.
type encoder struct {
	p       []byte
	err     error
	max     int // the largest offset, 0 for what 28 bits hold
	measure bool
	n       int   // the payload's bytes, where measure is set
	spent   int64 // what Decode spends on what was written, beside the payload
}

const payloadInFile = 12

// newEncoder returns an encoder with room for a payload of size bytes.
func newEncoder(size int64) *encoder { return &encoder{p: make([]byte, adbHeader, size)} }

// at is the offset of the next byte.
func (e *encoder) at() int {
	if e.measure {
		return e.n
	}
	return len(e.p)
}

func (e *encoder) put(b ...byte) {
	if e.measure {
		e.n += len(b)
		return
	}
	e.p = append(e.p, b...)
}

func (e *encoder) text(s string) {
	if e.measure {
		e.n += len(s)
		return
	}
	e.p = append(e.p, s...)
}

func (e *encoder) put16(v uint16) {
	var b [2]byte
	binary.LittleEndian.PutUint16(b[:], v)
	e.put(b[:]...)
}

func (e *encoder) put32(v uint32) {
	var b [4]byte
	binary.LittleEndian.PutUint32(b[:], v)
	e.put(b[:]...)
}

func (e *encoder) align(n int) {
	for (e.at()+payloadInFile)%n != 0 {
		e.put(0)
	}
}

func (e *encoder) tag(typ uint32, off int) uint32 {
	if off > immediateMax || (e.max > 0 && off > e.max) {
		e.err = ErrTooLarge
		return 0
	}
	return typ<<28 | uint32(off) //nolint:gosec // G115: off is at most immediateMax, checked above
}

// blob writes a string; "" is null.
func (e *encoder) blob(s string) uint32 {
	switch {
	case s == "":
		return 0
	case len(s) <= 0xff:
		off := e.at()
		e.put(byte(len(s))) //nolint:gosec // G115: the case bounds len(s) to 0xff
		e.text(s)
		return e.tag(typeBlob8, off)
	case len(s) <= 0xffff:
		e.align(2)
		off := e.at()
		e.put16(uint16(len(s))) //nolint:gosec // G115: the case bounds len(s) to 0xffff
		e.text(s)
		return e.tag(typeBlob16, off)
	}
	if len(s) > blockSizeMax {
		e.err = errors.New("a value is larger than an ADB block can hold")
		return 0
	}
	e.align(4)
	off := e.at()
	e.put32(uint32(len(s))) //nolint:gosec // G115: len(s) is at most blockSizeMax, checked above
	e.text(s)
	return e.tag(typeBlob32, off)
}

// integer writes n: immediate up to 28 bits, else 32 or 64 bits.
func (e *encoder) integer(n int64) uint32 {
	switch {
	case n < 0:
		e.err = errors.New("a negative integer")
		return 0
	case n <= immediateMax:
		return typeInt<<28 | uint32(n)
	case n <= 0xffffffff:
		e.align(4)
		off := e.at()
		e.put32(uint32(n))
		return e.tag(typeInt32, off)
	}
	e.align(8)
	off := e.at()
	e.put32(uint32(n)) //nolint:gosec // G115: the low half, then the high half
	e.put32(uint32(n >> 32))
	return e.tag(typeInt64, off)
}

// object writes the slots of an object, without its trailing nulls.
func (e *encoder) object(fields []uint32) uint32 {
	n := len(fields)
	for n > 0 && fields[n-1] == 0 {
		n--
	}
	return e.slots(typeObject, fields[:n])
}

func (e *encoder) array(items []uint32) uint32 { return e.slots(typeArray, items) }

func (e *encoder) slots(typ uint32, vals []uint32) uint32 {
	if len(vals) >= blockSizeMax/4 {
		e.err = errors.New("a list is larger than an ADB block can hold")
		return 0
	}
	e.align(4)
	off := e.at()
	e.put32(uint32(len(vals) + 1)) //nolint:gosec // G115: len(vals) is below blockSizeMax/4, checked above
	for _, v := range vals {
		e.put32(v)
	}
	e.spent += slotBytes * int64(len(vals)+1)
	return e.tag(typ, off)
}

// finish writes the ADB header (compatibility version 0, version 0, the root) and returns the payload.
func (e *encoder) finish(root uint32) []byte {
	binary.LittleEndian.PutUint32(e.p[4:8], root)
	return e.p
}

// info writes a package info object with the fields the package has; installed-size and file-size always, as apk-tools writes them.
func (e *encoder) info(p apkfile.Info) (uint32, error) {
	e.spent += apkfile.InfoBytes
	var f [piTags]uint32
	f[piName-1] = e.blob(p.Name)
	f[piVersion-1] = e.blob(p.Version)
	f[piHashes-1] = e.blob(string(p.Hash))
	f[piDescription-1] = e.blob(p.Description)
	f[piArch-1] = e.blob(p.Arch)
	f[piLicense-1] = e.blob(p.License)
	f[piOrigin-1] = e.blob(p.Origin)
	f[piMaintainer-1] = e.blob(p.Maintainer)
	f[piURL-1] = e.blob(p.URL)
	if c, err := hex.DecodeString(p.Commit); err == nil {
		f[piRepoCommit-1] = e.blob(string(c))
	}
	if p.BuildTime != 0 {
		f[piBuildTime-1] = e.integer(p.BuildTime)
	}
	f[piInstalledSize-1] = e.integer(p.InstalledSize)
	f[piFileSize-1] = e.integer(p.FileSize)
	if p.ProviderPriority != 0 {
		f[piProviderPriority-1] = e.integer(p.ProviderPriority)
	}
	f[piDepends-1] = e.dependencies(p.Depends)
	f[piProvides-1] = e.dependencies(p.Provides)
	f[piReplaces-1] = e.dependencies(p.Replaces)
	f[piInstallIf-1] = e.dependencies(p.InstallIf)
	f[piRecommends-1] = e.dependencies(p.Recommends)
	if p.Layer != 0 {
		f[piLayer-1] = e.integer(p.Layer)
	}
	if len(p.Tags) > 0 {
		tags := make([]uint32, len(p.Tags))
		for i, t := range p.Tags {
			tags[i] = e.blob(t)
		}
		e.spent += apkfile.TextBytes * int64(len(tags))
		f[piTags-1] = e.array(tags)
	}
	v := e.object(f[:])
	return v, e.err
}

func (e *encoder) dependencies(ds []version.Dependency) uint32 {
	if len(ds) == 0 {
		return 0
	}
	items := make([]uint32, len(ds))
	for i, d := range ds {
		var f [depMatch]uint32
		f[depName-1] = e.blob(d.Name)
		f[depVersion-1] = e.blob(d.Version)
		if m, ok := d.Match(); ok {
			f[depMatch-1] = e.integer(int64(m))
		}
		items[i] = e.object(f[:])
	}
	e.spent += apkfile.DependencyBytes * int64(len(ds))
	return e.array(items)
}

// slotBytes is a slot of an object or an array.
const slotBytes = 4

// EntrySize is what the entry of p takes of a v3 index at most: its bytes in the ADB block, its slot in the list of packages included, and
// what Decode spends on it beside the block. What stands before an entry moves its padding by up to seven bytes, which are counted, so the
// sizes of an index's entries add up to no less than WriteIndex writes. An error is one WriteIndex would end with.
func EntrySize(p apkfile.Info) (size, decoded int64, err error) {
	const start = 2*8 - payloadInFile // where the file, whose bytes the padding aligns, stands at a multiple of eight
	e := &encoder{measure: true, n: start}
	if _, err := e.info(p); err != nil {
		return 0, 0, err
	}
	return int64(e.n-start) + 7 + slotBytes, e.spent + slotBytes, nil
}
