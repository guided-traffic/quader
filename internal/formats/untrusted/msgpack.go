package untrusted

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// MsgpackType is the type of a MessagePack value.
type MsgpackType uint8

// The types of MessagePack values.
const (
	MsgpackNil MsgpackType = iota + 1
	MsgpackBool
	MsgpackInt
	MsgpackFloat
	MsgpackString
	MsgpackBin
	MsgpackArray
	MsgpackMap
	MsgpackExt
)

// msgpackHeader is what the first bytes of a value declare: its type, the length of its header, the bytes of its payload and, for an
// array or a map, the number of values that follow it (a map's keys and values).
type msgpackHeader struct {
	typ      MsgpackType
	first    byte
	head     int
	payload  uint64
	children uint64
}

// msgpackHeaderOf reads the header of the value at data[0]. It reads no payload; a header cut short is refused.
func msgpackHeaderOf(data []byte) (msgpackHeader, error) {
	if len(data) == 0 {
		return msgpackHeader{}, msgpackCut()
	}
	b := data[0]
	switch {
	case b <= 0x7f || b >= 0xe0:
		return msgpackHeader{typ: MsgpackInt, head: 1}, nil
	case b <= 0x8f:
		return msgpackHeader{typ: MsgpackMap, head: 1, children: 2 * uint64(b&0x0f)}, nil
	case b <= 0x9f:
		return msgpackHeader{typ: MsgpackArray, head: 1, children: uint64(b & 0x0f)}, nil
	case b <= 0xbf:
		return msgpackHeader{typ: MsgpackString, head: 1, payload: uint64(b & 0x1f)}, nil
	}
	switch b {
	case 0xc0:
		return msgpackHeader{typ: MsgpackNil, head: 1}, nil
	case 0xc2, 0xc3:
		return msgpackHeader{typ: MsgpackBool, head: 1}, nil
	case 0xc4, 0xc5, 0xc6:
		return msgpackSized(data, MsgpackBin, 1<<(b-0xc4), 0)
	case 0xc7, 0xc8, 0xc9:
		return msgpackSized(data, MsgpackExt, 1<<(b-0xc7), 1)
	case 0xca:
		return msgpackHeader{typ: MsgpackFloat, head: 1, payload: 4}, nil
	case 0xcb:
		return msgpackHeader{typ: MsgpackFloat, head: 1, payload: 8}, nil
	case 0xcc, 0xcd, 0xce, 0xcf:
		return msgpackHeader{typ: MsgpackInt, head: 1, payload: 1 << (b - 0xcc)}, nil
	case 0xd0, 0xd1, 0xd2, 0xd3:
		return msgpackHeader{typ: MsgpackInt, head: 1, payload: 1 << (b - 0xd0)}, nil
	case 0xd4, 0xd5, 0xd6, 0xd7, 0xd8:
		return msgpackHeader{typ: MsgpackExt, head: 2, payload: 1 << (b - 0xd4)}, nil
	case 0xd9, 0xda, 0xdb:
		return msgpackSized(data, MsgpackString, 1<<(b-0xd9), 0)
	case 0xdc, 0xdd:
		h, err := msgpackSized(data, MsgpackArray, 2<<(b-0xdc), 0)
		h.children, h.payload = h.payload, 0
		return h, err
	case 0xde, 0xdf:
		h, err := msgpackSized(data, MsgpackMap, 2<<(b-0xde), 0)
		h.children, h.payload = 2*h.payload, 0
		return h, err
	}
	return msgpackHeader{}, Refused("the MessagePack document holds the byte 0xc1, which no value starts with")
}

// msgpackSized reads a header whose length field of n bytes follows the first byte, and extra bytes (an ext's type) after it.
func msgpackSized(data []byte, typ MsgpackType, n, extra int) (msgpackHeader, error) {
	if len(data) < 1+n+extra {
		return msgpackHeader{}, msgpackCut()
	}
	var size uint64
	for _, c := range data[1 : 1+n] {
		size = size<<8 | uint64(c)
	}
	return msgpackHeader{typ: typ, head: 1 + n + extra, payload: size}, nil
}

func msgpackCut() error { return Refused("the MessagePack document ends inside a value") }

