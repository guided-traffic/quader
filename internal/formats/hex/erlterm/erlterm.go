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

// DefaultLimits are the bounds of R-HEX-005: 128 KiB and 32 levels.
func DefaultLimits() Limits { return Limits{MaxBytes: 128 << 10, MaxDepth: 32} }

// maxAtomChars is Erlang's own limit of an atom.
const maxAtomChars = 255

// Parse reads every form of the file, each a term followed by a dot, in the file's order.
func Parse(data []byte, lim Limits) ([]etf.Term, error) {
	if len(data) > lim.MaxBytes {
		return nil, fmt.Errorf("%w: %d bytes, at most %d", ErrTooLarge, len(data), lim.MaxBytes)
	}
	toks, err := lex(decodeText(data), len(data))
	if err != nil {
		return nil, err
	}
	p := parser{toks: toks, lim: lim}
	var forms []etf.Term
	for !p.done() {
		t, err := p.term(1)
		if err != nil {
			return nil, err
		}
		if err := p.expect(tokDot); err != nil {
			return nil, err
		}
		forms = append(forms, t)
	}
	if len(forms) == 0 {
		return nil, fmt.Errorf("%w: no term", ErrSyntax)
	}
	return forms, nil
}

// ReadConfig reads metadata.config as a map of its keys, each form a pair {<<"key">>, Value} with a binary key, in the file's
// order. hex_core takes the last of a key written twice; this reader refuses it.
func ReadConfig(data []byte, lim Limits) (etf.Map, error) {
	forms, err := Parse(data, lim)
	if err != nil {
		return nil, err
	}
	m := make(etf.Map, 0, len(forms))
	seen := make(map[string]bool, len(forms))
	for i, f := range forms {
		pair, ok := f.(etf.Tuple)
		if !ok || len(pair) != 2 {
			return nil, fmt.Errorf("%w: the form %d is no pair", ErrNotKeyValue, i+1)
		}
		key, ok := pair[0].(string)
		if !ok {
			return nil, fmt.Errorf("%w: the key of the form %d is no binary", ErrNotKeyValue, i+1)
		}
		if seen[key] {
			return nil, fmt.Errorf("%w: the key %q twice", ErrNotKeyValue, key)
		}
		seen[key] = true
		m = append(m, etf.Pair{Key: key, Value: pair[1]})
	}
	return m, nil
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
