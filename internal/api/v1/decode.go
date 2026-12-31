package v1

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"reflect"
	"sort"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
)

// The request body rules of R-API-003 and R-API-017: JSON only, bounded in
// size, strict. An unknown member, a duplicate member, a value of the wrong
// type or a string that holds U+0000 answers 400 `malformed_request` and names
// the member as a JSON pointer (RFC 6901) in errors[0], so a client sees which
// field of a nested body is wrong.

// Media types of request bodies.
const (
	MediaJSON       = "application/json"
	MediaMergePatch = "application/merge-patch+json"
)

// ReadBody reads the request body of an operation that takes mediaType (for
// example MediaJSON), bounded by limit bytes. A body above the limit answers
// 413 payload_too_large, another Content-Type 415 unsupported_media_type, and
// an empty body 400 malformed_request. The charset parameter, when present,
// must be utf-8.
func ReadBody(w http.ResponseWriter, r *http.Request, mediaType string, limit int64) ([]byte, error) {
	if err := requireJSON(r, mediaType); err != nil {
		return nil, err
	}
	body, err := readOptionalBody(w, r, limit)
	if err != nil {
		return nil, err
	}
	if body == nil {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The request body is empty.")
	}
	return body, nil
}

// requireJSON checks the Content-Type of a request: the media type, and a utf-8
// charset when one is given (415 unsupported_media_type otherwise).
func requireJSON(r *http.Request, mediaType string) error {
	mt, params, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || !strings.EqualFold(mt, mediaType) {
		return errs.E(errs.Unsupported, errs.CodeUnsupported, "The request body must be "+mediaType+".")
	}
	if cs, ok := params["charset"]; ok && !strings.EqualFold(cs, "utf-8") {
		return errs.E(errs.Unsupported, errs.CodeUnsupported, "The charset of the request body must be utf-8.")
	}
	return nil
}

// DecodeJSON reads a JSON request body into dst (a pointer to a struct or a
// map) with the strict rules above.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any, limit int64) error {
	body, err := ReadBody(w, r, MediaJSON, limit)
	if err != nil {
		return err
	}
	return StrictUnmarshal(body, dst)
}

// StrictUnmarshal decodes data into dst. It rejects, each with the JSON pointer
// of the offending member: a duplicate key, a member that dst has no field for
// (names are compared exactly, unlike encoding/json), and a value of the wrong
// type. Trailing data after the document is rejected.
func StrictUnmarshal(data []byte, dst any) error {
	if err := checkSyntax(data); err != nil {
		return err
	}
	if err := checkUnknown(data, reflect.TypeOf(dst)); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(dst); err != nil {
		var te *json.UnmarshalTypeError
		if errors.As(err, &te) {
			return malformed("/"+strings.ReplaceAll(te.Field, ".", "/"), errs.ReasonType,
				"the value must be "+jsonKind(te.Type), nil)
		}
		return malformed("", errs.ReasonSyntax, "the body is not valid JSON", err)
	}
	return nil
}

func jsonKind(t reflect.Type) string {
	if t == nil {
		return "of another type"
	}
	switch t.Kind() {
	case reflect.String:
		return "a string"
	case reflect.Bool:
		return "a boolean"
	case reflect.Slice, reflect.Array:
		return "an array"
	case reflect.Map, reflect.Struct:
		return "an object"
	default:
		return "a number"
	}
}

// malformed is the 400 of a body that cannot be read (Q-ARCH-1518): its syntax, a member of another type, unknown or named twice. pointer
// is empty for the document as a whole, reason the rule it breaks, and detail says how in English.
func malformed(pointer string, reason errs.Reason, detail string, cause error) *errs.Error {
	return malformedField(errs.InvalidValue(pointer, reason, detail), cause)
}

// malformedField is the 400 of a body member, with the entry a constructor of errs made.
func malformedField(f errs.FieldError, cause error) *errs.Error {
	msg := "The request body is malformed."
	if f.Pointer != "" {
		msg = "The request body is malformed at " + f.Pointer + "."
	}
	return errs.E(errs.Invalid, errs.CodeInvalid, msg, errs.WithBadRequest(), errs.WithFields(f), errs.WithCause(cause))
}

