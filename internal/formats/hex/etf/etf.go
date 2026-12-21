// Package etf reads and writes the Erlang external term format (version 131) in the subset Hex's HTTP API speaks: the bodies of
// application/vnd.hex+erlang (R-HEX-008, Q-HEX-13 of docs/spec/formats/hex.md).
//
// Encode writes maps, binaries, integers, lists, tuples and atoms byte for byte as Erlang/OTP 29's term_to_binary/1 writes them.
// Decode reads a client's body within bounds: an atom is read as its text and never becomes anything else, a list declares no more
// elements than the bytes left can hold, and a fun, a reference, a pid, a port, a float, a bitstring, a compressed term, an improper
// list, an integer outside int64 or a map with a key twice is refused whole, never read in part.
//
// The format is documented in Erlang/OTP's erl_ext_dist; the tags are those of erts/emulator/beam/external.h of OTP 29.2.
package etf

import (
	"errors"
	"strings"
)

// ContentType is the media type of every body of Hex's HTTP API.
const ContentType = "application/vnd.hex+erlang"

// Version is the first byte of every term.
const Version = 131

// The tags this package reads or writes.
const (
	tagSmallInteger   = 97  // SMALL_INTEGER_EXT: an unsigned byte
	tagInteger        = 98  // INTEGER_EXT: a signed 32-bit big-endian integer
	tagAtom           = 100 // ATOM_EXT: a Latin-1 atom, a 16-bit length (before OTP 26)
	tagSmallTuple     = 104 // SMALL_TUPLE_EXT: an 8-bit arity
	tagLargeTuple     = 105 // LARGE_TUPLE_EXT: a 32-bit arity
	tagNil            = 106 // NIL_EXT: the empty list
	tagString         = 107 // STRING_EXT: a list of bytes, a 16-bit length
	tagList           = 108 // LIST_EXT: a 32-bit length, the elements, the tail
	tagBinary         = 109 // BINARY_EXT: a 32-bit length
	tagSmallBig       = 110 // SMALL_BIG_EXT: an 8-bit length, a sign, little-endian digits
	tagSmallAtom      = 115 // SMALL_ATOM_EXT: a Latin-1 atom, an 8-bit length (before OTP 26)
	tagMap            = 116 // MAP_EXT: a 32-bit arity, then key and value pairs
	tagAtomUTF8       = 118 // ATOM_UTF8_EXT: a 16-bit length
	tagSmallAtomUTF8  = 119 // SMALL_ATOM_UTF8_EXT: an 8-bit length
	maxAtomChars      = 255 // an atom's characters, Erlang's own limit
	maxStringExtBytes = 65535
)

var (
	// ErrTooLarge is returned for a body past Limits.MaxBytes, a term nested past Limits.MaxDepth, or a length the body cannot
	// hold.
	ErrTooLarge = errors.New("the term is larger than the reader reads")
	// ErrUnsupported is returned for a term of a kind outside the subset: a fun, a reference, a pid, a port, a float, a
	// bitstring, a compressed term, an atom cache reference, an integer outside int64.
	ErrUnsupported = errors.New("the term holds a kind the reader does not read")
	// ErrMalformed is returned for bytes that are no term: another version, a cut term, bytes after it, an improper list, an atom
	// past 255 characters, a key twice in a map.
	ErrMalformed = errors.New("the bytes are no Erlang term")
)

// Limits bound what Decode reads.
type Limits struct {
	MaxBytes int // the whole body, the version byte included
	MaxDepth int // lists, tuples and maps inside each other; the outermost counts as 1
}

// DefaultLimits are the bounds of a request's body (R-HEX-008): 64 KiB and 32 levels.
func DefaultLimits() Limits { return Limits{MaxBytes: 64 << 10, MaxDepth: 32} }

// Term is one Erlang term: Atom, int64, string (a binary), List, Tuple or Map. Encode takes int, bool (the atoms true and false)
// and nil (the atom nil, as Elixir writes it) besides.
type Term any

// Atom is an atom, read and written as its UTF-8 text.
type Atom string

// List is a proper list. A list of integers is a charlist, as Erlang's strings are.
type List []Term

// Tuple is a tuple.
type Tuple []Term

// Pair is one key and its value in a Map.
type Pair struct {
	Key   Term
	Value Term
}

// Map is a map as its pairs. Decode keeps the order of the body; Encode writes Erlang's order.
type Map []Pair

// Get returns the value of the binary key, as Hex's bodies key every map.
func (m Map) Get(key string) (Term, bool) {
	for _, p := range m {
		if k, ok := p.Key.(string); ok && k == key {
			return p.Value, true
		}
	}
	return nil, false
}

// Binary returns the value of the binary key when it is a binary.
func (m Map) Binary(key string) (string, bool) {
	v, ok := m.Get(key)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

// latin1 returns the UTF-8 text of Latin-1 bytes.
func latin1(b []byte) string {
	var sb strings.Builder
	sb.Grow(len(b))
	for _, c := range b {
		sb.WriteRune(rune(c))
	}
	return sb.String()
}
