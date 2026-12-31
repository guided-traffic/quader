package untrusted

import (
	"bytes"
	"encoding/json"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
)

// CheckJSON scans a JSON document for its nesting depth and its number of values
// before any decoder builds a tree from it (R-ARCH-028 "JSON decoders run with
// depth limits", Q-ARCH-217). It does not validate the document: a decoder does,
// after this scan has bounded what the decoder can cost. A bound that is crossed
// is TooLarge, found at the byte that crosses it, and carries the bound's key, for a
// remote's failed download (remote-curation.md R-CUR-034).
func CheckJSON(data []byte, l Limits) error { return CheckJSONLevels(data, math.MaxInt, l) }

// CheckJSONLevels is CheckJSON for a decoder that keeps what stands below the first levels levels as the bytes it is written in, or
// passes it over: only the values of those levels count, since each of them costs memory of its own and one below costs its bytes
// alone. The members of the document's own object are level 1; with 0 levels no value counts. The nesting is bounded in the whole
// document.
func CheckJSONLevels(data []byte, levels int, l Limits) error {
	l = effective(l)
	depth, values := 0, 1
	inString := false
	for i := 0; i < len(data); i++ {
		c := data[i]
		if inString {
			switch c {
			case '\\':
				i++
			case '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			depth++
			if depth > l.JSONDepth {
				return tooDeep("the document is nested deeper than %d levels", l.JSONDepth)
			}
			if depth <= levels {
				values++
			}
		case '}', ']':
			depth--
		case ',':
			if depth <= levels {
				values++
			}
		}
		if values > l.JSONMembers {
			return TooLarge(fmt.Sprintf("the document holds more than %d values", l.JSONMembers),
				errs.WithBound(errs.BoundUpstreamDocumentValues, int64(l.JSONMembers), int64(values)))
		}
	}
	return nil
}

// tooDeep is the refusal of a document nested past the bound max, at the level after it. detail has the bound as its one number.
func tooDeep(detail string, max int) *errs.Error {
	return TooLarge(fmt.Sprintf(detail, max), errs.WithBound(errs.BoundUpstreamDocumentDepth, int64(max), int64(max)+1))
}

// DecodeJSON reads one JSON document from r into v: at most the document bound
// of l in bytes (Limits.Bound), then CheckJSON, then the decoder. Content after
// the first value is refused. A document that does not decode is Refused; a bound
// crossed is TooLarge.
func DecodeJSON(r io.Reader, l Limits, v any) error {
	data, err := ReadAll(r, effective(l).Bound())
	if err != nil {
		return err
	}
	return UnmarshalJSON(data, l, v)
}

// UnmarshalJSON is DecodeJSON over bytes the caller already holds. It reads as encoding/json does: a struct's field from a member of any
// letter case, the last of two members of a name, U+FFFD for what is no UTF-8. A caller that decides an identity, a right or an address
// on the result while a client reads the same bytes uses JSONObject and CompactJSON instead.
func UnmarshalJSON(data []byte, l Limits, v any) error {
	if err := CheckJSON(data, l); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(v); err != nil {
		return Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	}
	if _, err := dec.Token(); err != io.EOF {
		return Refused("the document holds data after its first value")
	}
	return nil
}

// JSONObject returns the members of the JSON object data by their names exactly as written, after CheckJSON, for a caller that decides
// an identity, a right or an address on what it reads while a client reads the same bytes (Q-ARCH-1587). encoding/json, and with it
// UnmarshalJSON, takes Publisher for publisher and the last of two members; a JavaScript or Python client reads exact names.
//
// A name used twice in the object is refused: any name, or, where once names some, only those, and the last of two others counts, as
// it does to JSON.parse. What stands inside a member is returned as it is, a repeated name there included.
func JSONObject(data []byte, l Limits, once ...string) (map[string]json.RawMessage, error) {
	if err := CheckJSON(data, l); err != nil {
		return nil, err
	}
	invalid := func(err error) error {
		return Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	}
	dec := jsontext.NewDecoder(bytes.NewReader(data), jsontext.AllowDuplicateNames(true), jsontext.AllowInvalidUTF8(true))
	if tok, err := dec.ReadToken(); err != nil || tok.Kind() != jsontext.KindBeginObject {
		return nil, invalid(err)
	}
	out := map[string]json.RawMessage{}
	for dec.PeekKind() != jsontext.KindEndObject {
		tok, err := dec.ReadToken()
		if err != nil {
			return nil, invalid(err)
		}
		name := tok.String()
		if _, twice := out[name]; twice && (len(once) == 0 || slices.Contains(once, name)) {
			return nil, Refused(fmt.Sprintf("the document names %q twice", shorten(name)))
		}
		v, err := dec.ReadValue()
		if err != nil {
			return nil, invalid(err)
		}
		out[name] = v.Clone()
	}
	if _, err := dec.ReadToken(); err != nil {
		return nil, invalid(err)
	}
	if _, err := dec.ReadToken(); !errors.Is(err, io.EOF) {
		return nil, Refused("the document holds data after its first value")
	}
	return out, nil
}

// CompactJSON returns the JSON value data without white space, its texts and numbers as written, after CheckJSON, for a caller that
// passes a foreign value on in a document of its own or decides on it (Q-ARCH-1593). It refuses, at every level, what two parsers read
// differently: a text that is no UTF-8 or holds half a surrogate pair, and a name used twice. The refusal names the place.
func CompactJSON(data []byte, l Limits) (json.RawMessage, error) {
	if err := CheckJSON(data, l); err != nil {
		return nil, err
	}
	// Compact allows what is refused here unless told otherwise.
	v := jsontext.Value(data).Clone()
	err := v.Compact(jsontext.AllowDuplicateNames(false), jsontext.AllowInvalidUTF8(false))
	if err == nil {
		return v, nil
	}
	at := ""
	if se, ok := errors.AsType[*jsontext.SyntacticError](err); ok && se.JSONPointer != "" {
		at = shorten(string(se.JSONPointer))
	}
	switch {
	case !json.Valid(data): // encoding/json reads all that is refused below
		return nil, Refused("the document is not valid JSON of the expected shape", errs.WithCause(err))
	case errors.Is(err, jsontext.ErrDuplicateName):
		return nil, Refused(fmt.Sprintf("the document names %q twice", at))
	case at == "":
		return nil, Refused("the document holds a text that is no UTF-8 or half a surrogate pair")
	}
	return nil, Refused(fmt.Sprintf("the document holds a text that is no UTF-8 or half a surrogate pair at %q", at))
}