// CheckMsgpack walks a MessagePack document once, before anything reads a value of it (R-ARCH-028, formats/conda.md Q-CONDA-29): the
// document is at most the document bound of l (Limits.Bound), holds exactly one value, nests no deeper than l.JSONDepth and holds no
// more than l.JSONMembers values, keys and elements counted alike. Every length a header declares (of a string, a binary, an ext, an
// array or a map) is held to what is left of the document before the walk goes on, so a declared length allocates nothing. A bound
// crossed is TooLarge; a document that is cut short, holds the byte 0xc1 or holds bytes after its value is Refused.
func CheckMsgpack(data []byte, l Limits) error {
	l = effective(l)
	if bound := l.Bound(); int64(len(data)) > bound {
		return TooLarge(fmt.Sprintf("the MessagePack document is larger than %d bytes", bound), errs.WithBound(errs.BoundReadBytes, bound, int64(len(data))))
	}
	off := 0
	values := uint64(0)
	open := []uint64{1} // the values each open container still holds; the root holds one
	for len(open) > 0 {
		top := len(open) - 1
		if open[top] == 0 {
			open = open[:top]
			continue
		}
		open[top]--
		h, err := msgpackHeaderOf(data[off:])
		if err != nil {
			return err
		}
		if h.head > len(data)-off || h.payload > uint64(len(data)-off-h.head) { //nolint:gosec // G115: off+head is at most len(data)
			return msgpackCut()
		}
		off += h.head + int(h.payload) //nolint:gosec // G115: payload is at most what is left of data
		values++
		if h.children > 0 {
			if values+h.children > uint64(l.JSONMembers) { //nolint:gosec // G115: effective() makes the bound positive
				return TooLarge(fmt.Sprintf("the MessagePack document holds more than %d values", l.JSONMembers),
					errs.WithBound(errs.BoundUpstreamDocumentValues, int64(l.JSONMembers), int64(min(values+h.children, math.MaxInt64)))) //nolint:gosec // G115: bounded
			}
			if h.children > uint64(len(data)-off) { //nolint:gosec // G115: off is at most len(data)
				return msgpackCut()
			}
			if len(open) > l.JSONDepth {
				return tooDeep("the MessagePack document is nested deeper than %d levels", l.JSONDepth)
			}
			open = append(open, h.children)
		}
	}
	if off != len(data) {
		return Refused("the MessagePack document holds data after its first value")
	}
	return nil
}

// MsgpackValues is the least l.JSONMembers [CheckMsgpack] takes a MessagePack document of this process within. Its nesting is not looked at.
func MsgpackValues(data []byte) (int, error) {
	need, values := uint64(1), uint64(0)
	for left := uint64(1); left > 0; {
		h, err := msgpackHeaderOf(data)
		if err != nil {
			return 0, err
		}
		if h.head > len(data) || h.payload > uint64(len(data)-h.head) { //nolint:gosec // G115: head is at most len(data)
			return 0, msgpackCut()
		}
		data = data[h.head+int(h.payload):] //nolint:gosec // G115: payload is at most what is left of data
		values++
		left += h.children - 1
		if h.children > 0 {
			need = max(need, values+h.children)
		}
	}
	return int(need), nil //nolint:gosec // G115: a document this process wrote holds as many values as it has bytes at most
}

// MsgpackReader reads the values of a MessagePack document one after the other, as a cursor: a container's header gives its length,
// and the values inside follow it. It is made by [NewMsgpackReader], which checks the whole document first, so that no length it
// reads is larger than what the document holds and no nesting is deeper than its bound.
type MsgpackReader struct {
	data []byte
	off  int
}

// NewMsgpackReader checks data with [CheckMsgpack] and returns a reader at its one value.
func NewMsgpackReader(data []byte, l Limits) (*MsgpackReader, error) {
	if err := CheckMsgpack(data, l); err != nil {
		return nil, err
	}
	return &MsgpackReader{data: data}, nil
}

// DecodeMsgpack reads r to its end, at most the document bound of l, and returns a reader of the document.
func DecodeMsgpack(r io.Reader, l Limits) (*MsgpackReader, error) {
	data, err := ReadAll(r, effective(l).Bound())
	if err != nil {
		return nil, err
	}
	return NewMsgpackReader(data, l)
}

// Done reports whether every value of the document was read.
func (r *MsgpackReader) Done() bool { return r.off == len(r.data) }

// Peek returns the type of the next value without reading it.
func (r *MsgpackReader) Peek() (MsgpackType, error) {
	h, err := msgpackHeaderOf(r.data[r.off:])
	return h.typ, err
}

