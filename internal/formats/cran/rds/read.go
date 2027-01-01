package rds

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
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
	// Files and TextBytes bound what ReadArchive keeps: the archived files, and the bytes of their paths and their packages' names
	// (Q-CRAN-121).
	Files     int
	TextBytes int64
}

// DefaultLimits are R-CRAN-018's bounds: 256 MiB inflated, 12,000,000 nodes, a depth of 16 (Q-CRAN-42), and of an archive 1,000,000
// files and 64 MiB of paths and names (Q-CRAN-121). CRAN's archive.rds is 38 MB inflated and makes about 1.9 million nodes at a depth of 4;
// it lists 185,695 files with 5.6 MB of paths and names (H-4425), so a million files in packages as large make about ten million nodes (Q-CRAN-45670). The nodes
// bound the work of a read; what it holds is charged as it is built.
func DefaultLimits() Limits {
	return Limits{Bytes: 256 << 20, Nodes: 12_000_000, Depth: 16, Files: 1_000_000, TextBytes: 64 << 20}
}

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
	if l.Files > 0 {
		d.Files = l.Files
	}
	if l.TextBytes > 0 {
		d.TextBytes = l.TextBytes
	}
	return d
}

// The causes under a TooLarge error of the reader, one per bound.
var (
	ErrBytes = errors.New("rds: the stream is past its byte bound")
	ErrNodes = errors.New("rds: the stream is past its node bound")
	ErrDepth = errors.New("rds: the stream is past its depth bound")
	ErrFiles = errors.New("rds: the archive is past its bound of files")
	ErrText  = errors.New("rds: the archive is past its bound of paths and names")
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
// (errs.WithBound); any other malformed stream is errs.Unprocessable. Bytes after the value are refused. Read builds the whole value and
// charges nobody for it: what an upstream sends is read by [ReadArchive]. The decoder of a bzip2 or an xz stream charges what it holds to the work
// memory of ctx by itself.
func Read(ctx context.Context, r io.Reader, lim Limits) (*Value, error) {
	return document(ctx, r, lim, nil, func(d *decoder) (*Value, error) { return d.item(1, false) })
}

// document reads the one value of the stream r with value.
func document[T any](ctx context.Context, r io.Reader, lim Limits, charge func(n int64) error, value func(d *decoder) (T, error)) (T, error) {
	var none T
	lim = lim.effective()
	src, err := decompress(ctx, r, lim.Bytes)
	if err != nil {
		return none, err
	}
	defer untrusted.CloseDecoder(src)
	d := &decoder{r: bufio.NewReader(untrusted.Limit(src, lim.Bytes)), lim: lim, charge: charge}
	if err := d.header(); err != nil {
		return none, d.wrap(err)
	}
	v, err := value(d)
	if err == nil {
		err = d.end()
	}
	if err != nil {
		return none, d.wrap(err)
	}
	return v, nil
}

// decompress picks the decompressor by the stream's first bytes, as R's gzfile does.
func decompress(ctx context.Context, r io.Reader, max int64) (io.Reader, error) {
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
		return untrusted.NewBzip2Reader(ctx, br, max)
	case bytes.HasPrefix(magic, []byte{0xfd, '7', 'z', 'X', 'Z', 0}):
		return untrusted.NewXZReaderMax(ctx, br, max)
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
	small  [256]byte

	// What the reader holds, charged as it grows: kept until the read ends, and building, the value it reads now, which drop gives up.
	// paid is the most the two were together, and what charge was told.
	charge               func(n int64) error
	kept, building, paid int64
	files                int   // files kept
	text                 int64 // bytes of paths and names kept
}

// What the reader's values take beside their text and numbers, by their Go types' sizes: a Value, an element of a character vector, of a
// list, an attribute with its name in a set and the slack of a growing slice, a text's rounding up, an archived file, a package with its list of files.
const (
	valueBytes   = 144
	stringBytes  = 24
	elemBytes    = 8
	attrBytes    = 96
	textSlack    = 16
	fileBytes    = 56
	packageBytes = 96
)

// build says that the reader is about to hold n bytes more of the value it reads now, keep that it is about to hold n bytes more until
// the read ends. Either returns the refusal of the caller's charge.
func (d *decoder) build(n int64) error { d.building += n; return d.pay() }

func (d *decoder) keep(n int64) error { d.kept += n; return d.pay() }

// drop gives up the value read: the next one takes its room.
func (d *decoder) drop() { d.building = 0 }

func (d *decoder) pay() error {
	more := d.kept + d.building - d.paid
	if d.charge == nil || more <= 0 {
		return nil
	}
	d.paid += more
	return d.charge(more)
}

func (d *decoder) wrap(err error) error {
	var e *errs.Error
	if errors.As(err, &e) {
		if _, over := errs.BoundIs(err, errs.BoundReadBytes); over {
			// The inflated stream's reader stopped one byte past Limits.Bytes: the same bound as a declared count past it. A
			// decompressor's window past its bound is no count of the stream and stays as it is.
			return tooLarge(e.Detail, ErrBytes, errs.WithBound(errs.BoundRDSInflatedBytes, d.lim.Bytes, d.lim.Bytes+1))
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

// end refuses bytes after the value.
func (d *decoder) end() error {
	if _, err := d.r.ReadByte(); err == nil {
		return refused("bytes follow the value")
	} else if !errors.Is(err, io.EOF) {
		return err
	}
	return nil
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

// fits checks that n elements of size bytes each fit the byte bound before anything is allocated for them.
func (d *decoder) fits(n, size int64) error {
	if n < 0 || size > 0 && n > (d.lim.Bytes-d.used)/size {
		want := int64(math.MaxInt64) // a negative count or one whose bytes overflow: past every bound
		if n >= 0 && (size <= 0 || n <= (math.MaxInt64-d.used)/size) {
			want = d.used + n*size
		}
		return tooLarge(fmt.Sprintf("an RDS vector of %d elements is past the bound of %d bytes", n, d.lim.Bytes), ErrBytes,
			errs.WithBound(errs.BoundRDSInflatedBytes, d.lim.Bytes, want))
	}
	return nil
}

// bytes reads n bytes, which hold until the next call.
func (d *decoder) bytes(n int64) ([]byte, error) {
	if err := d.fits(n, 1); err != nil {
		return nil, err
	}
	b := d.small[:min(n, int64(len(d.small)))]
	if n > int64(len(b)) {
		if err := d.build(n); err != nil {
			return nil, err
		}
		b = make([]byte, n)
	}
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
			errs.WithBound(errs.BoundRDSItems, int64(d.lim.Nodes), want))
	}
	d.nodes += int(n)
	return nil
}

// nests checks a depth against its bound.
func (d *decoder) nests(depth int) error {
	if depth <= d.lim.Depth {
		return nil
	}
	return tooLarge(fmt.Sprintf("the RDS stream nests deeper than %d", d.lim.Depth), ErrDepth,
		errs.WithBound(errs.BoundRDSLevels, int64(d.lim.Depth), int64(depth)))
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
	if err := d.nests(depth); err != nil {
		return nil, err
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
		return &Value{Type: Null}, d.build(valueBytes)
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
	if err := d.keep(valueBytes + elemBytes + int64(len(name.Text)) + textSlack); err != nil { // the reference table holds it to the end
		return nil, err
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
	if err := d.fits(n, 4); err != nil {
		return nil, err
	}
	if err := d.build(valueBytes + 4*n); err != nil {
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
	if err := d.fits(n, 8); err != nil {
		return nil, err
	}
	if err := d.build(valueBytes + 8*n); err != nil {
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
	if err := d.fits(n, 8); err != nil { // each element is at least its flags and its length
		return nil, err
	}
	if err := d.node(n); err != nil {
		return nil, err
	}
	if err := d.build(valueBytes + stringBytes*n); err != nil {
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
	if err := d.fits(n, 4); err != nil { // each element is at least its flags
		return nil, err
	}
	if err := d.node(n); err != nil {
		return nil, err
	}
	if err := d.build(valueBytes + elemBytes*n); err != nil {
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
	if err := d.build(textBytes(b, levels) + textSlack); err != nil {
		return String{}, err
	}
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

// textBytes is the most a text of the bytes b takes once it is read: a byte outside ASCII is two in UTF-8 when b is latin1.
func textBytes(b []byte, levels int32) int64 {
	if levels&(maskUTF8|maskASCII) != 0 {
		return int64(len(b))
	}
	return int64(utf8Len(b))
}

func utf8Len(b []byte) int {
	n := len(b)
	for _, c := range b {
		if c >= utf8.RuneSelf {
			n++
		}
	}
	return n
}

func latin1(b []byte) string {
	var s strings.Builder
	s.Grow(utf8Len(b))
	for _, c := range b {
		s.WriteRune(rune(c))
	}
	return s.String()
}

// attrs reads an attribute pair list: cells with a symbol as tag, ended by NULL. A name given twice is refused.
func (d *decoder) attrs(depth int) ([]Attr, error) {
	var out []Attr
	seen := map[string]bool{}
	for {
		flags, err := d.int()
		if err != nil {
			return nil, err
		}
		switch {
		case flags&0xff == sxpNil:
			return out, nil
		case flags&0xff != sxpPair:
			return nil, refused("attributes are not a pair list")
		case flags&flagTag == 0, flags&flagAttr != 0:
			return nil, refused("an attribute has no name or attributes of its own")
		}
		if err := cmp.Or(d.node(1), d.build(attrBytes)); err != nil {
			return nil, err
		}
		tag, err := d.item(depth, false)
		if err != nil {
			return nil, err
		}
		if tag.Type != Symbol {
			return nil, refused("an attribute's name is not a symbol")
		}
		if seen[tag.Name] { // a set, not a look over out: a crafted value names a million attributes
			return nil, refused("the attribute %q is given twice", tag.Name)
		}
		seen[tag.Name] = true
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
	class, t, err := d.altrepOf(depth + 1)
	if err != nil {
		return nil, err
	}
	return d.altrepValue(class, t, depth+1)
}

// altrepOf reads the class of an ALTREP object and the type it stands for; a class the reader does not expand is refused.
func (d *decoder) altrepOf(depth int) (string, Type, error) {
	class, pkg, typ, err := d.altrepInfo(depth)
	if err != nil {
		return "", 0, err
	}
	t, ok := altrepClass(class)
	if !ok || pkg != "base" || typ != int32(t) {
		return "", 0, refusedType(sxpAltrep, pkg+"::"+class)
	}
	return class, t, nil
}

// altrepValue reads the state and the attributes of an ALTREP object of the class.
func (d *decoder) altrepValue(class string, t Type, depth int) (v *Value, err error) {
	if strings.HasPrefix(class, "compact_") {
		v, err = d.compact(t, depth)
	} else {
		v, err = d.wrapped(t, depth)
	}
	if err != nil {
		return nil, err
	}
	v.Attrs, err = d.attrs(depth)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// compact expands a compact sequence: its state is the double vector of its length, its first value and its step, 1 or -1.
// The expansion is held to the byte bound and charged before it is allocated.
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
		if err := d.fits(int64(n), 8); err != nil {
			return nil, err
		}
		if err := d.build(valueBytes + 8*int64(n)); err != nil {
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
	if err := d.fits(int64(n), 4); err != nil {
		return nil, err
	}
	if err := d.build(valueBytes + 4*int64(n)); err != nil {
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

// wrapper reads the pair cell a wrapper's state is.
func (d *decoder) wrapper() error {
	flags, err := d.int()
	if err != nil {
		return err
	}
	if flags&0xff != sxpPair || flags&(flagTag|flagAttr) != 0 {
		return refused("a wrapper's state is not a pair cell")
	}
	return d.node(1)
}

func notWrapped() error { return refused("a wrapper's state does not hold a vector of its type") }

// wrapped reads a wrapper's state, a pair cell of the wrapped vector and its metadata, and gives the wrapped vector.
func (d *decoder) wrapped(t Type, depth int) (*Value, error) {
	if err := d.wrapper(); err != nil {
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
		return nil, notWrapped()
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

// tooLarge is the refusal of one of the reader's bounds, marked with it (errs.WithBound): a bound of Quader's own, which a download
// names as Quader's refusal and does not retry (remote-curation.md R-CUR-034).
func tooLarge(detail string, cause error, bound errs.Option) error {
	return errs.E(errs.TooLarge, errs.CodeTooLarge, detail, errs.WithCause(cause), bound)
}
