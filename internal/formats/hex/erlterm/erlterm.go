// Package erlterm reads the Erlang terms of a Hex tarball's metadata.config as hex_core 0.22.0, the library of Mix's Hex 2.8.0 and
// of rebar3 3.28.1, reads them, and never evaluates them (R-HEX-005, Q-HEX-14 of docs/spec/formats/hex.md).
//
// hex_core decodes the file as UTF-8 or, when it is not, as Latin-1, splits it into tokens with its lexer safe_erl_term (atoms,
// strings, decimal integers and the punctuation of lists, tuples, maps and binaries; no float, variable, comment or character
// literal) and parses each form ending in a dot with erl_parse:parse_term/1. This package does the same with three differences of
// its own: an atom is read as its text, also one the client's runtime would not know; a term past Limits is refused; and so is
// what Hex's writer never writes and a client would read in a way of its own (an integer outside int64, a binary segment of a type
// other than utf8, a map with a key twice). A file it cannot read whole is refused, never read in part.
//
// The terms are those of the package etf: etf.Atom, int64, string (a binary), etf.List (a charlist is a list of integers),
// etf.Tuple and etf.Map.
package erlterm

import (
	"errors"
	"fmt"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/hex/etf"
)

// FileName is the member of a Hex tarball this package reads.
const FileName = "metadata.config"

var (
	// ErrTooLarge is returned for a file past Limits.MaxBytes, a term nested past Limits.MaxDepth or an atom past 255
	// characters.
	ErrTooLarge = errors.New("metadata.config is larger than the reader reads")
	// ErrTooDeep is under ErrTooLarge for a term nested past Limits.MaxDepth, so that a caller can name the bound.
	ErrTooDeep = fmt.Errorf("%w: a term is nested too deep", ErrTooLarge)
	// ErrSyntax is returned for a file that is not the terms hex_core reads: a token its lexer does not know, a form that is no
	// term, a form without its dot, no form at all.
	ErrSyntax = errors.New("metadata.config is not the Erlang terms Hex reads")
	// ErrUnsupported is returned for what hex_core would read but Hex never writes: an integer outside int64, a binary segment of
	// a type other than utf8, a map with a key twice.
	ErrUnsupported = errors.New("metadata.config holds a term the reader does not read")
	// ErrNotKeyValue is returned by ReadConfig for a form that is not {<<"key">>, Value} and for a key twice.
	ErrNotKeyValue = errors.New("metadata.config is not in key-value form")
)

// Limits bound what Parse reads.
type Limits struct {
	MaxBytes int // the file
	MaxDepth int // lists, tuples and maps inside each other; the outermost counts as 1
}

// DefaultLimits are the bounds of R-HEX-005: 1 MiB, hex_core's own bound of metadata.config (Q-HEX-600), and 32 levels.
func DefaultLimits() Limits { return Limits{MaxBytes: 1 << 20, MaxDepth: 32} }

// maxAtomChars is Erlang's own limit of an atom.
const maxAtomChars = 255

// Parse reads every form of the file, each a term followed by a dot, in the file's order.
func Parse(data []byte, lim Limits) ([]etf.Term, error) {
	var forms []etf.Term
	err := each(data, lim, func(t etf.Term, _ int) error {
		forms = append(forms, t)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return forms, nil
}

// each hands every form of the file and its bytes, from its first character to its dot in UTF-8, to take, which ends the read with an
// error. The tokens are read one by one and never held together: a file of one-character tokens would cost 72 times its size.
func each(data []byte, lim Limits, take func(t etf.Term, size int) error) error {
	if len(data) > lim.MaxBytes {
		return fmt.Errorf("%w: %d bytes, at most %d", ErrTooLarge, len(data), lim.MaxBytes)
	}
	p := newParser(lexer{src: decodeText(data), budget: 4*len(data) + 64}, lim)
	if p.done() && p.err == nil {
		return fmt.Errorf("%w: no term", ErrSyntax)
	}
	for !p.done() {
		start := p.tok.pos
		t, err := p.term(1)
		if err != nil {
			return err
		}
		end := p.tok.pos
		if err := p.expect(tokDot); err != nil {
			return err
		}
		size := 1
		for _, c := range p.lex.src[start:end] {
			size += utf8.RuneLen(c)
		}
		if err := take(t, size); err != nil {
			return err
		}
	}
	return p.err
}

// Config is a metadata.config: its keys with their values in the file's order, and the bytes each key's form takes of the file.
type Config struct {
	etf.Map
	Bytes map[string]int
}

// ReadConfig reads metadata.config as a map of its keys, each form a pair {<<"key">>, Value} with a binary key. hex_core takes the
// last of a key written twice; this reader refuses it.
func ReadConfig(data []byte, lim Limits) (Config, error) {
	c := Config{Bytes: map[string]int{}}
	err := each(data, lim, func(t etf.Term, size int) error {
		form := len(c.Map) + 1
		pair, ok := t.(etf.Tuple)
		if !ok || len(pair) != 2 {
			return fmt.Errorf("%w: the form %d is no pair", ErrNotKeyValue, form)
		}
		key, ok := pair[0].(string)
		if !ok {
			return fmt.Errorf("%w: the key of the form %d is no binary", ErrNotKeyValue, form)
		}
		if _, twice := c.Bytes[key]; twice {
			return fmt.Errorf("%w: the key %q twice", ErrNotKeyValue, key)
		}
		c.Bytes[key] = size
		c.Map = append(c.Map, etf.Pair{Key: key, Value: pair[1]})
		return nil
	})
	if err != nil {
		return Config{}, err
	}
	return c, nil
}

// decodeText returns the file's characters: its UTF-8, or each byte as a Latin-1 character when it is not UTF-8, as hex_core
// falls back for the whole file.
func decodeText(data []byte) []rune {
	if utf8.Valid(data) {
		return []rune(string(data))
	}
	r := make([]rune, len(data))
	for i, b := range data {
		r[i] = rune(b)
	}
	return r
}
