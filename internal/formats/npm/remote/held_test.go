package remote

import (
	"encoding/json"
	"testing"
)

// TestR_NPM_026_WithHeldAddsWhatTheDocumentLacksAndKeepsTheRest: a held version the document lists keeps the document's entry, one it
// lacks is added with the cached digests where its manifest has none and its time, and a document that gains nothing is returned as
// it came (Q-REPO-494). Microseconds, documents of a few hundred bytes.
func TestR_NPM_026_WithHeldAddsWhatTheDocumentLacksAndKeepsTheRest(t *testing.T) {
	doc := []byte(`{"name":"evil","dist-tags":{"latest":"1.0.0"},"versions":{"1.0.0":{"name":"evil","version":"1.0.0","dist":{"integrity":"sha512-a"}}},"time":{"1.0.0":"2026-01-01T00:00:00.000Z"},"readme":"x"}`)
	same, err := WithHeld(doc, []Held{{Version: "1.0.0", Manifest: `{"name":"evil","version":"1.0.0","other":true}`}})
	if err != nil || string(same) != string(doc) {
		t.Fatalf("a document that lists every held version changed: %s, %v", same, err)
	}
	out, err := WithHeld(doc, []Held{
		{Version: "0.9.0", Manifest: `{"name":"evil","version":"0.9.0","dist":{"integrity":"sha512-own"}}`, Integrity: "sha512-blob", Shasum: "abc", Published: "2025-12-01T00:00:00.000Z"},
		{Version: "0.8.0", Manifest: `not json`},
	})
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Tags     map[string]string `json:"dist-tags"`
		Versions map[string]struct {
			Version string
			Other   bool
			Dist    struct{ Integrity, Shasum string }
		}
		Time   map[string]string
		Readme string
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	held := d.Versions["0.9.0"]
	if len(d.Versions) != 2 || held.Dist.Integrity != "sha512-own" || held.Dist.Shasum != "abc" || d.Time["0.9.0"] != "2025-12-01T00:00:00.000Z" ||
		d.Time["1.0.0"] != "2026-01-01T00:00:00.000Z" || d.Tags["latest"] != "1.0.0" || d.Readme != "x" || d.Versions["1.0.0"].Dist.Integrity != "sha512-a" {
		t.Errorf("%s", out)
	}
}
