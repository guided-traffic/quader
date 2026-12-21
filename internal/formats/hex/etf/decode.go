package etf

import (
	"encoding/binary"
	"fmt"
	"math"
	"unicode/utf8"
)

// Decode reads one term from a body within lim. It reads the whole body or refuses it: a term followed by more bytes is
// ErrMalformed.
func Decode(body []byte, lim Limits) (Term, error) {
	if len(body) > lim.MaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, at most %d", ErrTooLarge, len(body), lim.MaxBytes)
	}
	if len(body) == 0 || body[0] != Version {
		return nil, fmt.Errorf("%w: the first byte is not the version %d", ErrMalformed, Version)
	}
	d := decoder{b: body, pos: 1, lim: lim}
	t, err := d.term(1)
	if err != nil {
		return nil, err
	}
	if d.pos != len(d.b) {
		return nil, fmt.Errorf("%w: %d bytes after the term", ErrMalformed, len(d.b)-d.pos)
	}
	return t, nil
}

type decoder struct {
	b   []byte
	pos int
	lim Limits
}

func (d *decoder) fail(err error, format string, a ...any) error {
	return fmt.Errorf("%w: at byte %d: %s", err, d.pos, fmt.Sprintf(format, a...))
}

func (d *decoder) take(n int) ([]byte, error) {
	if n < 0 || n > len(d.b)-d.pos {
		return nil, d.fail(ErrMalformed, "the term is cut")
	}
	s := d.b[d.pos : d.pos+n]
	d.pos += n
	return s, nil
}

func (d *decoder) u8() (int, error) {
	s, err := d.take(1)
	if err != nil {
		return 0, err
	}
	return int(s[0]), nil
}

func (d *decoder) u16() (int, error) {
	s, err := d.take(2)
	if err != nil {
		return 0, err
	}
	return int(binary.BigEndian.Uint16(s)), nil
}

func (d *decoder) u32() (int, error) {
	s, err := d.take(4)
	if err != nil {
		return 0, err
	}
	return int(binary.BigEndian.Uint32(s)), nil
}

// count checks a declared number of elements against the bytes left, each element taking at least per bytes, so that no length
// a body declares makes the reader allocate past what the body holds.
func (d *decoder) count(n, per int) error {
	if n > (len(d.b)-d.pos)/per {
		return d.fail(ErrTooLarge, "%d elements declared, the body holds fewer", n)
	}
	return nil
}

func (d *decoder) term(depth int) (Term, error) {
	tag, err := d.u8()
	if err != nil {
		return nil, err
	}
	switch tag {
	case tagSmallInteger:
		v, err := d.u8()
		return int64(v), err
	case tagInteger:
		s, err := d.take(4)
		if err != nil {
			return nil, err
		}
		return int64(int32(binary.BigEndian.Uint32(s))), nil //nolint:gosec // the four bytes are a signed integer
	case tagSmallBig:
		return d.big()
	case tagAtom, tagAtomUTF8:
		n, err := d.u16()
		if err != nil {
			return nil, err
		}
		return d.atom(n, tag == tagAtomUTF8)
	case tagSmallAtom, tagSmallAtomUTF8:
		n, err := d.u8()
		if err != nil {
			return nil, err
		}
		return d.atom(n, tag == tagSmallAtomUTF8)
	case tagBinary:
		n, err := d.u32()
		if err != nil {
			return nil, err
		}
		s, err := d.take(n)
		return string(s), err
	case tagNil:
		return List{}, nil
	case tagString:
		return d.charlist()
	case tagList, tagSmallTuple, tagLargeTuple, tagMap:
		if depth > d.lim.MaxDepth {
			return nil, d.fail(ErrTooLarge, "nested deeper than %d", d.lim.MaxDepth)
		}
		return d.container(tag, depth)
	}
	return nil, d.fail(ErrUnsupported, "the tag %d", tag)
}

func (d *decoder) big() (Term, error) {
	n, err := d.u8()
	if err != nil {
		return nil, err
	}
	sign, err := d.u8()
	if err != nil {
		return nil, err
	}
	digits, err := d.take(n)
	if err != nil {
		return nil, err
	}
	if sign > 1 {
		return nil, d.fail(ErrMalformed, "the sign %d", sign)
	}
	var mag uint64
	for i := len(digits) - 1; i >= 0; i-- {
		if mag > math.MaxUint64>>8 {
			return nil, d.fail(ErrUnsupported, "an integer outside int64")
		}
		mag = mag<<8 | uint64(digits[i])
	}
	switch {
	case sign == 0 && mag <= math.MaxInt64:
		return int64(mag), nil
	case sign == 1 && mag <= 1<<63:
		return int64(-mag), nil //nolint:gosec // the magnitude is at most 2^63, whose negation is MinInt64
	}
	return nil, d.fail(ErrUnsupported, "an integer outside int64")
}

func (d *decoder) atom(n int, utf bool) (Term, error) {
	s, err := d.take(n)
	if err != nil {
		return nil, err
	}
	text := string(s)
	if !utf {
		text = latin1(s)
	} else if !utf8.Valid(s) {
		return nil, d.fail(ErrMalformed, "an atom that is not UTF-8")
	}
	if c := utf8.RuneCountInString(text); c > maxAtomChars {
		return nil, d.fail(ErrMalformed, "an atom of %d characters, at most %d", c, maxAtomChars)
	}
	return Atom(text), nil
}

func (d *decoder) charlist() (Term, error) {
	n, err := d.u16()
	if err != nil {
		return nil, err
	}
	s, err := d.take(n)
	if err != nil {
		return nil, err
	}
	l := make(List, n)
	for i, c := range s {
		l[i] = int64(c)
	}
	return l, nil
}

func (d *decoder) container(tag, depth int) (Term, error) {
	var n int
	var err error
	if tag == tagSmallTuple {
		n, err = d.u8()
	} else {
		n, err = d.u32()
	}
	if err != nil {
		return nil, err
	}
	switch tag {
	case tagMap:
		return d.mapPairs(n, depth)
	case tagList:
		l, err := d.elements(n, depth)
		if err != nil {
			return nil, err
		}
		if tail, err := d.u8(); err != nil {
			return nil, err
		} else if tail != tagNil {
			return nil, d.fail(ErrMalformed, "an improper list")
		}
		return List(l), nil
	}
	t, err := d.elements(n, depth)
	return Tuple(t), err
}

func (d *decoder) elements(n, depth int) ([]Term, error) {
	if err := d.count(n, 1); err != nil {
		return nil, err
	}
	l := make([]Term, n)
	for i := range l {
		t, err := d.term(depth + 1)
		if err != nil {
			return nil, err
		}
		l[i] = t
	}
	return l, nil
}

func (d *decoder) mapPairs(n, depth int) (Term, error) {
	if err := d.count(n, 2); err != nil {
		return nil, err
	}
	m := make(Map, n)
	seen := make(map[string]struct{}, n)
	for i := range m {
		k, err := d.term(depth + 1)
		if err != nil {
			return nil, err
		}
		// Every key this reader returns encodes, and one encoding per term makes a key twice a string twice.
		enc, err := Encode(k)
		if err != nil {
			return nil, err
		}
		if _, dup := seen[string(enc)]; dup {
			return nil, d.fail(ErrMalformed, "a key twice in a map")
		}
		seen[string(enc)] = struct{}{}
		v, err := d.term(depth + 1)
		if err != nil {
			return nil, err
		}
		m[i] = Pair{Key: k, Value: v}
	}
	return m, nil
}
