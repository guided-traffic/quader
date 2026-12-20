package rds

import (
	"bytes"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"unicode/utf8"
)

// The header the writer writes: version 3 in XDR, written by R 4.6.2, readable by R 3.5.0, in the native encoding UTF-8
// (Q-CRAN-42). R 4.6.2's saveRDS writes these bytes in a UTF-8 locale, so Quader's streams equal R's byte for byte.
const (
	writerVersion    = 4<<16 | 6<<8 | 2 // R_Version(4, 6, 2)
	minReaderVersion = 3<<16 | 5<<8     // R_Version(3, 5, 0)
	nativeEncoding   = "UTF-8"
)

// The flag bits and the special items of serialize.c.
const (
	flagObject = 1 << 8
	flagAttr   = 1 << 9
	flagTag    = 1 << 10
	levelShift = 12

	sxpChar   = 9
	sxpPair   = 2
	sxpRef    = 255
	sxpNil    = 254
	sxpAltrep = 238

	maskBytes  = 1 << 1
	maskLatin1 = 1 << 2
	maskUTF8   = 1 << 3
	maskS4     = 1 << 4
	maskASCII  = 1 << 6
)

// Encode writes v to w as an RDS stream of version 3 in XDR, uncompressed: the bytes R 4.6.2's
// saveRDS(v, version = 3, compress = FALSE) writes in a UTF-8 locale. A string that is not valid UTF-8, a vector longer than
// R's short vectors and a value no type of [Type] describes are refused with an error and nothing is written.
func Encode(w io.Writer, v *Value) error {
	e := encoder{syms: map[string]int32{}}
	e.buf.WriteString("X\n")
	e.int(3)
	e.int(writerVersion)
	e.int(minReaderVersion)
	e.int(int32(len(nativeEncoding)))
	e.buf.WriteString(nativeEncoding)
	if err := e.item(v); err != nil {
		return err
	}
	_, err := w.Write(e.buf.Bytes())
	return err
}

// Write writes v to w as [Encode] does, gzip-compressed: what Quader serves as PACKAGES.rds and Meta/archive.rds, and what
// R's readRDS reads from a file and from a url() connection (R-CRAN-005, R-CRAN-009).
func Write(w io.Writer, v *Value) error {
	var plain bytes.Buffer
	if err := Encode(&plain, v); err != nil {
		return err
	}
	zw := gzip.NewWriter(w)
	if _, err := zw.Write(plain.Bytes()); err != nil {
		return err
	}
	return zw.Close()
}

type encoder struct {
	buf  bytes.Buffer
	syms map[string]int32 // a symbol's reference index, in the order the symbols were first written
}

func (e *encoder) int(i int32) {
	var b [4]byte
	binary.BigEndian.PutUint32(b[:], uint32(i)) //nolint:gosec // G115: the two's complement is XDR's encoding of an int
	e.buf.Write(b[:])
}

func (e *encoder) length(n int) error {
	if n > math.MaxInt32 {
		return fmt.Errorf("rds: a vector of %d elements is longer than the writer writes", n)
	}
	e.int(int32(n)) //nolint:gosec // G115: checked above
	return nil
}

func (e *encoder) item(v *Value) error {
	switch v.Type {
	case Null:
		e.int(sxpNil)
		return nil
	case Symbol:
		return e.symbol(v.Name)
	case Logical, Integer, Double, Character, List:
		return e.vector(v)
	}
	return fmt.Errorf("rds: the writer has no encoding for type %d", v.Type)
}

func (e *encoder) symbol(name string) error {
	if i, ok := e.syms[name]; ok {
		e.int(i<<8 | sxpRef)
		return nil
	}
	e.syms[name] = int32(len(e.syms) + 1) //nolint:gosec // G115: a stream holds far fewer symbols
	e.int(int32(Symbol))
	return e.char(Str(name))
}

func (e *encoder) vector(v *Value) error {
	flags := int32(v.Type)
	if len(v.Attrs) > 0 {
		flags |= flagAttr
		if v.Attr("class") != nil {
			flags |= flagObject
		}
	}
	e.int(flags)
	if err := e.length(v.Len()); err != nil {
		return err
	}
	if err := e.elements(v); err != nil {
		return err
	}
	if len(v.Attrs) == 0 {
		return nil
	}
	return e.attrs(v.Attrs)
}

func (e *encoder) elements(v *Value) error {
	switch v.Type {
	case Logical, Integer:
		for _, i := range v.Ints {
			e.int(i)
		}
	case Double:
		var b [8]byte
		for _, d := range v.Doubles {
			binary.BigEndian.PutUint64(b[:], math.Float64bits(d))
			e.buf.Write(b[:])
		}
	case Character:
		for _, s := range v.Strings {
			if err := e.char(s); err != nil {
				return err
			}
		}
	case List:
		for _, el := range v.Elems {
			if el == nil {
				return errors.New("rds: a list element is nil")
			}
			if err := e.item(el); err != nil {
				return err
			}
		}
	}
	return nil
}

