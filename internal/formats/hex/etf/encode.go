package etf

import (
	"bytes"
	"cmp"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"unicode/utf8"
)

// maxEncodeDepth bounds the terms Encode walks, so that a list that holds itself is an error and not a stack overflow.
const maxEncodeDepth = 1024

// Encode writes a term as Erlang/OTP 29's term_to_binary/1 writes it: the smallest integer form, a list of bytes as a string, an
// atom in UTF-8, a map's pairs in Erlang's term order. That order is term_to_binary's for a map of at most 32 keys none of which is
// an atom; for a larger map and for atom keys Erlang writes an order of its internals, which no reader depends on.
func Encode(t Term) ([]byte, error) {
	c, err := canonical(t, 0)
	if err != nil {
		return nil, err
	}
	return appendTerm([]byte{Version}, c), nil
}

// canonical turns the forms Encode takes into the forms Decode returns and sorts every map.
func canonical(t Term, depth int) (Term, error) {
	if depth > maxEncodeDepth {
		return nil, fmt.Errorf("%w: nested deeper than %d", ErrTooLarge, maxEncodeDepth)
	}
	switch v := t.(type) {
	case nil:
		return Atom("nil"), nil
	case bool:
		if v {
			return Atom("true"), nil
		}
		return Atom("false"), nil
	case int:
		return int64(v), nil
	case int64, string:
		return v, nil
	case []byte:
		return string(v), nil
	case Atom:
		if !utf8.ValidString(string(v)) || utf8.RuneCountInString(string(v)) > maxAtomChars {
			return nil, fmt.Errorf("%w: an atom that is not UTF-8 or longer than %d characters", ErrUnsupported, maxAtomChars)
		}
		return v, nil
	case List:
		l, err := canonicalAll(v, depth)
		return List(l), err
	case Tuple:
		l, err := canonicalAll(v, depth)
		return Tuple(l), err
	case Map:
		return canonicalMap(v, depth)
	}
	return nil, fmt.Errorf("%w: the Go type %T", ErrUnsupported, t)
}

func canonicalAll(ts []Term, depth int) ([]Term, error) {
	out := make([]Term, len(ts))
	for i, t := range ts {
		c, err := canonical(t, depth+1)
		if err != nil {
			return nil, err
		}
		out[i] = c
	}
	return out, nil
}

func canonicalMap(m Map, depth int) (Term, error) {
	out := make(Map, len(m))
	for i, p := range m {
		k, err := canonical(p.Key, depth+1)
		if err != nil {
			return nil, err
		}
		v, err := canonical(p.Value, depth+1)
		if err != nil {
			return nil, err
		}
		out[i] = Pair{Key: k, Value: v}
	}
	slices.SortStableFunc(out, func(a, b Pair) int { return compare(a.Key, b.Key) })
	for i := 1; i < len(out); i++ {
		if compare(out[i-1].Key, out[i].Key) == 0 {
			return nil, fmt.Errorf("%w: a key twice in a map", ErrMalformed)
		}
	}
	return out, nil
}

// rank is a term's class in Erlang's order: number < atom < tuple < map < nil < list < binary (references, funs, ports and pids,
// between atom and tuple, are not terms of this package).
func rank(t Term) int {
	switch v := t.(type) {
	case int64:
		return 0
	case Atom:
		return 1
	case Tuple:
		return 2
	case Map:
		return 3
	case List:
		if len(v) == 0 {
			return 4
		}
		return 5
	}
	return 6
}

// compare orders two canonical terms as Erlang does.
func compare(a, b Term) int {
	if c := cmp.Compare(rank(a), rank(b)); c != 0 {
		return c
	}
	switch x := a.(type) {
	case int64:
		return cmp.Compare(x, b.(int64))
	case Atom:
		return cmp.Compare(x, b.(Atom))
	case string:
		return cmp.Compare(x, b.(string))
	case Tuple:
		y := b.(Tuple)
		if c := cmp.Compare(len(x), len(y)); c != 0 {
			return c
		}
		return compareAll(x, y)
	case List:
		return compareAll(x, b.(List))
	case Map:
		y := b.(Map)
		if c := cmp.Compare(len(x), len(y)); c != 0 {
			return c
		}
		for i := range x {
			if c := compare(x[i].Key, y[i].Key); c != 0 {
				return c
			}
		}
		for i := range x {
			if c := compare(x[i].Value, y[i].Value); c != 0 {
				return c
			}
		}
	}
	return 0
}