// next reads the header of the next value, which must be of type want, and returns the header and the value's payload.
func (r *MsgpackReader) next(want MsgpackType) (msgpackHeader, []byte, error) {
	h, err := msgpackHeaderOf(r.data[r.off:])
	if err != nil {
		return h, nil, err
	}
	h.first = r.data[r.off]
	if h.typ != want {
		return h, nil, Refused(fmt.Sprintf("the MessagePack document holds a %s where a %s belongs", h.typ, want))
	}
	start := r.off + h.head
	end := start + int(h.payload) //nolint:gosec // G115: CheckMsgpack held every payload to the document
	r.off = end
	return h, r.data[start:end], nil
}

// ReadMapHeader reads the header of a map and returns its number of entries; its keys and values follow, one after the other.
func (r *MsgpackReader) ReadMapHeader() (int, error) {
	h, _, err := r.next(MsgpackMap)
	return int(h.children / 2), err //nolint:gosec // G115: CheckMsgpack held the count to the document
}

// ReadArrayHeader reads the header of an array and returns its number of elements, which follow it.
func (r *MsgpackReader) ReadArrayHeader() (int, error) {
	h, _, err := r.next(MsgpackArray)
	return int(h.children), err //nolint:gosec // G115: CheckMsgpack held the count to the document
}

// ReadString reads a string. A string that is not valid UTF-8 is Refused.
func (r *MsgpackReader) ReadString() (string, error) {
	_, p, err := r.next(MsgpackString)
	if err != nil {
		return "", err
	}
	if !utf8.Valid(p) {
		return "", Refused("a string of the MessagePack document is not valid UTF-8")
	}
	return string(p), nil
}

// ReadBin reads a binary value and returns a copy of its bytes.
func (r *MsgpackReader) ReadBin() ([]byte, error) {
	_, p, err := r.next(MsgpackBin)
	return bytes.Clone(p), err
}

// ReadInt reads an integer of any of MessagePack's encodings that fits an int64; a larger one is Refused.
func (r *MsgpackReader) ReadInt() (int64, error) {
	h, p, err := r.next(MsgpackInt)
	if err != nil {
		return 0, err
	}
	switch b := h.first; {
	case b <= 0x7f:
		return int64(b), nil
	case b >= 0xe0:
		return int64(int8(b)), nil //nolint:gosec // G115: a negative fixint is the byte's two's complement
	case b >= 0xd0:
		return signedOf(p), nil
	}
	var u uint64
	for _, c := range p {
		u = u<<8 | uint64(c)
	}
	if u > math.MaxInt64 {
		return 0, Refused("an integer of the MessagePack document is larger than a signed 64-bit integer")
	}
	return int64(u), nil
}

// signedOf is the big-endian two's complement integer of p, one, two, four or eight bytes.
func signedOf(p []byte) int64 {
	switch len(p) {
	case 1:
		return int64(int8(p[0])) //nolint:gosec // G115: the two's complement reading is the point
	case 2:
		return int64(int16(binary.BigEndian.Uint16(p))) //nolint:gosec // G115: the two's complement reading is the point
	case 4:
		return int64(int32(binary.BigEndian.Uint32(p))) //nolint:gosec // G115: the two's complement reading is the point
	}
	return int64(binary.BigEndian.Uint64(p)) //nolint:gosec // G115: the two's complement reading is the point
}

// Skip passes over the next value, with everything inside it, and returns the bytes it was written as.
func (r *MsgpackReader) Skip() ([]byte, error) {
	start := r.off
	for left := uint64(1); left > 0; left-- {
		h, err := msgpackHeaderOf(r.data[r.off:])
		if err != nil {
			return nil, err
		}
		r.off += h.head + int(h.payload) //nolint:gosec // G115: CheckMsgpack held every payload to the document
		left += h.children
	}
	return r.data[start:r.off], nil
}

// String names a type in a refusal.
func (t MsgpackType) String() string {
	switch t {
	case MsgpackNil:
		return "nil"
	case MsgpackBool:
		return "boolean"
	case MsgpackInt:
		return "integer"
	case MsgpackFloat:
		return "float"
	case MsgpackString:
		return "string"
	case MsgpackBin:
		return "binary"
	case MsgpackArray:
		return "array"
	case MsgpackMap:
		return "map"
	case MsgpackExt:
		return "extension"
	}
	return "value"
}

