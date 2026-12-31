package adb

import (
	"bufio"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxSignatureBytes bounds the payload of one SIG block.
const MaxSignatureBytes = apkfile.MaxSignatureBytes

// ratioSlack is what the decompressor may have produced ahead of the compressed bytes it consumed.
const ratioSlack = 128 << 10

// Signature is one signature block of version 0: the hash algorithm of the ADB block's digest, the key id and the signature. A block
// of another version is kept with its version and the bytes after its header in Value, and never verifies.
type Signature struct {
	Version uint8
	HashAlg uint8
	KeyID   [16]byte
	Value   []byte
	// Block is the block's whole payload, its header included: the signature object a detector names (formats/alpine.md R-APK-024).
	Block []byte
}

// file is what the block reader yields.
type file struct {
	schema     string
	adb        []byte // the ADB block's payload
	sha256     []byte // of adb: the identity of a package
	sha512     []byte // of adb: what a signature covers
	signatures []Signature
	dataBlocks int
	files      *fileList // of a package whose DATA blocks are read
	size       int64     // the bytes of the file
	charge     func(int64) error
}

// counter counts the raw bytes of a file under the decompressor.
type counter struct {
	br *bufio.Reader
	n  int64
}

func (c *counter) Read(p []byte) (int, error) {
	n, err := c.br.Read(p)
	c.n += int64(n)
	return n, err
}

func (c *counter) ReadByte() (byte, error) {
	b, err := c.br.ReadByte()
	if err == nil {
		c.n++
	}
	return b, err
}

// dataBlocks is what readFile does with DATA blocks.
type dataBlocks uint8

const (
	// noData refuses a DATA block and holds the ADB block to no compression ratio (an index, Q-APK-16630).
	noData dataBlocks = iota
	// readData holds each DATA block to the file it is for (fileList) and drops its content (a package).
	readData
	// headOnly stops at the first DATA block: the ADB block and the signature blocks of a package, the rest unread.
	headOnly
)

// readFile reads the blocks of an ADB file of the given schema. data tells whether DATA blocks may follow and whether they are read
// (checked, their content dropped) or end the read. lim bounds the ADB block (UncompressedBytes), its compression ratio, but for an index's, and
// the bytes a compressed file inflates to in all (StreamBytes). charge, where it is not nil, is asked for the ADB block's memory before the block is read.
func readFile(r io.Reader, schema string, data dataBlocks, lim untrusted.Limits, charge func(int64) error) (*file, error) {
	lim = untrusted.DefaultLimits().Tighten(lim)
	raw := &counter{br: bufio.NewReaderSize(r, 32<<10)}
	var magic [4]byte
	if _, err := io.ReadFull(raw, magic[:]); err != nil {
		return nil, shortRead(err, "the file is shorter than its magic")
	}
	var src io.Reader = raw
	inflated := &inflation{raw: raw, max: lim.StreamBytes, pkg: data != noData}
	switch string(magic[:]) {
	case "ADB.":
	case "ADBd":
		inflated.r = flate.NewReader(raw)
		src = inflated
		if _, err := io.ReadFull(src, magic[:]); err != nil || string(magic[:]) != "ADB." {
			return nil, invalidOr(err, "the compressed file does not start with ADB.")
		}
	case "ADBc":
		return nil, malformed("the file names its own compression, which no supported client writes")
	default:
		return nil, malformed("the file is not an ADB file")
	}
	var s [4]byte
	if _, err := io.ReadFull(src, s[:]); err != nil {
		return nil, shortRead(err, "the file has no schema")
	}
	if string(s[:]) != schema {
		return nil, malformed(fmt.Sprintf("the schema is %q, not %q", s[:], schema))
	}
	f := &file{schema: schema, charge: charge}
	err := f.blocks(src, data, lim, inflated)
	switch {
	case errors.Is(err, errHead):
		return f, nil
	case err != nil:
		return nil, err
	}
	if inflated.r != nil {
		// The deflate stream has ended; nothing may follow it.
		if _, err := raw.br.Peek(1); !errors.Is(err, io.EOF) {
			if err != nil {
				return nil, err
			}
			return nil, malformed("bytes follow the compressed stream")
		}
	}
	f.size = raw.n
	return f, nil
}

// errHead ends the read of a file in headOnly at its first DATA block.
var errHead = errors.New("adb: the head of the file is read")

func (f *file) blocks(src io.Reader, data dataBlocks, lim untrusted.Limits, inflated *inflation) error {
	for n := 0; ; n++ {
		var h [4]byte
		if _, err := io.ReadFull(src, h[:]); err != nil {
			if errors.Is(err, io.EOF) && n > 0 {
				return f.files.whole()
			}
			return shortRead(err, "a block header is cut")
		}
		word := binary.LittleEndian.Uint32(h[:])
		typ, size := word>>30, int64(word&blockSizeMax)
		if size < 4 {
			return malformed("a block is shorter than its header")
		}
		payload := size - 4
		if err := f.check(n, typ, payload, data == readData || data == headOnly, lim); err != nil {
			return err
		}
		if typ == blockDATA && data == headOnly {
			return errHead
		}
		switch typ {
		case blockADB:
			if data == noData {
				lim.Ratio = 0
			}
			if err := f.readADB(src, payload, lim, inflated); err != nil {
				return err
			}
			if data == readData {
				var err error
				if f.files, err = newFileList(f.adb); err != nil {
					return err
				}
			}
		case blockSIG:
			b := make([]byte, payload)
			if _, err := io.ReadFull(src, b); err != nil {
				return shortRead(err, "a block overruns the file")
			}
			sig, err := parseSignature(b)
			if err != nil {
				return err
			}
			f.signatures = append(f.signatures, sig)
		default:
			if err := f.files.take(src, payload); err != nil {
				return err
			}
			f.dataBlocks++
		}
		if err := padding(src, size); err != nil {
			return err
		}
	}
}

// check applies the order and the bounds of the blocks: one ADB block first, then SIG blocks, then DATA blocks.
func (f *file) check(n int, typ uint32, payload int64, data bool, lim untrusted.Limits) error {
	switch {
	case typ == blockEXT:
		return malformed("the file holds an extended block, which apk-v3(5) does not allow")
	case n == 0 && typ != blockADB:
		return malformed("the file does not start with an ADB block")
	case n > 0 && typ == blockADB:
		return malformed("the file holds a second ADB block")
	case typ == blockSIG && f.dataBlocks > 0:
		return malformed("a signature block follows a data block")
	case typ == blockSIG && len(f.signatures) == apkfile.MaxSignatures:
		return malformed(fmt.Sprintf("the file holds more than %d signature blocks", apkfile.MaxSignatures))
	case typ == blockSIG && payload > MaxSignatureBytes:
		return tooLarge(data, fmt.Sprintf("a signature block is larger than %d bytes", MaxSignatureBytes), errs.BoundArchiveEntryBytes, errs.BoundSignatureBytes, MaxSignatureBytes, payload)
	case typ == blockDATA && !data:
		return malformed("an index holds a data block")
	case typ == blockADB && payload > lim.UncompressedBytes:
		return tooLarge(data, fmt.Sprintf("the ADB block is larger than %d bytes", lim.UncompressedBytes), errs.BoundArchiveEntryBytes, errs.BoundAPKIndexBytes, lim.UncompressedBytes, payload)
	case typ == blockADB && payload < adbHeader:
		return malformed("the ADB block is shorter than its header")
	}
	return nil
}

// readADB reads the ADB block; a Ratio of zero in lim holds its compression to none.
func (f *file) readADB(src io.Reader, payload int64, lim untrusted.Limits, inflated *inflation) error {
	if f.charge != nil {
		if err := f.charge(2 * payload); err != nil { // the buffer grows as the bytes come, to at most twice what it holds
			return err
		}
	}
	var buf bytes.Buffer
	if _, err := io.CopyN(&buf, src, payload); err != nil {
		return shortRead(err, "the ADB block overruns the file")
	}
	if lim.Ratio > 0 && inflated.r != nil && inflated.n > int64(lim.Ratio)*inflated.raw.n+ratioSlack {
		return untrusted.TooLarge(fmt.Sprintf("the ADB block compresses by more than %d:1", lim.Ratio),
			untrusted.PastRatio(lim.Ratio, inflated.n, inflated.raw.n))
	}
	f.adb = buf.Bytes()
	s256 := sha256.Sum256(f.adb)
	s512 := sha512.Sum512(f.adb)
	f.sha256, f.sha512 = s256[:], s512[:]
	return nil
}

// tooLarge is the refusal at a bound, marked with ofPackage where the file is a package, which is an archive, and with ofIndex where it is
// an index, which is none (remote-curation.md R-CUR-034).
func tooLarge(pkg bool, detail string, ofPackage, ofIndex errs.BoundKey, limit, value int64) error {
	key := ofPackage
	if !pkg {
		key = ofIndex
	}
	return untrusted.TooLarge(detail, errs.WithBound(key, limit, value))
}

// padding reads the zero bytes that align a block of size bytes to 8.
func padding(src io.Reader, size int64) error {
	n := (8 - size%8) % 8
	if n == 0 {
		return nil
	}
	var pad [8]byte
	if _, err := io.ReadFull(src, pad[:n]); err != nil {
		return shortRead(err, "a block's padding is cut")
	}
	for _, b := range pad[:n] {
		if b != 0 {
			return malformed("a block's padding is not zero")
		}
	}
	return nil
}

func parseSignature(b []byte) (Signature, error) {
	if len(b) < 2 || b[0] == 0 && len(b) < 18 {
		return Signature{}, malformed("a signature block is shorter than its header")
	}
	s := Signature{Version: b[0], HashAlg: b[1], Value: b[2:], Block: b}
	if s.Version == 0 {
		copy(s.KeyID[:], b[2:18])
		s.Value = b[18:]
	}
	return s, nil
}

// inflation is the decompressed stream of an ADBd file, bounded in all.
type inflation struct {
	r   io.Reader
	raw *counter
	n   int64
	max int64
	pkg bool // of a package, not an index
}

func (i *inflation) Read(p []byte) (int, error) {
	n, err := i.r.Read(p)
	i.n += int64(n)
	if i.n > i.max {
		return n, tooLarge(i.pkg, fmt.Sprintf("the file inflates to more than %d bytes", i.max), errs.BoundArchiveUnpackedBytes, errs.BoundAPKIndexBytes, i.max, i.n)
	}
	return n, err
}

// malformed is a structure the block reader refuses; ReadPackage and OpenIndex turn it into their refusal.
type malformed string

func (m malformed) Error() string { return string(m) }

// refuse turns a malformed structure into the reader's refusal and keeps a crossed bound and a failure of the source.
func refuse(err error, invalid func(string) *errs.Error) error {
	var m malformed
	if errors.As(err, &m) {
		return invalid(string(m))
	}
	return err
}

// shortRead turns an end of the input inside a structure into a malformed one and keeps any other failure.
func shortRead(err error, detail string) error {
	return invalidOr(err, detail)
}

func invalidOr(err error, detail string) error {
	var ce flate.CorruptInputError
	switch {
	case err == nil, errors.Is(err, io.EOF), errors.Is(err, io.ErrUnexpectedEOF), errors.As(err, &ce):
		return malformed(detail)
	}
	return err
}
