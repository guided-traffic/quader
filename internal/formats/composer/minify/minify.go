// Package minify is composer/metadata-minifier 1.0.1 (src/MetadataMinifier.php) over a stream of entries: a package's versions are
// minified and expanded one entry at a time, holding only the entry before, as R-COMPOSER-005 and Q-COMPOSER-3 ask of a metadata
// document. A leaf: it imports errs, internal/formats/untrusted and the standard library only.
//
// An entry is a version's package array, kept as its members in order with each value as JSON text. Values are compared as PHP's "!=="
// compares what json_decode(…, true) makes of them, so text that differs only in spelling is one value ("1e2" and "100.0", "\u0061" and
// "a", {"0": 1} and [1]) and an integer is never a float ("1" and "1.0").
package minify

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Unset is the value a minified entry gives a key the entry before had and this one lacks.
const Unset = "__unset"

// Member is one key of an entry and its value as JSON text.
type Member struct {
	Key   string
	Value json.RawMessage
}

// Entry is a version's package array: its members in their order.
type Entry []Member

// Get returns the value of key; it scans the members.
func (e Entry) Get(key string) (json.RawMessage, bool) {
	for _, m := range e {
		if m.Key == key {
			return m.Value, true
		}
	}
	return nil, false
}

// Size is the length of the entry's JSON text as AppendJSON writes it.
func (e Entry) Size() int {
	n := 2
	for i, m := range e {
		if i > 0 {
			n++
		}
		n += len(appendKey(nil, m.Key)) + 1 + len(m.Value)
	}
	return n
}

// AppendJSON appends the entry as a JSON object; an entry without members is "[]", as PHP's json_encode writes an empty array.
func (e Entry) AppendJSON(dst []byte) []byte {
	if len(e) == 0 {
		return append(dst, "[]"...)
	}
	dst = append(dst, '{')
	for i, m := range e {
		if i > 0 {
			dst = append(dst, ',')
		}
		dst = append(appendKey(dst, m.Key), ':')
		dst = append(dst, m.Value...)
	}
	return append(dst, '}')
}

func appendKey(dst []byte, key string) []byte {
	b, _ := json.Marshal(key) // a string always marshals
	return append(dst, b...)
}

// ordered is a PHP array of an entry's members with an index: "$a[$key] = $value" keeps a held key's place and puts a new key last,
// unset leaves a hole that the next compaction closes, so that neither costs more than a constant per member.
type ordered struct {
	slots []slot
	pos   map[string]int
	live  int
	text  int // the live members' keys, colons and values as AppendJSON writes them
}

type slot struct {
	Member
	key  int // the length of the key as JSON text
	dead bool
}

func newOrdered(e Entry) *ordered {
	o := &ordered{pos: make(map[string]int, len(e))}
	for _, m := range e {
		o.set(m.Key, m.Value)
	}
	return o
}

func (o *ordered) get(key string) (json.RawMessage, bool) {
	i, ok := o.pos[key]
	if !ok {
		return nil, false
	}
	return o.slots[i].Value, true
}

func (o *ordered) set(key string, v json.RawMessage) {
	if i, ok := o.pos[key]; ok {
		o.text += len(v) - len(o.slots[i].Value)
		o.slots[i].Value = v
		return
	}
	s := slot{Member: Member{Key: key, Value: v}, key: len(appendKey(nil, key))}
	o.pos[key] = len(o.slots)
	o.slots = append(o.slots, s)
	o.live++
	o.text += s.size()
}

func (o *ordered) unset(key string) {
	if i, ok := o.pos[key]; ok {
		o.slots[i].dead = true
		delete(o.pos, key)
		o.live--
		o.text -= o.slots[i].size()
	}
}

func (s slot) size() int { return s.key + 1 + len(s.Value) }

// size is Entry.Size of the live members, kept as they change.
func (o *ordered) size() int {
	if o.live == 0 {
		return 2
	}
	return o.text + o.live + 1 // the commas between the members and the braces
}

// compact closes the holes.
func (o *ordered) compact() {
	if len(o.slots) == o.live {
		return
	}
	n := 0
	for _, s := range o.slots {
		if !s.dead {
			o.slots[n], o.pos[s.Key] = s, n
			n++
		}
	}
	clear(o.slots[n:])
	o.slots = o.slots[:n]
}