// MsgpackWriter writes a MessagePack document, deterministically: every value in the shortest encoding MessagePack has for it, a
// string as str8 from 32 bytes on (as the reference writers do), so that the same values give the same bytes (formats/conda.md
// R-CONDA-006, Q-CONDA-29). The caller writes a map's keys in the order it wants them.
type MsgpackWriter struct {
	buf []byte
}

// Grow makes room for n more bytes, so that a document whose length is known is written without a second buffer.
func (w *MsgpackWriter) Grow(n int) { w.buf = slices.Grow(w.buf, n) }

// Bytes returns the document written so far.
func (w *MsgpackWriter) Bytes() []byte { return w.buf }

// MapHeader starts a map of n entries; n keys and values follow, one after the other.
func (w *MsgpackWriter) MapHeader(n int) { w.container(n, 0x80, 0xde) }

// ArrayHeader starts an array of n elements.
func (w *MsgpackWriter) ArrayHeader(n int) { w.container(n, 0x90, 0xdc) }

func (w *MsgpackWriter) container(n int, fix, wide byte) {
	switch {
	case n < 16:
		w.buf = append(w.buf, fix|byte(n)) //nolint:gosec // G115: n is below 16 here
	case n <= math.MaxUint16:
		w.buf = append(w.buf, wide)
		w.buf = binary.BigEndian.AppendUint16(w.buf, uint16(n))
	default:
		w.buf = append(w.buf, wide+1)
		w.buf = binary.BigEndian.AppendUint32(w.buf, uint32(n)) //nolint:gosec // G115: a document of more than 4 G values is never written
	}
}

// String writes s.
func (w *MsgpackWriter) String(s string) {
	n := len(s)
	switch {
	case n < 32:
		w.buf = append(w.buf, 0xa0|byte(n))
	case n <= math.MaxUint8:
		w.buf = append(w.buf, 0xd9, byte(n))
	case n <= math.MaxUint16:
		w.buf = append(w.buf, 0xda)
		w.buf = binary.BigEndian.AppendUint16(w.buf, uint16(n))
	default:
		w.buf = append(w.buf, 0xdb)
		w.buf = binary.BigEndian.AppendUint32(w.buf, uint32(n)) //nolint:gosec // G115: a string of 4 GiB is never written
	}
	w.buf = append(w.buf, s...)
}

// Bin writes b as a binary value.
func (w *MsgpackWriter) Bin(b []byte) {
	n := len(b)
	switch {
	case n <= math.MaxUint8:
		w.buf = append(w.buf, 0xc4, byte(n))
	case n <= math.MaxUint16:
		w.buf = append(w.buf, 0xc5)
		w.buf = binary.BigEndian.AppendUint16(w.buf, uint16(n))
	default:
		w.buf = append(w.buf, 0xc6)
		w.buf = binary.BigEndian.AppendUint32(w.buf, uint32(n)) //nolint:gosec // G115: a value of 4 GiB is never written
	}
	w.buf = append(w.buf, b...)
}

// Int writes v: from 0 on as an unsigned integer, below 0 as a signed one, each in its shortest encoding.
func (w *MsgpackWriter) Int(v int64) {
	if v >= 0 {
		w.Uint(uint64(v))
		return
	}
	switch {
	case v >= -32:
		w.buf = append(w.buf, byte(v)) //nolint:gosec // G115: a negative fixint is the low byte
	case v >= math.MinInt8:
		w.buf = append(w.buf, 0xd0, byte(v)) //nolint:gosec // G115: the two's complement byte
	case v >= math.MinInt16:
		w.buf = append(w.buf, 0xd1)
		w.buf = binary.BigEndian.AppendUint16(w.buf, uint16(v)) //nolint:gosec // G115: the two's complement bytes
	case v >= math.MinInt32:
		w.buf = append(w.buf, 0xd2)
		w.buf = binary.BigEndian.AppendUint32(w.buf, uint32(v)) //nolint:gosec // G115: the two's complement bytes
	default:
		w.buf = append(w.buf, 0xd3)
		w.buf = binary.BigEndian.AppendUint64(w.buf, uint64(v)) //nolint:gosec // G115: the two's complement bytes
	}
}