// pointerEscape escapes one reference token (RFC 6901 section 3).
func pointerEscape(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "~", "~0"), "/", "~1")
}

// maxBodyDepth bounds how deeply a JSON request body may nest objects and
// arrays (R-API-017). No document of the API comes close to it. Without the
// bound a body of nothing but '[' makes a scan hold one frame per level, so a
// single anonymous request of 1 MiB would cost memory in proportion to the
// square of its length.
const maxBodyDepth = 64

// jsonPath is the location of a value as RFC 6901 reference tokens, kept as a
// stack while a document is walked. The pointer string is built only when an
// error names the place, so a wide document costs no string per element.
type jsonPath []pathToken

type pathToken struct {
	key   string
	index int
	array bool
}

func (p jsonPath) pointer() string {
	var b strings.Builder
	for _, t := range p {
		b.WriteByte('/')
		if t.array {
			b.WriteString(strconv.Itoa(t.index))
		} else {
			b.WriteString(pointerEscape(t.key))
		}
	}
	return b.String()
}

// checkSyntax validates the JSON syntax, finds duplicate keys, refuses a
// nesting deeper than maxBodyDepth and a string with U+0000, and rejects
// trailing data.
func checkSyntax(data []byte) error { return scanBody(data, nil) }

// scanBody is checkSyntax, with walk looking at every value on the way.
func scanBody(data []byte, walk *bodyWalk) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := scanDocument(dec, walk); err != nil {
		return err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return malformed("", errs.ReasonSyntax, "the body holds more than one JSON document", nil)
	}
	return nil
}

// scanFrame is an object or an array the scan is inside of.
type scanFrame struct {
	seen    map[string]bool // member names of an object; nil for an array
	inValue bool            // an object member's name was read, its value is next
	bounds  *stringBounds   // the bounds of the container's place; nil without any
	member  *stringBounds   // the bounds of the member whose value is next
}

// noNUL refuses a string of a body, a value or a member's name, that holds
// U+0000, which no text of the database takes (Q-API-640). at names the place of
// the string, for a name the object it stands in, so that the answer itself
// holds none. No other control character is judged here: the database takes
// them, and the member's own rule decides.
func noNUL(s string, at jsonPath, detail string) error {
	if strings.IndexByte(s, 0) < 0 {
		return nil
	}
	return malformed(at.pointer(), errs.ReasonPlainText, detail, nil)
}

// scanDocument reads one JSON value token by token without recursion, so
// neither the stack nor the heap holds more than maxBodyDepth levels
// (json.Decoder.Token itself has no depth limit). walk sees every value before
// anything below it is read; nil looks at none.
func scanDocument(dec *json.Decoder, walk *bodyWalk) error {
	var frames []scanFrame
	var path jsonPath
	for {
		tok, err := dec.Token()
		if err != nil {
			return malformed(path.pointer(), errs.ReasonSyntax, "the body is not valid JSON", err)
		}
		if n := len(frames); n > 0 && frames[n-1].seen != nil && !frames[n-1].inValue {
			// The name of the next member, or the end of the object.
			if tok == json.Delim('}') {
				frames = frames[:n-1]
				if endValue(frames, &path) {
					return nil
				}
				continue
			}
			key, _ := tok.(string)
			if err := noNUL(key, path, "a member's name must hold no NUL character"); err != nil {
				return err
			}
			path = append(path, pathToken{key: key})
			if frames[n-1].seen[key] {
				return malformedField(errs.Duplicate(path.pointer(), "the member appears twice"), nil)
			}
			frames[n-1].seen[key] = true
			frames[n-1].inValue = true
			frames[n-1].member = frames[n-1].bounds.under(key)
			continue
		}
		if text, ok := tok.(string); ok {
			if err := noNUL(text, path, "must hold no NUL character"); err != nil {
				return err
			}
		}
		var place *stringBounds
		if tok != json.Delim(']') {
			if place, err = walk.value(tok, frames, path); err != nil {
				return err
			}
		}
		switch tok {
		case json.Delim('{'), json.Delim('['):
			if len(frames) == maxBodyDepth {
				return malformed(path.pointer(), errs.ReasonSyntax,
					"objects and arrays nest deeper than "+strconv.Itoa(maxBodyDepth)+" levels", nil)
			}
			if tok == json.Delim('{') {
				frames = append(frames, scanFrame{seen: map[string]bool{}, bounds: place})
			} else {
				frames = append(frames, scanFrame{bounds: place})
				path = append(path, pathToken{array: true})
			}
			continue
		case json.Delim(']'):
			frames = frames[:len(frames)-1]
			path = path[:len(path)-1]
		}
		if endValue(frames, &path) {
			return nil
		}
	}
}

