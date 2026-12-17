// Package index holds what the Cargo format reads of a publish and writes into a crate's index file (formats/cargo.md R-CARGO-006,
// R-CARGO-010): the frame of the publish body (two 32-bit little-endian lengths, the JSON and the .crate), the publish JSON with its
// checks, and the index line the JSON translates into, as the Cargo Book's Web API and Index Format pages describe them.
//
// It is a leaf: it imports errs, internal/formats/untrusted, the format's names and semver leaves and the standard library only.
package index

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
)

// MaxJSONBytes bounds the publish JSON (R-CARGO-010): the metadata and the README's text, which crates.io cuts far below it.
const MaxJSONBytes = 2 << 20

// Head is the first part of a publish body: the JSON, read into memory, and the length the frame declares for the .crate after it.
type Head struct {
	JSON      []byte
	CrateSize int64
}

// ReadHead reads the frame of a publish body up to the .crate (R-CARGO-010): a 32-bit little-endian length, the JSON of at most
// [MaxJSONBytes], a 32-bit little-endian length of the .crate. total is the body's declared length, or a negative number when it is
// not known: when it is, the lengths must add up to it exactly. A frame that does not is 400 cargo_invalid_publish; a failure of r
// passes through. The .crate's bytes follow in r: read them through [Head.Crate].
func ReadHead(r io.Reader, total int64) (Head, error) {
	n, err := readLength(r, "the length of the JSON")
	if err != nil {
		return Head{}, err
	}
	if n > MaxJSONBytes {
		return Head{}, invalidPublish("the JSON is %d bytes, more than %d", n, MaxJSONBytes)
	}
	if total >= 0 && 8+n > total {
		return Head{}, invalidPublish("the JSON's length %d does not fit the body of %d bytes", n, total)
	}
	h := Head{JSON: make([]byte, n)}
	if _, err := io.ReadFull(r, h.JSON); err != nil {
		return Head{}, short(err, "the body ends inside the JSON")
	}
	if h.CrateSize, err = readLength(r, "the length of the .crate"); err != nil {
		return Head{}, err
	}
	if total >= 0 && 8+n+h.CrateSize != total {
		return Head{}, invalidPublish("the lengths %d and %d with their 8 bytes are not the body's %d bytes", n, h.CrateSize, total)
	}
	return h, nil
}

func readLength(r io.Reader, what string) (int64, error) {
	var b [4]byte
	if _, err := io.ReadFull(r, b[:]); err != nil {
		return 0, short(err, "the body ends before "+what)
	}
	return int64(binary.LittleEndian.Uint32(b[:])), nil
}

// short turns an end of r into the frame's refusal and passes any other failure through.
func short(err error, detail string) error {
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return invalidPublish("%s", detail)
	}
	return err
}

// Crate is the .crate part of the body: exactly h.CrateSize bytes of r, the reader that follows [ReadHead]. A read that finds r ending
// before them, or finds a byte after them, fails with 400 cargo_invalid_publish, so that a reader that reads it to its end has read the
// whole body and only the .crate's bytes.
func (h Head) Crate(r io.Reader) io.Reader { return &crateReader{r: r, left: h.CrateSize} }

type crateReader struct {
	r    io.Reader
	left int64
	err  error
}

func (c *crateReader) Read(p []byte) (int, error) {
	if c.err != nil {
		return 0, c.err
	}
	if c.left == 0 {
		var one [1]byte
		n, err := io.ReadFull(c.r, one[:])
		switch {
		case n > 0:
			c.err = invalidPublish("the body holds bytes after the .crate")
		case errors.Is(err, io.EOF):
			c.err = io.EOF
		default:
			c.err = err
		}
		return 0, c.err
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.r.Read(p)
	c.left -= int64(n)
	if errors.Is(err, io.EOF) {
		if c.left > 0 {
			c.err = invalidPublish("the body ends %d bytes before the end of the .crate", c.left)
			return n, c.err
		}
		err = nil
	}
	return n, err
}

func invalidPublish(format string, a ...any) *errs.Error {
	return errs.E(errs.Invalid, errs.CodeCargoInvalidPublish, "The publish body is not one Quader reads: "+fmt.Sprintf(format, a...)+".")
}
