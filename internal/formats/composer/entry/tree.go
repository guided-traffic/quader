package entry

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// kind is the type of a value as json_decode(…, true) makes it.
type kind uint8

const (
	kNull kind = iota
	kBool
	kInt
	kFloat
	kString
	kArray
)

// value is a JSON value as PHP holds it: a JSON array and a JSON object are both an array of keyed elements in order.
type value struct {
	kind kind
	b    bool
	text string // a string's value, a number's JSON text
	arr  *array
}

// array is a PHP array: keyed elements in order, with an index so that a lookup, an addition and an unset each cost a constant; an unset
// element stays as a hole, which every reader skips.
type array struct {
	keys   []string
	vals   []*value
	dead   []bool
	pos    map[string]int
	live   int
	object bool // read from a JSON object
}

func newArray(object bool) *array { return &array{pos: map[string]int{}, object: object} }

// add appends an element whose key the array does not hold.
func (a *array) add(key string, v *value) {
	a.pos[key] = len(a.keys)
	a.keys, a.vals, a.dead = append(a.keys, key), append(a.vals, v), append(a.dead, false)
	a.live++
}

func (a *array) len() int { return a.live }

func (a *array) has(key string) bool { _, ok := a.pos[key]; return ok }

func (a *array) get(key string) *value {
	if i, ok := a.pos[key]; ok {
		return a.vals[i]
	}
	return nil
}

// replace gives a held key a new value in its place.
func (a *array) replace(key string, v *value) {
	if i, ok := a.pos[key]; ok {
		a.vals[i] = v
	}
}

// unset is PHP's unset of an element: the others keep their keys.
func (a *array) unset(key string) {
	if i, ok := a.pos[key]; ok {
		a.dead[i] = true
		delete(a.pos, key)
		a.live--
	}
}

// each returns the keys in order; a caller may unset while it walks them.
func (a *array) each() []string {
	out := make([]string, 0, a.live)
	for i, k := range a.keys {
		if !a.dead[i] {
			out = append(out, k)
		}
	}
	return out
}

// isset is PHP's isset($a[$key]): present and not null.
func (a *array) isset(key string) bool {
	v := a.get(key)
	return v != nil && v.kind != kNull
}

// list reports whether PHP's json_encode writes the array as a JSON list: its keys are 0 to n-1 in order.
func (a *array) list() bool {
	n := 0
	for i, k := range a.keys {
		if a.dead[i] {
			continue
		}
		if k != strconv.Itoa(n) {
			return false
		}
		n++
	}
	return true
}

func (v *value) isArray() bool  { return v != nil && v.kind == kArray }
func (v *value) isString() bool { return v != nil && v.kind == kString }

// typeName is PHP's get_debug_type of the value.
func (v *value) typeName() string {
	return [...]string{"null", "bool", "int", "float", "string", "array"}[v.kind]
}

// decode reads a JSON document into PHP's values. A key an object names twice is refused, unlike json_decode, which keeps the last
// value: two readers of the document would read it differently (R-ARCH-028).
func decode(data []byte) (*value, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, untrusted.Refused("the document holds data after its value")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (*value, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, untrusted.Refused("the document is not valid JSON: " + err.Error())
	}
	switch t := tok.(type) {
	case nil:
		return &value{kind: kNull}, nil
	case bool:
		return &value{kind: kBool, b: t}, nil
	case json.Number:
		return number(string(t)), nil
	case string:
		return &value{kind: kString, text: t}, nil
	}
	a := newArray(tok == json.Delim('{'))
	for i := 0; dec.More(); i++ {
		key := strconv.Itoa(i)
		if tok == json.Delim('{') {
			k, err := dec.Token()
			if err != nil {
				return nil, untrusted.Refused("the document is not valid JSON: " + err.Error())
			}
			key = k.(string) // a PHP integer key is its decimal string, which no other spelling gives
			if a.has(key) {
				return nil, untrusted.Refused(fmt.Sprintf("an object names the key %q twice", k))
			}
		}
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}
		a.add(key, v)
	}
	if _, err := dec.Token(); err != nil {
		return nil, untrusted.Refused("the document is not valid JSON: " + err.Error())
	}
	return &value{kind: kArray, arr: a}, nil
}

// number is json_decode's reading of a number: an integer when it has no fraction and no exponent and fits 64 bits, else a float.
func number(s string) *value {
	if !strings.ContainsAny(s, ".eE") {
		if _, err := strconv.ParseInt(s, 10, 64); err == nil {
			return &value{kind: kInt, text: s}
		}
	}
	return &value{kind: kFloat, text: s}
}

// encode writes the value as PHP's json_encode writes the array it holds: an array whose keys are 0 to n-1 as a list, any other as
// an object; numbers keep their text.
func (v *value) encode(dst []byte) []byte {
	switch v.kind {
	case kNull:
		return append(dst, "null"...)
	case kBool:
		return strconv.AppendBool(dst, v.b)
	case kInt, kFloat:
		return append(dst, v.text...)
	case kString:
		return appendString(dst, v.text)
	}
	list := v.arr.list()
	open, end := byte('{'), byte('}')
	if list {
		open, end = '[', ']'
	}
	dst = append(dst, open)
	for i, k := range v.arr.each() {
		if i > 0 {
			dst = append(dst, ',')
		}
		if !list {
			dst = append(appendString(dst, k), ':')
		}
		dst = v.arr.get(k).encode(dst)
	}
	return append(dst, end)
}

func appendString(dst []byte, s string) []byte {
	b, _ := json.Marshal(s) // a string always marshals
	return append(dst, b...)
}