// endValue moves the scan past a complete value: to the next member name of
// the enclosing object, or to the next element of the enclosing array. It
// reports whether the value was the document itself.
func endValue(frames []scanFrame, path *jsonPath) bool {
	n := len(frames)
	if n == 0 {
		return true
	}
	p := *path
	if frames[n-1].seen != nil {
		frames[n-1].inValue = false
		*path = p[:len(p)-1]
		return false
	}
	p[len(p)-1].index++
	return false
}

func unmarshalerType() reflect.Type { return reflect.TypeFor[json.Unmarshaler]() }

// checkUnknown walks the document next to the type that will receive it and
// reports the first member (in sorted order) that the type has no field for.
func checkUnknown(data []byte, t reflect.Type) error {
	if t == nil {
		return nil
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return malformed("", errs.ReasonSyntax, "the body is not valid JSON", err)
	}
	if p, ok := unknownMember(doc, t, ""); ok {
		return malformed(p, errs.ReasonUnknownMember, "the member is not part of the resource", nil)
	}
	return nil
}

// unknownMember returns the pointer of the first member of v that t does not
// declare, prefixed with ptr.
func unknownMember(v any, t reflect.Type, ptr string) (string, bool) {
	var w memberWalk
	if w.unknown(v, t) {
		return ptr + w.path.pointer(), true
	}
	return "", false
}

// memberWalk holds the path of the unknown-member walk; when the walk finds a
// member, the path is left pointing at it.
type memberWalk struct{ path jsonPath }

func (w *memberWalk) unknown(v any, t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if reflect.PointerTo(t).Implements(unmarshalerType()) || t.Kind() == reflect.Interface {
		return false
	}
	switch val := v.(type) {
	case map[string]any:
		return w.unknownInObject(val, t)
	case []any:
		if t.Kind() != reflect.Slice && t.Kind() != reflect.Array {
			return false
		}
		w.path = append(w.path, pathToken{array: true})
		for i, e := range val {
			w.path[len(w.path)-1].index = i
			if w.unknown(e, t.Elem()) {
				return true
			}
		}
		w.path = w.path[:len(w.path)-1]
	}
	return false
}

func (w *memberWalk) unknownInObject(val map[string]any, t reflect.Type) bool {
	var fields map[string]reflect.Type
	switch t.Kind() {
	case reflect.Map:
	case reflect.Struct:
		fields = jsonFields(t)
	default:
		return false
	}
	keys := make([]string, 0, len(val))
	for k := range val {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		w.path = append(w.path, pathToken{key: k})
		var ft reflect.Type
		if fields == nil {
			ft = t.Elem()
		} else {
			var known bool
			if ft, known = fields[k]; !known {
				return true
			}
		}
		if w.unknown(val[k], ft) {
			return true
		}
		w.path = w.path[:len(w.path)-1]
	}
	return false
}

// jsonFields maps the JSON member names of a struct type to the types of their
// fields, flattening embedded structs as encoding/json does.
func jsonFields(t reflect.Type) map[string]reflect.Type {
	out := map[string]reflect.Type{}
	for i := range t.NumField() {
		f := t.Field(i)
		tag := f.Tag.Get("json")
		if tag == "-" {
			continue
		}
		name, _, _ := strings.Cut(tag, ",")
		if f.Anonymous && name == "" {
			ft := f.Type
			for ft.Kind() == reflect.Pointer {
				ft = ft.Elem()
			}
			if ft.Kind() == reflect.Struct {
				for k, v := range jsonFields(ft) {
					out[k] = v
				}
				continue
			}
		}
		if !f.IsExported() {
			continue
		}
		if name == "" {
			name = f.Name
		}
		out[name] = f.Type
	}
	return out
}
