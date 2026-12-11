package observability

import (
	"bytes"
	"encoding/json"
)

// scrubTriggers are the substrings, lower-cased, without which Scrub changes nothing: a Quader token in either spelling, an Authorization value, the
// user information or query of an address, the path and query of a login, a handover, a CI provider's token.
var scrubTriggers = [][]byte{
	[]byte("qdr_"), []byte("hf_qdr"), []byte("bearer"), []byte("basic"), []byte("@"), []byte("?"), []byte("/auth/cli/"), []byte("id_token_hint"), []byte("andover"), []byte("eyjsaw5rijoi"),
	[]byte("ghu_"), []byte("gho_"), []byte("ghs_"), []byte("ghr_"), []byte("ghp_"), []byte("github_pat_"), []byte("glpat-"), []byte("atatt"),
}

// scrubTriggered reports whether raw holds a substring the scrubber acts on.
func scrubTriggered(raw []byte) bool {
	lower := bytes.ToLower(raw)
	for _, t := range scrubTriggers {
		if bytes.Contains(lower, t) {
			return true
		}
	}
	return false
}

// ScrubJSON runs Scrub over every string value of a JSON document, at any depth, for a stored record that holds an error text or
// a detail from another system (R-OPS-013): an audit event's details, a backup run's error and report. A document without a
// substring the scrubber acts on is answered as it is; any other is encoded again, numbers keeping their text, keys as written and
// sorted, HTML not escaped. raw must be valid JSON.
func ScrubJSON(raw []byte) ([]byte, error) {
	if len(raw) == 0 || !scrubTriggered(raw) {
		return raw, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(scrubValue(v)); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buf.Bytes()), nil
}

func scrubValue(v any) any {
	switch x := v.(type) {
	case string:
		return Scrub(x)
	case map[string]any:
		for k, e := range x {
			x[k] = scrubValue(e)
		}
	case []any:
		for i, e := range x {
			x[i] = scrubValue(e)
		}
	}
	return v
}
