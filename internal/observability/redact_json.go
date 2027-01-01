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
func ScrubJSON(raw []byte) ([]byte, error) { return defaultScrubber.JSON(raw) }

// ScrubbedJSON is a document whose producer passed it through [ScrubJSON], as an attribute of a log record: the audit writer's details.
// The logger passes its strings and its members' names through its own scrubber once more, which may know further query parameters, and
// judges no member by its name ([SensitiveKey]): the record holds every member the stored document holds. Any other document is a
// json.RawMessage, whose members are judged by their names too.
type ScrubbedJSON json.RawMessage

// JSON is [ScrubJSON] with the rules of s.
func (s *Scrubber) JSON(raw []byte) ([]byte, error) {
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
	v, changed := s.value(v)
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

// value scrubs every string of v in place and reports whether one changed.
func (s *Scrubber) value(v any) (_ any, changed bool) {
	switch x := v.(type) {
	case string:
		out := s.String(x)
		return out, out != x
	case map[string]any:
		for k, e := range x {
			if n, c := s.value(e); c {
				x[k], changed = n, true
			}
		}
		return x, s.names(x) || changed
	case []any:
		for i, e := range x {
			if n, c := s.value(e); c {
				x[i], changed = n, true
			}
		}
	}
	return v, changed
}

// names scrubs the names of the members of m in place and reports whether one changed. A name that stays keeps its place; of the
// others, in sorted order, one whose place is taken gets " (2)", " (3)" behind it, so no member is lost.
func (s *Scrubber) names(m map[string]any) bool {
	type member struct {
		name  string
		value any
	}
	var hidden []member
	for k, v := range m {
		if s.String(k) != k {
			hidden = append(hidden, member{k, v})
			delete(m, k)
		}
	}
	slices.SortFunc(hidden, func(a, b member) int { return strings.Compare(a.name, b.name) })
	last := map[string]int{} // the last number tried behind a name, so that many members of one name cost one try each
	for _, h := range hidden {
		name := s.String(h.name)
		free := name
		for _, taken := m[free]; taken; _, taken = m[free] {
			last[name] = max(last[name], 1) + 1
			free = name + " (" + strconv.Itoa(last[name]) + ")"
		}
		m[free] = h.value
	}
	return len(hidden) > 0
}
