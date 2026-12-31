package untrusted

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
)

// The walks over a foreign document whose parts are counted (R-ARCH-028, Q-ARCH-1555): a count is compared before anything is allocated
// per counted thing. A document of 16 MiB of line feeds split first and counted afterwards costs 256 MiB of string headers.
//
//	WalkText    lines or paragraphs   counted in one pass that allocates nothing, then handed over one at a time
//	WalkArray   elements of a list    entry max+1 is refused before it is decoded
//	WalkObject  members of an object  the same
//	SkipValue   a value nobody reads  passed token by token, nothing of it kept
//
// A walk bounds the count alone: the bytes of the document are bounded before (ReadAll, Limit), its nesting by CheckJSON. A refusal of a
// count is TooLarge and carries a bound of Quader's own, with which a remote's failed download names Quader and not the upstream
// (remote-curation.md R-CUR-034); a caller with a key of its own for what it counts marks its wrapper with that key, which is found
// first, and takes the count from errs.BoundOf.

// TextOption adjusts WalkText.
type TextOption func(*textWalk)

type textWalk struct{ pieceBytes int }

// PieceBytes refuses a piece longer than max bytes, and the document with it. Without it a piece is as long as the document lets it be,
// and a caller to whom a long piece costs only that piece judges it in fn.
func PieceBytes(max int) TextOption { return func(w *textWalk) { w.pieceBytes = max } }

// WalkText hands the pieces of doc between sep to fn, in order: its lines for "\n", its paragraphs for "\n\n". They are the pieces
// bytes.Split returns, empty ones and the one after a last sep included, and each is a part of doc, not a copy. A document of more than
// max pieces is refused before fn sees the first, with the number counted as the bound's value. An error of fn ends the walk and is
// returned as it is.
func WalkText(doc []byte, sep string, max int, fn func(piece []byte) error, opts ...TextOption) error {
	var w textWalk
	for _, o := range opts {
		o(&w)
	}
	what := "parts"
	if sep == "\n" {
		what = "lines"
	}
	s := []byte(sep)
	if n := bytes.Count(doc, s) + 1; n > max {
		return TooLarge(fmt.Sprintf("the document has more than %d %s", max, what),
			errs.WithBound(errs.BoundUpstreamDocumentLines, int64(max), int64(n)))
	}
	for piece := range bytes.SplitSeq(doc, s) {
		if w.pieceBytes > 0 && len(piece) > w.pieceBytes {
			return TooLarge(fmt.Sprintf("one of the document's %s is longer than %d bytes", what, w.pieceBytes),
				errs.WithBound(errs.BoundUpstreamDocumentLineBytes, int64(w.pieceBytes), int64(len(piece))))
		}
		if err := fn(piece); err != nil {
			return err
		}
	}
	return nil
}

// WalkArray reads the array that is dec's next value and calls fn once per element, with dec before it. fn decodes the element from dec,
// whole; an element of which fn reads nothing is passed with SkipValue. Element max+1 is refused before fn sees it. Any other value,
// null included, and JSON that does not parse are Refused; a failure of the reader under dec, and an error of fn, are returned as they
// are.
func WalkArray(dec *json.Decoder, max int, fn func() error) error {
	if err := opening(dec, '[', "a list"); err != nil {
		return err
	}
	for n := 0; dec.More(); n++ {
		if n >= max {
			return tooManyEntries("the list has more than %d entries", max)
		}
		if err := walkValue(dec, fn); err != nil {
			return err
		}
	}
	return closing(dec)
}

// WalkObject reads the object that is dec's next value like WalkArray and calls fn once per member with its key, dec before its value.
// A key the object names twice is handed over twice.
func WalkObject(dec *json.Decoder, max int, fn func(key string) error) error {
	if err := opening(dec, '{', "an object"); err != nil {
		return err
	}
	for n := 0; dec.More(); n++ {
		if n >= max {
			return tooManyEntries("the object has more than %d members", max)
		}
		tok, err := dec.Token()
		if err != nil {
			return jsonFailure(err)
		}
		key, _ := tok.(string) // the decoder takes nothing else for a key
		if err := walkValue(dec, func() error { return fn(key) }); err != nil {
			return err
		}
	}
	return closing(dec)
}

// SkipValue passes dec's next value token by token and keeps nothing of it: at any time the decoder holds one token, where decoding the
// value into a json.RawMessage holds the whole of it.
func SkipValue(dec *json.Decoder) error {
	for depth := 0; ; {
		tok, err := dec.Token()
		if n := (*json.UnmarshalTypeError)(nil); err != nil && !errors.As(err, &n) { // a number no float64 holds is passed like any other
			return jsonFailure(err)
		}
		switch tok {
		case json.Delim('['), json.Delim('{'):
			depth++
		case json.Delim(']'), json.Delim('}'):
			depth--
		}
		if depth <= 0 {
			return nil
		}
	}
}

// walkValue calls fn with dec before a value and passes the value if fn read nothing of it.
func walkValue(dec *json.Decoder, fn func() error) error {
	dec.More() // the offset is that of the value's first byte from here on, whoever asks for it
	at := dec.InputOffset()
	if err := fn(); err != nil {
		return err
	}
	if dec.InputOffset() == at {
		return SkipValue(dec)
	}
	return nil
}

func opening(dec *json.Decoder, want json.Delim, what string) error {
	tok, err := dec.Token()
	if err != nil {
		return jsonFailure(err)
	}
	if tok != want {
		return Refused("the document holds another value where " + what + " belongs")
	}
	return nil
}

func closing(dec *json.Decoder) error {
	if _, err := dec.Token(); err != nil {
		return jsonFailure(err)
	}
	return nil
}

func tooManyEntries(format string, max int) error {
	return TooLarge(fmt.Sprintf(format, max), errs.WithBound(errs.BoundUpstreamListEntries, int64(max), int64(max)+1))
}

// jsonFailure is Refused for JSON that does not parse or ends early, and err itself for a failure of the reader under the decoder.
func jsonFailure(err error) error {
	var syntax *json.SyntaxError
	var typed *json.UnmarshalTypeError
	if errors.As(err, &syntax) || errors.As(err, &typed) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	}
	return err
}