// entry returns the live members in order.
func (o *ordered) entry() Entry {
	o.compact()
	e := make(Entry, len(o.slots))
	for i, s := range o.slots {
		e[i] = s.Member
	}
	return e
}

// Minifier is MetadataMinifier::minify, one entry at a time.
type Minifier struct {
	last *ordered
}

// Next returns the minified form of e, the next version of the list: the first entry, and an entry after one that holds no member (PHP's
// "!$lastKnownVersionData"), whole; any other only with the members whose key the entry before lacked or whose value differs from it, in
// e's order, then Unset for each key the entry before had and e lacks. A value that is the string Unset itself does not survive the
// expansion, as in the library.
func (m *Minifier) Next(e Entry) Entry {
	if m.last == nil || m.last.live == 0 {
		m.last = newOrdered(e)
		return e
	}
	var out Entry
	present := make(map[string]bool, len(e))
	for _, mem := range e {
		present[mem.Key] = true
		if prev, ok := m.last.get(mem.Key); !ok || !Identical(prev, mem.Value) {
			out = append(out, mem)
			m.last.set(mem.Key, mem.Value)
		}
	}
	unset := json.RawMessage(`"` + Unset + `"`)
	for _, s := range m.last.slots {
		if !s.dead && !present[s.Key] {
			out = append(out, Member{Key: s.Key, Value: unset})
			m.last.unset(s.Key)
		}
	}
	m.last.compact()
	return out
}

// Expander is MetadataMinifier::expand, one entry at a time.
type Expander struct {
	cur *ordered
	sum tally
}

// NewExpander returns an expander that holds each entry and the sum of the entries it expands to b's bounds.
func NewExpander(b Bounds) *Expander { return &Expander{sum: tally{b: b}} }

// Next returns the expanded form of d, the next minified entry: the first entry, and an entry after one that holds no member (PHP's
// "!$expandedVersion"), as it is; any other is the entry before with d's members set and those whose value is Unset removed. An entry
// that crosses a bound is TooLarge, refused before it is built.
func (x *Expander) Next(d Entry) (Entry, error) {
	if x.cur == nil || x.cur.live == 0 {
		x.cur = newOrdered(d)
	} else {
		for _, mem := range d {
			if isUnset(mem.Value) {
				x.cur.unset(mem.Key)
			} else {
				x.cur.set(mem.Key, mem.Value)
			}
		}
	}
	if err := x.sum.add(x.cur.live, x.cur.size()); err != nil {
		return nil, err
	}
	return x.cur.entry(), nil
}

// tally sums the entries of a list as expanded and holds each and their sum to the bounds.
type tally struct {
	b              Bounds
	members, bytes int
}

// add counts an entry of so many members and bytes before it is built.
func (t *tally) add(members, bytes int) error {
	if bytes > t.b.EntryBytes {
		return untrusted.TooLarge(fmt.Sprintf("a version's entry expands to more than %d bytes", t.b.EntryBytes),
			errs.WithBound(errs.BoundUpstreamEntryBytes, int64(t.b.EntryBytes), int64(bytes)))
	}
	t.members, t.bytes = t.members+members, t.bytes+bytes
	switch {
	case t.members > t.b.Members:
		return untrusted.TooLarge(fmt.Sprintf("its versions expand to more than %d members", t.b.Members),
			errs.WithBound(errs.BoundUpstreamDocumentValues, int64(t.b.Members), int64(t.members)))
	case t.bytes > t.b.Bytes:
		return untrusted.TooLarge(fmt.Sprintf("its versions expand to more than %d bytes", t.b.Bytes),
			errs.WithBound(errs.BoundUpstreamDocumentBytes, int64(t.b.Bytes), int64(t.bytes)))
	case t.b.Grow != nil:
		return t.b.Grow(members)
	}
	return nil
}

func isUnset(v json.RawMessage) bool {
	if bytes.Equal(v, []byte(`"__unset"`)) {
		return true
	}
	var s string
	return len(v) > 0 && v[0] == '"' && json.Unmarshal(v, &s) == nil && s == Unset
}

