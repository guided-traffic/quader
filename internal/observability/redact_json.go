package observability

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
)

// ScrubJSON runs Scrub over every string value of a JSON document, at any depth, for a stored record that holds an error text or
// a detail from another system (R-OPS-013): an audit event's details, a backup run's error and report. The scrubber alone decides,
// on the decoded values, so it finds what a producer wrote as an escape too (Q-OPS-551). A document whose strings all stay is
// answered as it is; any other is encoded again, numbers keeping their text, keys as written and sorted, HTML not escaped. raw must
// be one valid JSON document or empty.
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
	case []any:
		for i, e := range x {
			if n, c := scrubValue(e); c {
				x[i], changed = n, true
			}
		}
	}
	return v, changed
}
