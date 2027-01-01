package observability

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
)

// ScrubJSON runs Scrub over every string value and every member's name of a JSON document, at any depth, for a stored record that
// holds an error text or a detail from another system (R-OPS-013): an audit event's details, a backup run's error and report. The
// scrubber alone decides, on the decoded strings, so it finds what a producer wrote as an escape too (Q-OPS-551). A document whose
// strings all stay is answered as it is; any other is encoded again, numbers keeping their text, names sorted, HTML not escaped. raw
// must be one valid JSON document or empty.
func ScrubJSON(raw []byte) ([]byte, error) {
	if len(raw) == 0 {
		return raw, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the JSON document")
	}
	v, changed := scrubValue(v)
	if !changed {
		return raw, nil
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

// scrubValue scrubs every string of v in place and reports whether one changed.
func scrubValue(v any) (_ any, changed bool) {
	switch x := v.(type) {
	case string:
		s := Scrub(x)
		return s, s != x
	case map[string]any:
		for k, e := range x {
			if n, c := scrubValue(e); c {
				x[k], changed = n, true
			}
		}
		return x, scrubNames(x) || changed
	case []any:
		for i, e := range x {
			if n, c := scrubValue(e); c {
				x[i], changed = n, true
			}
		}
	}
	return v, changed
}

// scrubNames scrubs the names of the members of m in place and reports whether one changed. A name that stays keeps its place; of the
// others, in sorted order, one whose place is taken gets " (2)", " (3)" behind it, so no member is lost.
func scrubNames(m map[string]any) bool {
	type member struct {
		name  string
		value any
	}
	var hidden []member
	for k, v := range m {
		if Scrub(k) != k {
			hidden = append(hidden, member{k, v})
			delete(m, k)
		}
	}
	slices.SortFunc(hidden, func(a, b member) int { return strings.Compare(a.name, b.name) })
	last := map[string]int{} // the last number tried behind a name, so that many members of one name cost one try each
	for _, h := range hidden {
		name := Scrub(h.name)
		free := name
		for _, taken := m[free]; taken; _, taken = m[free] {
			last[name] = max(last[name], 1) + 1
			free = name + " (" + strconv.Itoa(last[name]) + ")"
		}
		m[free] = h.value
	}
	return len(hidden) > 0
}
