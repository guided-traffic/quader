package rds

import (
	"bufio"
	"bytes"
	"compress/bzip2"
	"compress/gzip"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Limits are the bounds of one read (R-CRAN-018). A zero field takes its default.
type Limits struct {
	// Bytes bounds the inflated stream, and with it what a compact sequence expands to.
	Bytes int64
	// Nodes bounds the objects the stream makes: every vector, list and NULL, every element of a character vector or a
	// list, every attribute and every symbol (Q-CRAN-42). A reference to a symbol read before makes nothing new.
	Nodes int
	// Depth bounds the nesting: a list's element, an attribute's value and an expanded sequence's parts lie one level below.
	Depth int
}

// DefaultLimits are R-CRAN-018's bounds: 256 MiB inflated, 3,000,000 nodes, a depth of 16 (Q-CRAN-42). CRAN's archive.rds
// is 38 MB inflated and makes about 1.9 million nodes at a depth of 4 (H-4425).
func DefaultLimits() Limits { return Limits{Bytes: 256 << 20, Nodes: 3_000_000, Depth: 16} }

func (l Limits) effective() Limits {
	d := DefaultLimits()
	if l.Bytes > 0 {
		d.Bytes = l.Bytes
	}
	if l.Nodes > 0 {
		d.Nodes = l.Nodes
	}
	if l.Depth > 0 {
		d.Depth = l.Depth
	}
	return d
}

// The causes under a TooLarge error of the reader, one per bound.
var (
	ErrBytes = errors.New("rds: the stream is past its byte bound")
	ErrNodes = errors.New("rds: the stream is past its node bound")
	ErrDepth = errors.New("rds: the stream is past its depth bound")
)

// A TypeError is the cause under the refusal of a stream that holds a type the reader does not take: SEXPTYPE's number,
// and for an ALTREP object the class's name. A closure is 3, an environment 4, a promise 5.
type TypeError struct {
	Type  int
	Class string
}

func (e *TypeError) Error() string {
	if e.Class != "" {
		return fmt.Sprintf("rds: the ALTREP class %q is not read", e.Class)
	}
	return fmt.Sprintf("rds: the type %d (%s) is not read", e.Type, sexpName(e.Type))
}

func sexpName(t int) string {
	names := map[int]string{
		2: "pairlist", 3: "closure", 4: "environment", 5: "promise", 6: "language", 7: "special", 8: "builtin", 9: "char",
		15: "complex", 17: "...", 20: "expression", 21: "bytecode", 22: "externalptr", 23: "weakref", 24: "raw", 25: "S4",
		238: "ALTREP", 239: "attributed pairlist", 240: "attributed language", 241: "base environment",
		242: "empty environment", 244: "bytecode reference", 245: "generic reference", 246: "class reference",
		247: "persistent", 248: "package", 249: "namespace", 250: "base namespace", 251: "missing argument",
		252: "unbound value", 253: "global environment",
	}
	if n, ok := names[t]; ok {
		return n
	}
	return "unknown"
}

// Read reads one value from r, an RDS stream of version 2 or 3 in XDR, gzip, bzip2, xz or not compressed, within lim
// (R-CRAN-018). A type the reader does not take is refused as errs.Unprocessable with a [*TypeError] as its cause; a bound
// crossed is errs.TooLarge with [ErrBytes], [ErrNodes] or [ErrDepth] as its cause, marked with the bound, its limit and the count
// (errs.WithBound); any other malformed stream is errs.Unprocessable. Bytes after the value are refused.
func Read(r io.Reader, lim Limits) (*Value, error) {
	lim = lim.effective()
	src, err := decompress(r, lim.Bytes)
	if err != nil {
		return nil, err
	}
	d := &decoder{r: bufio.NewReader(untrusted.Limit(src, lim.Bytes)), lim: lim}
	v, err := d.read()
	if err != nil {
		return nil, d.wrap(err)
	}
	return v, nil
}

// decompress picks the decompressor by the stream's first bytes, as R's gzfile does.
func decompress(r io.Reader, max int64) (io.Reader, error) {
	br := bufio.NewReader(r)
	magic, _ := br.Peek(6) // a shorter stream is read as it is and fails at its header
	switch {
	case bytes.HasPrefix(magic, []byte{0x1f, 0x8b}):
		zr, err := gzip.NewReader(br)
		if err != nil {
			return nil, untrusted.Refused("The content is not a valid gzip stream.", errs.WithCause(err))
		}
		return zr, nil
	case bytes.HasPrefix(magic, []byte("BZh")):
		return bzip2.NewReader(br), nil
	case bytes.HasPrefix(magic, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		return untrusted.NewXZReaderMax(br, max)
	}
	return br, nil
}

type decoder struct {
	r      *bufio.Reader
	lim    Limits
	used   int64 // bytes read and bytes charged for expanded sequences
	nodes  int
	refs   []*Value // the reference table: in a stream of accepted types, symbols alone
	native string   // the native encoding the header names
}

func (d *decoder) wrap(err error) error {
	var e *errs.Error
	if errors.As(err, &e) {
		if _, marked := errs.BoundOf(err); e.Kind == errs.TooLarge && !marked && errors.Unwrap(e) == nil {
			// The inflated stream's reader stopped one byte past Limits.Bytes: the same bound as a declared count past it. A
			// decompressor's window past its bound (untrusted.ErrWindow, its cause) is no count of the stream and stays as it is.
			return tooLarge(e.Detail, ErrBytes, errs.WithBound(boundBytes, d.lim.Bytes, d.lim.Bytes+1))
		}
		return err
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return untrusted.Refused("The RDS stream ends before its value does.", errs.WithCause(err))
	}
	return untrusted.Refused("The RDS stream could not be read.", errs.WithCause(err))
}

func refused(format string, a ...any) error {
	return untrusted.Refused("The RDS stream is refused: " + fmt.Sprintf(format, a...) + ".")
}

func refusedType(t int, class string) error {
	te := &TypeError{Type: t, Class: class}
	return untrusted.Refused("The RDS stream holds what Quader does not read: "+strings.TrimPrefix(te.Error(), "rds: ")+".",
		errs.WithCause(te))
}

func (d *decoder) read() (*Value, error) {
	if err := d.header(); err != nil {
		return nil, err
	}
	v, err := d.item(1, false)
	if err != nil {
		return nil, err
	}
	if _, err := d.r.ReadByte(); err == nil {
		return nil, refused("bytes follow the value")
	} else if !errors.Is(err, io.EOF) {
		return nil, err
	}
	return v, nil
}

func (d *decoder) header() error {
	var f [2]byte
	if _, err := io.ReadFull(d.r, f[:]); err != nil {
		return err
	}
	d.used += 2
	if f != [2]byte{'X', '\n'} {
		return refused("it is not in R's XDR format")
	}
	version, err := d.int()
	if err != nil {
		return err
	}
	if _, err := d.int(); err != nil { // the writer's version
		return err
	}
	if _, err := d.int(); err != nil { // the least version that reads it
		return err
	}
	switch version {
	case 2:
		return nil
	case 3:
		n, err := d.int()
		if err != nil {
			return err
		}
		if n < 0 || n > 63 { // R_CODESET_MAX
			return refused("the encoding's name is %d bytes long", n)
		}
		name, err := d.bytes(int64(n))
		if err != nil {
			return err
		}
		d.native = string(name)
		return nil
	}
	return refused("its version %d is neither 2 nor 3", version)
}

func (d *decoder) int() (int32, error) {
	var b [4]byte
	if _, err := io.ReadFull(d.r, b[:]); err != nil {
		return 0, err
	}
	d.used += 4
	return int32(binary.BigEndian.Uint32(b[:])), nil //nolint:gosec // G115: XDR's int is two's complement
}

// charge checks that n elements of size bytes each fit the byte bound before anything is allocated for them.
func (d *decoder) charge(n, size int64) error {
	if n < 0 || size > 0 && n > (d.lim.Bytes-d.used)/size {
		want := int64(math.MaxInt64) // a negative count or one whose bytes overflow: past every bound
		if n >= 0 && (size <= 0 || n <= (math.MaxInt64-d.used)/size) {
			want = d.used + n*size
		}
		return tooLarge(fmt.Sprintf("an RDS vector of %d elements is past the bound of %d bytes", n, d.lim.Bytes), ErrBytes,
			errs.WithBound(boundBytes, d.lim.Bytes, want))
	}
	return nil
}

func (d *decoder) bytes(n int64) ([]byte, error) {
	if err := d.charge(n, 1); err != nil {
		return nil, err
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(d.r, b); err != nil {
		return nil, err
	}
	d.used += n
	return b, nil
}

// node counts n items against the node bound.
func (d *decoder) node(n int64) error {
	if n < 0 || n > int64(d.lim.Nodes-d.nodes) {
		want := int64(math.MaxInt64) // a negative count: past every bound
		if n >= 0 {
			want = int64(d.nodes) + n
		}
		return tooLarge(fmt.Sprintf("the RDS stream holds more than %d items", d.lim.Nodes), ErrNodes,
			errs.WithBound("items of an RDS stream", int64(d.lim.Nodes), want))
	}
	d.nodes += int(n)
	return nil
}

// item reads one item at depth. An element of a vector was counted with its vector (counted).
func (d *decoder) item(depth int, counted bool) (*Value, error) {
	flags, err := d.int()
	if err != nil {
		return nil, err
	}
	return d.itemFlags(flags, depth, counted)
}

func (d *decoder) itemFlags(flags int32, depth int, counted bool) (*Value, error) {
	if depth > d.lim.Depth {
		return nil, tooLarge(fmt.Sprintf("the RDS stream nests deeper than %d", d.lim.Depth), ErrDepth,
			errs.WithBound("levels of an RDS stream", int64(d.lim.Depth), int64(depth)))
	}
	t := int(flags & 0xff)
	if t == sxpRef { // a reference is the symbol read before: nothing new is built
		return d.ref(flags)
	}
	if !counted {
		if err := d.node(1); err != nil {
			return nil, err
		}
	}
	switch t {
	case sxpNil:
		return &Value{Type: Null}, nil
	case int(Symbol):
		return d.symbol()
	case int(Logical), int(Integer), int(Double), int(Character), int(List):
		if flags>>levelShift&maskS4 != 0 {
			return nil, refusedType(25, "")
		}
		v, err := d.vector(Type(t), depth)
		if err != nil {
			return nil, err
		}
		return d.withAttrs(v, flags, depth)
	case sxpAltrep:
		return d.altrep(depth)
	}
	return nil, refusedType(t, "")
}

func (d *decoder) withAttrs(v *Value, flags int32, depth int) (*Value, error) {
	if flags&flagAttr == 0 {
		return v, nil
	}
	attrs, err := d.attrs(depth + 1)
	if err != nil {
		return nil, err
	}
	v.Attrs = attrs
	return v, nil
}

func (d *decoder) ref(flags int32) (*Value, error) {
	i := flags >> 8
	if i == 0 {
		var err error
		if i, err = d.int(); err != nil {
			return nil, err
		}
	}
	if i < 1 || int(i) > len(d.refs) {
		return nil, refused("the reference %d names no item read before", i)
	}
	return d.refs[i-1], nil
}

func (d *decoder) symbol() (*Value, error) {
	flags, err := d.int()
	if err != nil {
		return nil, err
	}
	if flags&0xff != sxpChar {
		return nil, refused("a symbol's name is not a string")
	}
	name, err := d.char(flags)
	if err != nil {
		return nil, err
	}
	if name.NA {
		return nil, refused("a symbol's name is NA")
	}
	v := &Value{Type: Symbol, Name: name.Text}
	d.refs = append(d.refs, v)
	return v, nil
}

// length reads a vector's length, a long vector's in its two parts.
func (d *decoder) length() (int64, error) {
	n, err := d.int()
	if err != nil {
		return 0, err
	}
	if n >= 0 {
		return int64(n), nil
	}
	if n != -1 {
		return 0, refused("a vector's length is %d", n)
	}
	hi, err := d.int()
	if err != nil {
		return 0, err
	}
	lo, err := d.int()
	if err != nil {
		return 0, err
	}
	return int64(uint32(hi))<<32 | int64(uint32(lo)), nil //nolint:gosec // G115: the two halves of R's long length
}

func (d *decoder) vector(t Type, depth int) (*Value, error) {
	n, err := d.length()
	if err != nil {
		return nil, err
	}
	switch t {
	case Logical, Integer:
		return d.ints(t, n)
	case Double:
		return d.doubles(n)
	case Character:
		return d.strings(n)
	}
	return d.list(n, depth)
}

func (d *decoder) ints(t Type, n int64) (*Value, error) {
	if err := d.charge(n, 4); err != nil {
		return nil, err
	}
	v := &Value{Type: t, Ints: make([]int32, n)}
	for i := range v.Ints {
		x, err := d.int()
		if err != nil {
			return nil, err
		}
		v.Ints[i] = x
	}
	return v, nil
}

func (d *decoder) doubles(n int64) (*Value, error) {
	if err := d.charge(n, 8); err != nil {
		return nil, err
	}
	v := &Value{Type: Double, Doubles: make([]float64, n)}
	var b [8]byte
	for i := range v.Doubles {
		if _, err := io.ReadFull(d.r, b[:]); err != nil {
			return nil, err
		}
		d.used += 8
		v.Doubles[i] = math.Float64frombits(binary.BigEndian.Uint64(b[:]))
	}
	return v, nil
}

func (d *decoder) strings(n int64) (*Value, error) {
	if err := d.charge(n, 8); err != nil { // each element is at least its flags and its length
		return nil, err
	}
	if err := d.node(n); err != nil {
		return nil, err
	}
	v := &Value{Type: Character, Strings: make([]String, n)}
	for i := range v.Strings {
		flags, err := d.int()
		if err != nil {
			return nil, err
		}
		if flags&0xff != sxpChar {
			return nil, refused("an element of a character vector is not a string")
		}
		if v.Strings[i], err = d.char(flags); err != nil {
			return nil, err
		}
	}
	return v, nil
}

func (d *decoder) list(n int64, depth int) (*Value, error) {
	if err := d.charge(n, 4); err != nil { // each element is at least its flags
		return nil, err
	}
	if err := d.node(n); err != nil {
		return nil, err
	}
	v := &Value{Type: List, Elems: make([]*Value, n)}
	for i := range v.Elems {
		el, err := d.item(depth+1, true)
		if err != nil {
			return nil, err
		}
		v.Elems[i] = el
	}
	return v, nil
}

// char reads a CHARSXP after its flags: the text in UTF-8 by the encoding its flags or the header name, or NA.
func (d *decoder) char(flags int32) (String, error) {
	n, err := d.int()
	if err != nil {
		return String{}, err
	}
	if n == -1 {
		return NA, nil
	}
	if n < 0 {
		return String{}, refused("a string's length is %d", n)
	}
	b, err := d.bytes(int64(n))
	if err != nil {
		return String{}, err
	}
	levels := flags >> levelShift
	switch {
	case levels&maskUTF8 != 0, levels&maskASCII != 0:
		return utf8Text(b)
	case levels&maskLatin1 != 0:
		return Str(latin1(b)), nil
	case levels&maskBytes != 0:
		return String{}, refused("a string is marked as bytes")
	case isLatin1(d.native):
		return Str(latin1(b)), nil
	}
	return utf8Text(b) // UTF-8 named, or a version 2 stream that names none: only valid UTF-8 is read
}

func utf8Text(b []byte) (String, error) {
	if !utf8.Valid(b) {
		return String{}, refused("a string is not valid in its encoding")
	}
	return Str(string(b)), nil
}

func isLatin1(enc string) bool {
	switch strings.ToUpper(enc) {
	case "ISO-8859-1", "ISO8859-1", "ISO_8859-1", "LATIN1":
		return true
	}
	return false
}

func latin1(b []byte) string {
	r := make([]rune, len(b))
	for i, c := range b {
		r[i] = rune(c)
	}
	return string(r)
}

// attrs reads an attribute pair list: cells with a symbol as tag, ended by NULL. A name given twice is refused.
func (d *decoder) attrs(depth int) ([]Attr, error) {
	flags, err := d.int()
	if err != nil {
		return nil, err
	}
	return d.attrsFrom(flags, depth)
}

// attrsFrom is [decoder.attrs] after the first cell's flags.
func (d *decoder) attrsFrom(flags int32, depth int) ([]Attr, error) {
	var out []Attr
	for first := true; ; first = false {
		if !first {
			var err error
			if flags, err = d.int(); err != nil {
				return nil, err
			}
		}
		switch {
		case flags&0xff == sxpNil:
			return out, nil
		case flags&0xff != sxpPair:
			return nil, refused("attributes are not a pair list")
		case flags&flagTag == 0, flags&flagAttr != 0:
			return nil, refused("an attribute has no name or attributes of its own")
		}
		if err := d.node(1); err != nil {
			return nil, err
		}
		tag, err := d.item(depth, false)
		if err != nil {
			return nil, err
		}
		if tag.Type != Symbol {
			return nil, refused("an attribute's name is not a symbol")
		}
		for _, a := range out {
			if a.Name == tag.Name {
				return nil, refused("the attribute %q is given twice", tag.Name)
			}
		}
		val, err := d.item(depth, false)
		if err != nil {
			return nil, err
		}
		out = append(out, Attr{Name: tag.Name, Value: val})
	}
}

// altrepClass is the type of the value an ALTREP class the reader expands makes, by the class's name (altclasses.c); false for
// every other class.
func altrepClass(name string) (Type, bool) {
	switch name {
	case "compact_intseq", "wrap_integer":
		return Integer, true
	case "compact_realseq", "wrap_real":
		return Double, true
	case "wrap_logical":
		return Logical, true
	case "wrap_string":
		return Character, true
	case "wrap_list":
		return List, true
	}
	return 0, false
}

// altrep reads an ALTREP object: its class (a pair list of the class's symbol, the package's symbol and the type), its
// state and its attributes. Only base's compact sequences and wrappers are read, expanded into the vector they stand for.
func (d *decoder) altrep(depth int) (*Value, error) {
	class, pkg, typ, err := d.altrepInfo(depth + 1)
	if err != nil {
		return nil, err
	}
	t, ok := altrepClass(class)
	if !ok || pkg != "base" || typ != int32(t) {
		return nil, refusedType(sxpAltrep, pkg+"::"+class)
	}
	var v *Value
	if strings.HasPrefix(class, "compact_") {
		v, err = d.compact(t, depth+1)
	} else {
		v, err = d.wrapped(t, depth+1)
	}
	if err != nil {
		return nil, err
	}
	flags, err := d.int()
	if err != nil {
		return nil, err
	}
	if v.Attrs, err = d.attrsFrom(flags, depth+1); err != nil {
		return nil, err
	}
	return v, nil
}

// compact expands a compact sequence: its state is the double vector of its length, its first value and its step, 1 or -1.
// The expansion is charged against the byte bound before it is allocated.
func (d *decoder) compact(t Type, depth int) (*Value, error) {
	st, err := d.item(depth, false)
	if err != nil {
		return nil, err
	}
	if st.Type != Double || len(st.Doubles) != 3 {
		return nil, refused("a compact sequence's state is not three doubles")
	}
	n, first, step := st.Doubles[0], st.Doubles[1], st.Doubles[2]
	if n < 0 || n != math.Trunc(n) || n > math.MaxInt64/8 || step != 1 && step != -1 || math.IsNaN(first) || math.IsInf(first, 0) {
		return nil, refused("a compact sequence's state is out of range")
	}
	if t == Double {
		if err := d.charge(int64(n), 8); err != nil {
			return nil, err
		}
		v := &Value{Type: Double, Doubles: make([]float64, int64(n))}
		for i := range v.Doubles {
			v.Doubles[i] = first + step*float64(i)
		}
		d.used += int64(n) * 8
		return v, nil
	}
	last := first + step*(n-1)
	if n > 0 && (first != math.Trunc(first) || !int32Value(first) || !int32Value(last)) {
		return nil, refused("a compact integer sequence leaves the integers")
	}
	if err := d.charge(int64(n), 4); err != nil {
		return nil, err
	}
	v := &Value{Type: Integer, Ints: make([]int32, int64(n))}
	for i := range v.Ints {
		v.Ints[i] = int32(first) + int32(step)*int32(i) //nolint:gosec // G115: the range was checked above
	}
	d.used += int64(n) * 4
	return v, nil
}

// int32Value reports whether x is an R integer that is not NA.
func int32Value(x float64) bool { return x > math.MinInt32 && x <= math.MaxInt32 }

// wrapped reads a wrapper's state, a pair cell of the wrapped vector and its metadata, and gives the wrapped vector.
func (d *decoder) wrapped(t Type, depth int) (*Value, error) {
	flags, err := d.int()
	if err != nil {
		return nil, err
	}
	if flags&0xff != sxpPair || flags&(flagTag|flagAttr) != 0 {
		return nil, refused("a wrapper's state is not a pair cell")
	}
	if err := d.node(1); err != nil {
		return nil, err
	}
	v, err := d.item(depth, false)
	if err != nil {
		return nil, err
	}
	meta, err := d.item(depth, false)
	if err != nil {
		return nil, err
	}
	if v.Type != t || meta.Type != Integer {
		return nil, refused("a wrapper's state does not hold a vector of its type")
	}
	return &Value{Type: v.Type, Ints: v.Ints, Doubles: v.Doubles, Strings: v.Strings, Elems: v.Elems}, nil
}

// altrepInfo reads the class of an ALTREP object: a pair list of three cells without tags.
func (d *decoder) altrepInfo(depth int) (class, pkg string, typ int32, err error) {
	var cars [3]*Value
	for i := range cars {
		flags, err := d.int()
		if err != nil {
			return "", "", 0, err
		}
		if flags&0xff != sxpPair || flags&(flagTag|flagAttr) != 0 {
			return "", "", 0, refused("an ALTREP object's class is not a pair list of three")
		}
		if err := d.node(1); err != nil {
			return "", "", 0, err
		}
		if cars[i], err = d.item(depth, false); err != nil {
			return "", "", 0, err
		}
	}
	end, err := d.int()
	if err != nil {
		return "", "", 0, err
	}
	if end&0xff != sxpNil || cars[0].Type != Symbol || cars[1].Type != Symbol || cars[2].Type != Integer ||
		len(cars[2].Ints) != 1 {
		return "", "", 0, refused("an ALTREP object's class is not a pair list of three")
	}
	return cars[0].Name, cars[1].Name, cars[2].Ints[0], nil
}

// tooLarge is the error of a bound crossed, as internal/formats/untrusted gives it, with the bound as its cause.
// tooLarge is the refusal of one of the reader's bounds, marked with it (errs.WithBound): a bound of Quader's own, which a download
// names as Quader's refusal and does not retry (remote-curation.md R-CUR-034).
func tooLarge(detail string, cause error, bound errs.Option) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, errs.WithCause(cause), bound)
}

// boundBytes names the byte bound of the inflated stream (Limits.Bytes) in its mark.
const boundBytes = "bytes of an inflated RDS stream"

// DecodeArchive gives the archive a value read from an upstream's Meta/archive.rds holds (R-CRAN-018): a list named by package
// whose elements are data frames with the files' paths as row names and at least the column mtime. The columns size, mode,
// ctime and atime are taken where present (ctime and atime default to mtime, mode to 0o644); every other column (CRAN's uid,
// gid, uname and grname) is left. A value of another shape is refused. The paths are given as written: whether a path is
// <pkg>/<pkg>_<ver>.tar.gz is the caller's to check.
func DecodeArchive(v *Value) (Archive, error) {
	if v.Type != List {
		return nil, refused("the archive is not a list")
	}
	names, err := nameVector(v.Attr("names"), len(v.Elems))
	if err != nil {
		return nil, err
	}
	out := make(Archive, len(v.Elems))
	for i, el := range v.Elems {
		files, err := decodeFrame(el)
		if err != nil {
			return nil, untrusted.Refused(fmt.Sprintf("The RDS archive's entry of %q is not a data frame of archived files.", names[i]), errs.WithCause(err))
		}
		out[i] = ArchivedPackage{Name: names[i], Files: files}
	}
	return out, nil
}

// nameVector is a character vector of n names, none NA; an empty list may have none.
func nameVector(v *Value, n int) ([]string, error) {
	if v == nil && n == 0 {
		return nil, nil
	}
	if v == nil || v.Type != Character || len(v.Strings) != n {
		return nil, refused("the names are not a character vector of %d", n)
	}
	out := make([]string, n)
	for i, s := range v.Strings {
		if s.NA {
			return nil, refused("a name is NA")
		}
		out[i] = s.Text
	}
	return out, nil
}

func decodeFrame(v *Value) ([]ArchivedFile, error) {
	if v.Type != List || !v.Inherits("data.frame") {
		return nil, refused("it is not a data frame")
	}
	rows := v.Attr("row.names")
	if rows == nil || rows.Type != Character {
		return nil, refused("its row names are not the files' paths")
	}
	paths, err := nameVector(rows, len(rows.Strings))
	if err != nil {
		return nil, err
	}
	cols, err := nameVector(v.Attr("names"), len(v.Elems))
	if err != nil {
		return nil, err
	}
	files := make([]ArchivedFile, len(paths))
	for i, p := range paths {
		files[i] = ArchivedFile{Path: p, Mode: 0o644}
	}
	seen := map[string]bool{}
	for i, c := range cols {
		if err := setColumn(files, c, v.Elems[i]); err != nil {
			return nil, err
		}
		seen[c] = true
	}
	if !seen["mtime"] {
		return nil, refused("it has no column mtime")
	}
	for i := range files {
		if !seen["ctime"] {
			files[i].CTime = files[i].MTime
		}
		if !seen["atime"] {
			files[i].ATime = files[i].MTime
		}
	}
	return files, nil
}

// setColumn takes one column of an archive's data frame into files; a column Quader does not write is left.
func setColumn(files []ArchivedFile, name string, col *Value) error {
	var set func(f *ArchivedFile, x float64)
	switch name {
	case "size":
		set = func(f *ArchivedFile, x float64) { f.Size = x }
	case "mtime":
		set = func(f *ArchivedFile, x float64) { f.MTime = x }
	case "ctime":
		set = func(f *ArchivedFile, x float64) { f.CTime = x }
	case "atime":
		set = func(f *ArchivedFile, x float64) { f.ATime = x }
	case "mode":
		if col.Type != Integer || len(col.Ints) != len(files) {
			return refused("its column mode is not an integer per file")
		}
		for i, m := range col.Ints {
			files[i].Mode = m
		}
		return nil
	default:
		return nil
	}
	if col.Type != Double || len(col.Doubles) != len(files) {
		return refused("its column %s is not a double per file", name)
	}
	for i, x := range col.Doubles {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return refused("its column %s holds a value that is not finite", name)
		}
		set(&files[i], x)
	}
	return nil
}
