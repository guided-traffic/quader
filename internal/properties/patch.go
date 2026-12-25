package properties

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
)

// Change is what one write does to the properties of an item: the keys it sets, each to exactly the values given, and the keys
// it removes. A key is in one of the two at most. Keys the change does not name stay as they are.
type Change struct {
	Set    Set
	Remove []string
}

// Empty reports whether the change names no key.
func (c Change) Empty() bool { return len(c.Set) == 0 && len(c.Remove) == 0 }

// Keys returns every key the change names, set or removed, in byte order.
func (c Change) Keys() []string {
	out := c.Set.Keys()
	out = append(out, c.Remove...)
	sort.Strings(out)
	return out
}

// ParsePatch reads the body of PATCH …/properties, a JSON merge patch (RFC 7396) of the properties of an item (R-STOR-020): an object
// whose members are keys; a string sets the key to that one value, an array of strings to those values (a value twice is kept once,
// an empty array removes the key), null removes the key, and a key the object does not name stays. A body that is no JSON object, or
// names a key twice, is a 400 malformed_request; a key or a value against the rules of R-STOR-020 is a 422 validation_failed with one
// entry per offender; a key below a reserved namespace is the 422 reserved_property of [Reserved.Refusal]. A key the patch removes is
// taken as it is stored ([Change.CheckReserved]).
func ParsePatch(body []byte, reserved Reserved) (Change, error) {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	malformed := func(why string) error {
		return errs.E(errs.Invalid, errs.CodeInvalid, "The body is not a JSON merge patch of properties: "+why+".")
	}
	tok, err := dec.Token()
	if err != nil {
		return Change{}, malformed("it is not JSON")
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return Change{}, malformed("it is not a JSON object")
	}
	ch := Change{Set: Set{}}
	seen := map[string]bool{}
	var fields []errs.FieldError
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			return Change{}, malformed("it is not JSON")
		}
		key, _ := kt.(string)
		if seen[key] {
			return Change{}, malformed(fmt.Sprintf("the key %q is named twice", key))
		}
		seen[key] = true
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return Change{}, malformed("it is not JSON")
		}
		ptr := "/" + pointerEscape(key)
		values, isNull, why := patchValues(raw)
		removes := why == "" && (isNull || len(values) == 0)
		check := CheckKey
		if removes {
			check = checkStoredKey
		}
		if why := check(key); why != "" {
			fields = append(fields, errs.InvalidValue(ptr, errs.ReasonKey, "the key "+why))
			continue
		}
		switch {
		case why != "":
			fields = append(fields, errs.InvalidValue(ptr, errs.ReasonSyntax, why))
		case removes:
			ch.Remove = append(ch.Remove, key)
		default:
			for i, v := range values {
				if f, bad := ValueField(ptr+"/"+strconv.Itoa(i), v); bad {
					fields = append(fields, f)
					continue
				}
				ch.Set.add(key, v)
			}
		}
	}
	if _, err := dec.Token(); err != nil {
		return Change{}, malformed("it is not JSON")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return Change{}, malformed("it holds more than one JSON value")
	}
	if len(fields) > 0 {
		return Change{}, errs.E(errs.Invalid, errs.CodeValidation, "One or more properties break the rules of a key or a value.", errs.WithFields(fields...))
	}
	sort.Strings(ch.Remove)
	if err := ch.CheckReserved(reserved); err != nil {
		return Change{}, err
	}
	return ch, nil
}

// CheckReserved refuses a change that names a key below a reserved namespace, the first such key in byte order. A key it removes counts
// as below one only in the namespace's own spelling, the one Quader and the formats write: a stored `Npm.x` is a client's, and a client
// removes it (storage.md Q-STOR-872).
func (c Change) CheckReserved(reserved Reserved) error {
	for _, k := range c.Keys() {
		if _, set := c.Set[k]; !set && !reserved.writes(k) {
			continue
		}
		if err := reserved.Refusal(k); err != nil {
			return err
		}
	}
	return nil
}

// patchValues reads one member of a merge patch: a string, an array of strings, or null.
func patchValues(raw json.RawMessage) (values []string, isNull bool, why string) {
	const shape = "must be a string, an array of strings, or null"
	t := bytes.TrimSpace(raw)
	switch {
	case bytes.Equal(t, []byte("null")):
		return nil, true, ""
	case len(t) > 0 && t[0] == '"':
		var s string
		if err := json.Unmarshal(t, &s); err != nil {
			return nil, false, shape
		}
		return []string{s}, false, ""
	case len(t) > 0 && t[0] == '[':
		var list []json.RawMessage
		if err := json.Unmarshal(t, &list); err != nil {
			return nil, false, shape
		}
		out := make([]string, 0, len(list))
		for _, e := range list {
			var s string
			if e := bytes.TrimSpace(e); len(e) == 0 || e[0] != '"' {
				return nil, false, shape
			}
			if err := json.Unmarshal(e, &s); err != nil {
				return nil, false, shape
			}
			out = append(out, s)
		}
		return out, false, ""
	}
	return nil, false, shape
}

// pointerEscape escapes a key as one reference token of a JSON pointer (RFC 6901).
func pointerEscape(s string) string {
	return strings.NewReplacer("~", "~0", "/", "~1").Replace(s)
}

// ParseKeys reads the repeated query parameter keys of a properties read or delete (R-API-011, R-API-026): each one key, held to the
// rules of a stored key; a comma cannot occur in a key, so `keys=a,b` is refused rather than read as two keys. A key twice is read once.
func ParseKeys(values []string) ([]string, error) {
	var out []string
	for _, k := range values {
		if strings.Contains(k, ",") {
			return nil, errs.E(errs.Invalid, errs.CodeValidation,
				"The query parameter \"keys\" names one key each time it is given (keys=a&keys=b); a comma cannot occur in a key, so "+strconv.Quote(k)+" is no list.",
				errs.WithFields(errs.InvalidValue("keys", errs.ReasonSyntax, "names one key each time it is given; a comma cannot occur in a key")))
		}
		if why := checkStoredKey(k); why != "" {
			return nil, errs.E(errs.Invalid, errs.CodeValidation, "The query parameter \"keys\" holds "+strconv.Quote(k)+", whose key "+why+".",
				errs.WithFields(errs.InvalidValue("keys", errs.ReasonSyntax, "the key "+why)))
		}
		if !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}

// ValueField is the field error of a value [CheckValue] refuses, and whether there is one: a value too long is out_of_range in
// characters, any other is invalid_value with the reason plain_text (R-API-009).
func ValueField(pointer, v string) (errs.FieldError, bool) {
	why := CheckValue(v)
	switch {
	case why == "":
		return errs.FieldError{}, false
	case utf8.RuneCountInString(v) > MaxValueLength:
		return errs.AtMost(pointer, MaxValueLength, errs.UnitCharacters), true
	default:
		return errs.InvalidValue(pointer, errs.ReasonPlainText, "the value "+why), true
	}
}