// Uint writes v in its shortest encoding.
func (w *MsgpackWriter) Uint(v uint64) {
	switch {
	case v <= 0x7f:
		w.buf = append(w.buf, byte(v))
	case v <= math.MaxUint8:
		w.buf = append(w.buf, 0xcc, byte(v))
	case v <= math.MaxUint16:
		w.buf = append(w.buf, 0xcd)
		w.buf = binary.BigEndian.AppendUint16(w.buf, uint16(v))
	case v <= math.MaxUint32:
		w.buf = append(w.buf, 0xce)
		w.buf = binary.BigEndian.AppendUint32(w.buf, uint32(v))
	default:
		w.buf = append(w.buf, 0xcf)
		w.buf = binary.BigEndian.AppendUint64(w.buf, v)
	}
}

// Float writes v as a 64-bit float, as the reference writers do.
func (w *MsgpackWriter) Float(v float64) {
	w.buf = append(w.buf, 0xcb)
	w.buf = binary.BigEndian.AppendUint64(w.buf, math.Float64bits(v))
}

// Bool writes v.
func (w *MsgpackWriter) Bool(v bool) {
	if v {
		w.buf = append(w.buf, 0xc3)
		return
	}
	w.buf = append(w.buf, 0xc2)
}

// Nil writes nil.
func (w *MsgpackWriter) Nil() { w.buf = append(w.buf, 0xc0) }

// Raw writes a value that is already MessagePack, as it is: a value read with [MsgpackReader.Skip].
func (w *MsgpackWriter) Raw(v []byte) { w.buf = append(w.buf, v...) }

// JSON writes the JSON value v as MessagePack, as a JSON reader and a MessagePack writer of the reference indexer would (formats/
// conda.md Q-CONDA-29): an object as a map with its members in the order v holds them, an array as an array, a string as a string, a
// number with a fraction or an exponent as a float, any other number as an integer, true, false and null as themselves. v is first held
// to l's JSON bounds (CheckJSON); a member named twice in one object, an integer outside 64 bits and a value that is not JSON are
// Refused.
func (w *MsgpackWriter) JSON(v []byte, l Limits) error {
	if err := CheckJSON(v, l); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.UseNumber()
	out, err := jsonToMsgpack(dec)
	if err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return Refused("the JSON value holds data after its first value")
	}
	w.buf = append(w.buf, out...)
	return nil
}

// jsonToMsgpack converts the next JSON value of dec. A container's values are written first, so that its header can name their count.
func jsonToMsgpack(dec *json.Decoder) ([]byte, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, Refused("the value is not valid JSON", errs.WithCause(err))
	}
	var w MsgpackWriter
	switch t := tok.(type) {
	case json.Delim:
		if t != '{' && t != '[' {
			return nil, Refused("the value is not valid JSON")
		}
		return containerToMsgpack(dec, t)
	case string:
		w.String(t)
	case json.Number:
		if err := w.jsonNumber(t); err != nil {
			return nil, err
		}
	case bool:
		w.Bool(t)
	case nil:
		w.Nil()
	}
	return w.buf, nil
}

func containerToMsgpack(dec *json.Decoder, open json.Delim) ([]byte, error) {
	var body MsgpackWriter
	n := 0
	var seen map[string]bool
	if open == '{' {
		seen = map[string]bool{}
	}
	for dec.More() {
		if seen != nil {
			tok, err := dec.Token()
			if err != nil {
				return nil, Refused("the value is not valid JSON", errs.WithCause(err))
			}
			key, _ := tok.(string)
			if seen[key] {
				return nil, Refused(fmt.Sprintf("a JSON object names the member %q twice", key))
			}
			seen[key] = true
			body.String(key)
		}
		v, err := jsonToMsgpack(dec)
		if err != nil {
			return nil, err
		}
		body.Raw(v)
		n++
	}
	if _, err := dec.Token(); err != nil {
		return nil, Refused("the value is not valid JSON", errs.WithCause(err))
	}
	var w MsgpackWriter
	if open == '{' {
		w.MapHeader(n)
	} else {
		w.ArrayHeader(n)
	}
	w.Raw(body.buf)
	return w.buf, nil
}

// jsonNumber writes a JSON number as Python's json module reads it: with a fraction or an exponent a float, otherwise an integer.
func (w *MsgpackWriter) jsonNumber(n json.Number) error {
	s := string(n)
	if strings.ContainsAny(s, ".eE") {
		f, err := strconv.ParseFloat(s, 64)
		if err != nil {
			return Refused(fmt.Sprintf("the number %s is outside a 64-bit float", s))
		}
		w.Float(f)
		return nil
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		w.Int(i)
		return nil
	}
	u, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return Refused(fmt.Sprintf("the integer %s is outside 64 bits", s))
	}
	w.Uint(u)
	return nil
}