// compareAll compares element by element; of two lists where one begins the other, the shorter is first.
func compareAll(x, y []Term) int {
	for i := range min(len(x), len(y)) {
		if c := compare(x[i], y[i]); c != 0 {
			return c
		}
	}
	return cmp.Compare(len(x), len(y))
}

func appendTerm(b []byte, t Term) []byte {
	switch v := t.(type) {
	case int64:
		return appendInteger(b, v)
	case Atom:
		if len(v) <= math.MaxUint8 {
			return append(append(b, tagSmallAtomUTF8, byte(len(v))), v...) //nolint:gosec // at most 255 bytes
		}
		return append(binary.BigEndian.AppendUint16(append(b, tagAtomUTF8), uint16(len(v))), v...) //nolint:gosec // at most 255 characters of 4 bytes
	case string:
		return append(binary.BigEndian.AppendUint32(append(b, tagBinary), uint32(len(v))), v...) //nolint:gosec // a binary Quader writes is far below 4 GiB
	case List:
		return appendList(b, v)
	case Tuple:
		if len(v) <= math.MaxUint8 {
			b = append(b, tagSmallTuple, byte(len(v))) //nolint:gosec // at most 255 elements
		} else {
			b = binary.BigEndian.AppendUint32(append(b, tagLargeTuple), uint32(len(v))) //nolint:gosec // as a binary's length
		}
		for _, e := range v {
			b = appendTerm(b, e)
		}
		return b
	case Map:
		b = binary.BigEndian.AppendUint32(append(b, tagMap), uint32(len(v))) //nolint:gosec // as a binary's length
		for _, p := range v {
			b = appendTerm(appendTerm(b, p.Key), p.Value)
		}
		return b
	}
	panic(fmt.Sprintf("etf: a term not made canonical: %T", t))
}

func appendInteger(b []byte, v int64) []byte {
	switch {
	case v >= 0 && v <= math.MaxUint8:
		return append(b, tagSmallInteger, byte(v))
	case v >= math.MinInt32 && v <= math.MaxInt32:
		return binary.BigEndian.AppendUint32(append(b, tagInteger), uint32(int32(v))) //nolint:gosec // in int32's range
	}
	sign, mag := byte(0), uint64(v) //nolint:gosec // a positive value
	if v < 0 {
		sign, mag = 1, -uint64(v) //nolint:gosec // the magnitude in two's complement, 2^63 for MinInt64
	}
	var digits []byte
	for ; mag > 0; mag >>= 8 {
		digits = append(digits, byte(mag))
	}
	return append(append(b, tagSmallBig, byte(len(digits)), sign), digits...) //nolint:gosec // at most 8 digits
}

func appendList(b []byte, l List) []byte {
	if len(l) == 0 {
		return append(b, tagNil)
	}
	if s, ok := byteString(l); ok {
		return append(binary.BigEndian.AppendUint16(append(b, tagString), uint16(len(s))), s...) //nolint:gosec // at most 65,535
	}
	b = binary.BigEndian.AppendUint32(append(b, tagList), uint32(len(l))) //nolint:gosec // as a binary's length
	for _, e := range l {
		b = appendTerm(b, e)
	}
	return append(b, tagNil)
}

// byteString returns a list's bytes when term_to_binary writes it as a string: every element an integer from 0 to 255, at most
// 65,535 of them.
func byteString(l List) ([]byte, bool) {
	if len(l) > maxStringExtBytes {
		return nil, false
	}
	var buf bytes.Buffer
	for _, e := range l {
		i, ok := e.(int64)
		if !ok || i < 0 || i > math.MaxUint8 {
			return nil, false
		}
		buf.WriteByte(byte(i))
	}
	return buf.Bytes(), true
}