// Bounds are what ReadList holds a list to.
type Bounds struct {
	// Versions is the most entries a list may hold (R-COMPOSER-005: 20,000).
	Versions int
	// EntryBytes bounds an entry as read and as expanded.
	EntryBytes int
	// Members and Bytes bound the whole list as expanded: the sum of its entries' members and of their lengths as AppendJSON writes them. A
	// minified entry of a few bytes stands for all the members of the one before.
	Members, Bytes int
	// Grow, when set, is told the members of each expanded entry before it is built; its error ends the read and is returned as it is.
	Grow func(members int) error
	// Limits bound each entry's JSON (JSONDepth, JSONMembers).
	Limits untrusted.Limits
}

// ReadList reads a JSON array of entries from dec, whose next token is the array's "[", and calls visit with each entry, expanded when
// minified is true, before it reads the next. The reader under dec bounds the document; ReadList bounds the count, each entry, its
// expansion and the sum of the expansions. A bound of zero refuses every entry. An entry is a JSON object, or "[]" for one with no member; a value of any other kind, text that is not UTF-8 and JSON that
// does not decode are Refused; a crossed bound is TooLarge. A key the object names twice holds the later value in the earlier place, as
// json_decode does.
func ReadList(dec *json.Decoder, minified bool, b Bounds, visit func(Entry) error) error {
	if err := delim(dec, '['); err != nil {
		return err
	}
	x := NewExpander(b)
	for n := 0; dec.More(); n++ {
		if n == b.Versions {
			return untrusted.TooLarge(fmt.Sprintf("the list holds more than %d versions", b.Versions),
				errs.WithBound(errs.BoundUpstreamListEntries, int64(b.Versions), int64(b.Versions)+1))
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return refusedJSON(err)
		}
		if len(raw) > b.EntryBytes {
			return untrusted.TooLarge(fmt.Sprintf("a version's entry is longer than %d bytes", b.EntryBytes),
				errs.WithBound(errs.BoundUpstreamEntryBytes, int64(b.EntryBytes), int64(len(raw))))
		}
		e, err := ParseEntry(raw, b.Limits)
		if err != nil {
			return err
		}
		if minified {
			e, err = x.Next(e)
		} else {
			err = x.sum.add(len(e), e.Size())
		}
		if err != nil {
			return err
		}
		if err := visit(e); err != nil {
			return err
		}
	}
	return delim(dec, ']')
}

func delim(dec *json.Decoder, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return refusedJSON(err)
	}
	if d, ok := tok.(json.Delim); !ok || d != want {
		return untrusted.Refused(fmt.Sprintf("the list of versions is not a JSON array (%v where %q belongs)", tok, string(want)))
	}
	return nil
}

func refusedJSON(err error) error {
	if untrusted.IsTooLarge(err) || untrusted.IsRefused(err) {
		return err
	}
	if errors.Is(err, io.EOF) {
		err = io.ErrUnexpectedEOF
	}
	return untrusted.Refused("the list of versions is not valid JSON: " + err.Error())
}

// ParseEntry reads one entry from its JSON text, within l's depth and member bounds; its values keep their text, compacted.
func ParseEntry(raw []byte, l untrusted.Limits) (Entry, error) {
	if !utf8.Valid(raw) {
		return nil, untrusted.Refused("a version's entry is not UTF-8")
	}
	if err := untrusted.CheckJSON(raw, l); err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	tok, err := dec.Token()
	if err != nil {
		return nil, refusedJSON(err)
	}
	switch tok {
	case json.Delim('['):
		if dec.More() {
			return nil, untrusted.Refused("a version's entry is a JSON array, not an object")
		}
		return Entry{}, trailing(dec, ']')
	case json.Delim('{'):
	default:
		return nil, untrusted.Refused("a version's entry is not a JSON object")
	}
	o := newOrdered(nil)
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, refusedJSON(err)
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, refusedJSON(err)
		}
		var buf bytes.Buffer
		if err := json.Compact(&buf, v); err != nil {
			return nil, refusedJSON(err)
		}
		o.set(tok.(string), bytes.Clone(buf.Bytes())) // a Buffer's own array is 64 bytes and more
	}
	return o.entry(), trailing(dec, '}')
}

