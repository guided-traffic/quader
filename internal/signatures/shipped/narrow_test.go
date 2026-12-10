package shipped

import (
	"encoding/json"
	"testing"
)

// edit decodes a document, lets change alter it and encodes it again with other spacing, so that only what change did differs.
func edit(t *testing.T, doc []byte, change func(m map[string]any)) []byte {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatal(err)
	}
	change(m)
	out, err := json.MarshalIndent(m, "", "\t")
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func entries(m map[string]any, list string) []any { l, _ := m[list].([]any); return l }

// TestR_SIG_066_ARefreshNarrowsOnlyWhereItTakesSomethingAway compares the release's trusted root and npm's keys (the documents a refresh
// replaces) with changed copies (R-SIG-066, R-SIG-017, Q-SIG-431): the same document written again, with its entries in another order,
// or with an entry added narrows nothing; an entry removed, a log's key replaced, a log given an end of its validity, a key of npm removed
// or given an earlier end, a changed media type, a new member beside the lists and a document that does not read narrow.
func TestR_SIG_066_ARefreshNarrowsOnlyWhereItTakesSomethingAway(t *testing.T) {
	rel := Release()
	root, keys := rel.TrustedRoot, rel.NPMKeys
	if len(entries(decode(t, root), "tlogs")) < 2 || len(entries(decode(t, keys), "keys")) < 2 {
		t.Fatal("the release's documents hold fewer than two logs or two npm keys")
	}
	firstTlog := func(m map[string]any) map[string]any { return entries(m, "tlogs")[0].(map[string]any) }
	for _, c := range []struct {
		name   string
		after  []byte
		narrow bool
	}{
		{"the same document written again", edit(t, root, func(map[string]any) {}), false},
		{"its logs in another order", edit(t, root, func(m map[string]any) {
			l := entries(m, "tlogs")
			l[0], l[1] = l[1], l[0]
		}), false},
		{"a log added", edit(t, root, func(m map[string]any) {
			m["tlogs"] = append(entries(m, "tlogs"), map[string]any{"baseUrl": "https://log2026-1.rekor.example", "logId": map[string]any{"keyId": "bmV3"}})
		}), false},
		{"a log removed", edit(t, root, func(m map[string]any) { m["tlogs"] = entries(m, "tlogs")[1:] }), true},
		{"a certificate authority removed", edit(t, root, func(m map[string]any) {
			m["certificateAuthorities"] = entries(m, "certificateAuthorities")[1:]
		}), true},
		{"a log's key replaced", edit(t, root, func(m map[string]any) {
			firstTlog(m)["publicKey"].(map[string]any)["rawBytes"] = "cmVwbGFjZWQ="
		}), true},
		{"a log given an end", edit(t, root, func(m map[string]any) {
			firstTlog(m)["publicKey"].(map[string]any)["validFor"].(map[string]any)["end"] = "2026-12-01T00:00:00Z"
		}), true},
		{"another media type", edit(t, root, func(m map[string]any) { m["mediaType"] = "application/vnd.dev.sigstore.trustedroot+json;version=0.2" }), true},
		{"a member beside the lists", edit(t, root, func(m map[string]any) { m["revoked"] = []any{"wNI9atQGlz+VWfO6LRygH4QUfY/8W4RFwiT5i5WRgB0="} }), true},
		{"a document that does not read", []byte("{"), true},
	} {
		if got := TrustedRootNarrows(root, c.after); got != c.narrow {
			t.Errorf("trusted root, %s: narrows %v, want %v", c.name, got, c.narrow)
		}
	}
	firstKey := func(m map[string]any) map[string]any { return entries(m, "keys")[0].(map[string]any) }
	for _, c := range []struct {
		name   string
		after  []byte
		narrow bool
	}{
		{"the same keys", edit(t, keys, func(map[string]any) {}), false},
		{"a key added", edit(t, keys, func(m map[string]any) {
			m["keys"] = append(entries(m, "keys"), map[string]any{"keyId": "SHA256:new", "keyUsage": "npm:signatures"})
		}), false},
		{"a key removed", edit(t, keys, func(m map[string]any) { m["keys"] = entries(m, "keys")[1:] }), true},
		{"a key's end moved earlier", edit(t, keys, func(m map[string]any) {
			firstKey(m)["publicKey"].(map[string]any)["validFor"].(map[string]any)["end"] = "2020-01-01T00:00:00.000Z"
		}), true},
	} {
		if got := NPMKeysNarrow(keys, c.after); got != c.narrow {
			t.Errorf("npm keys, %s: narrows %v, want %v", c.name, got, c.narrow)
		}
	}
}

func decode(t *testing.T, doc []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(doc, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