// attrs writes the attribute pair list: one cell with a tag per attribute, ended by NULL.
func (e *encoder) attrs(attrs []Attr) error {
	for _, a := range attrs {
		if a.Value == nil {
			return fmt.Errorf("rds: the attribute %q has no value", a.Name)
		}
		e.int(sxpPair | flagTag)
		if err := e.symbol(a.Name); err != nil {
			return err
		}
		if err := e.item(a.Value); err != nil {
			return err
		}
	}
	e.int(sxpNil)
	return nil
}

// char writes one element of a character vector as R 4.6.2 does in a UTF-8 locale: an ASCII text marked ASCII, any other
// text unmarked in the native encoding the header names, NA with the length -1.
func (e *encoder) char(s String) error {
	if s.NA {
		e.int(sxpChar)
		e.int(-1)
		return nil
	}
	if !utf8.ValidString(s.Text) {
		return fmt.Errorf("rds: the text %q is not valid UTF-8", s.Text)
	}
	if len(s.Text) > math.MaxInt32 {
		return errors.New("rds: a text is longer than R's strings")
	}
	flags := int32(sxpChar)
	if ascii(s.Text) {
		flags |= maskASCII << levelShift
	}
	e.int(flags)
	e.int(int32(len(s.Text))) //nolint:gosec // G115: checked above
	e.buf.WriteString(s.Text)
	return nil
}

func ascii(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// Value is the matrix as R holds it: a character vector in column order with the attributes dim and dimnames, a name vector
// of no names written as NULL, as rownames<- leaves it (R-CRAN-005). A row whose number of cells differs from the columns'
// is refused.
func (m Matrix) Value() (*Value, error) {
	if len(m.Cells) != len(m.Rows) {
		return nil, fmt.Errorf("rds: %d rows of cells for %d row names", len(m.Cells), len(m.Rows))
	}
	nr, nc := len(m.Rows), len(m.Cols)
	if nr > math.MaxInt32 || nc > math.MaxInt32 || nc > 0 && nr > math.MaxInt32/nc {
		return nil, errors.New("rds: the matrix is larger than the writer writes")
	}
	cells := make([]String, nr*nc)
	for r, row := range m.Cells {
		if len(row) != nc {
			return nil, fmt.Errorf("rds: row %q has %d cells for %d columns", m.Rows[r], len(row), nc)
		}
		for c, s := range row {
			cells[c*nr+r] = s
		}
	}
	return &Value{Type: Character, Strings: cells, Attrs: []Attr{
		{Name: "dim", Value: &Value{Type: Integer, Ints: []int32{int32(nr), int32(nc)}}}, //nolint:gosec // G115: checked above
		{Name: "dimnames", Value: &Value{Type: List, Elems: []*Value{names(m.Rows), names(m.Cols)}}},
	}}, nil
}

func names(ns []string) *Value {
	if len(ns) == 0 {
		return &Value{Type: Null}
	}
	return Strs(ns...)
}

// Value is the archive as CRAN's Meta/archive.rds holds it: a list named by package, each element a data frame of
// file.info's columns size, isdir, mode, mtime, ctime and atime with the files' paths as row names, attributes in
// file.info's order (R-CRAN-009, Q-CRAN-9). A package without a file is refused: R's data frame of no rows has no row names
// of this shape.
func (a Archive) Value() (*Value, error) {
	pkgs := make([]string, len(a))
	elems := make([]*Value, len(a))
	for i, p := range a {
		if len(p.Files) == 0 {
			return nil, fmt.Errorf("rds: the archived package %q has no file", p.Name)
		}
		pkgs[i] = p.Name
		elems[i] = p.frame()
	}
	return &Value{Type: List, Elems: elems, Attrs: []Attr{{Name: "names", Value: Strs(pkgs...)}}}, nil
}

func (p ArchivedPackage) frame() *Value {
	n := len(p.Files)
	size := &Value{Type: Double, Doubles: make([]float64, n)}
	isdir := &Value{Type: Logical, Ints: make([]int32, n)}
	mode := &Value{Type: Integer, Ints: make([]int32, n), Attrs: []Attr{{Name: "class", Value: Strs("octmode")}}}
	mtime, ctime, atime := posixct(n), posixct(n), posixct(n)
	paths := make([]string, n)
	for i, f := range p.Files {
		paths[i] = f.Path
		size.Doubles[i] = f.Size
		mode.Ints[i] = f.Mode
		mtime.Doubles[i], ctime.Doubles[i], atime.Doubles[i] = f.MTime, f.CTime, f.ATime
	}
	return &Value{Type: List, Elems: []*Value{size, isdir, mode, mtime, ctime, atime}, Attrs: []Attr{
		{Name: "names", Value: Strs("size", "isdir", "mode", "mtime", "ctime", "atime")},
		{Name: "class", Value: Strs("data.frame")},
		{Name: "row.names", Value: Strs(paths...)},
	}}
}

func posixct(n int) *Value {
	return &Value{Type: Double, Doubles: make([]float64, n), Attrs: []Attr{{Name: "class", Value: Strs("POSIXct", "POSIXt")}}}
}