func trailing(dec *json.Decoder, end json.Delim) error {
	if err := delim(dec, end); err != nil {
		return err
	}
	if _, err := dec.Token(); err != io.EOF {
		return untrusted.Refused("a version's entry holds data after its value")
	}
	return nil
}

// Identical is PHP's "===" over what json_decode(…, true) makes of two JSON values: equal text is identical; otherwise both are read
// into PHP's values and compared. Text that does not decode is identical to nothing but itself.
func Identical(a, b json.RawMessage) bool {
	if bytes.Equal(a, b) {
		return true
	}
	ca, ok := canonical(a)
	if !ok {
		return false
	}
	cb, ok := canonical(b)
	return ok && ca == cb
}

// canonical writes a JSON value as PHP holds it after json_decode(…, true), so that two values are identical exactly when their
// canonical forms are equal: a number without ".", "e" or "E" is an integer unless it overflows 64 bits, which makes it a float; an
// object's key that is a decimal integer in canonical form is an integer key, so {"0": 1} is the list [1]; a key named twice keeps its
// first place and its last value.
func canonical(raw []byte) (string, bool) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var sb strings.Builder
	if err := writeValue(dec, &sb); err != nil {
		return "", false
	}
	if _, err := dec.Token(); err != io.EOF {
		return "", false
	}
	return sb.String(), true
}

func writeValue(dec *json.Decoder, sb *strings.Builder) error {
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	switch t := tok.(type) {
	case nil:
		sb.WriteString("N;")
	case bool:
		if t {
			sb.WriteString("b:1;")
		} else {
			sb.WriteString("b:0;")
		}
	case json.Number:
		sb.WriteString(number(string(t)))
	case string:
		writeString(sb, "s", t)
	case json.Delim:
		return writeArray(dec, sb, t)
	}
	return nil
}

func writeString(sb *strings.Builder, tag, s string) {
	sb.WriteString(tag)
	sb.WriteString(strconv.Itoa(len(s)))
	sb.WriteByte(':')
	sb.WriteString(s)
	sb.WriteByte(';')
}

// number is PHP's reading of a JSON number: an integer when it has no fraction and no exponent and fits 64 bits, else a float.
func number(s string) string {
	if !strings.ContainsAny(s, ".eE") {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return "i:" + strconv.FormatInt(i, 10) + ";"
		}
	}
	f, _ := strconv.ParseFloat(s, 64) // a value past the float range is ±Inf, as PHP's zend_strtod gives
	if f == 0 {
		f = 0 // -0.0 === 0.0
	}
	return "d:" + strconv.FormatFloat(f, 'g', -1, 64) + ";"
}

type element struct{ key, value string }

func writeArray(dec *json.Decoder, sb *strings.Builder, open json.Delim) error {
	var elems []element
	pos := map[string]int{}
	for i := 0; dec.More(); i++ {
		key := "i:" + strconv.Itoa(i) + ";"
		if open == '{' {
			tok, err := dec.Token()
			if err != nil {
				return err
			}
			key = arrayKey(tok.(string))
		}
		var v strings.Builder
		if err := writeValue(dec, &v); err != nil {
			return err
		}
		if j, ok := pos[key]; ok {
			elems[j].value = v.String()
			continue
		}
		pos[key] = len(elems)
		elems = append(elems, element{key, v.String()})
	}
	if _, err := dec.Token(); err != nil {
		return err
	}
	sb.WriteString("a:" + strconv.Itoa(len(elems)) + ":{")
	for _, e := range elems {
		sb.WriteString(e.key)
		sb.WriteString(e.value)
	}
	sb.WriteByte('}')
	return nil
}

// arrayKey is PHP's key of an array element named by a string: a decimal integer in canonical form ("0", "-5", not "05" or "-0") that
// fits 64 bits is an integer key.
func arrayKey(s string) string {
	digits := strings.TrimPrefix(s, "-")
	if digits != "" && (digits == "0" && len(s) == 1 || digits[0] != '0') && strings.Trim(digits, "0123456789") == "" {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return "i:" + strconv.FormatInt(i, 10) + ";"
		}
	}
	var sb strings.Builder
	writeString(&sb, "s", s)
	return sb.String()
}
