package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestR_TFP_007_ANullWithoutADefaultNeedsItsSentence: an integer that may be null and states no default takes 0 for null once
// zeroSentences says what the 0 means; without the sentence, or where 0 is a value of the member, the generator fails.
func TestR_TFP_007_ANullWithoutADefaultNeedsItsSentence(t *testing.T) {
	for _, c := range []struct{ member, rules, want, fails string }{
		{"maxArtifactBytes", "minimum: 1", `zeroIsNull: "` + "`0` is the system's bound", ""},
		{"maxArtifactBytes", "minimum: 0", "", "0 is a value of the member"},
		{"maxArtifactBytes", "minimum: 1, default: null", "nullable:", ""},
		{"maxOther", "minimum: 1", "", "zeroSentences has no sentence"},
	} {
		in := filepath.Join(t.TempDir(), "openapi.yaml")
		doc := `components: {schemas: {Repository: {properties: {class: {enum: [remote]}, remote: {type: object, properties: {limits: {type: object, ` +
			`properties: {` + c.member + `: {type: [integer, "null"], ` + c.rules + `}}}}}}}}}`
		if err := os.WriteFile(in, []byte(doc), 0o600); err != nil {
			t.Fatal(err)
		}
		out, err := generate(in)
		switch {
		case c.fails != "" && (err == nil || !strings.Contains(err.Error(), c.fails)):
			t.Errorf("%s {%s}: %v, want %q", c.member, c.rules, err, c.fails)
		case c.fails == "" && (err != nil || !strings.Contains(string(out), c.want)):
			t.Errorf("%s {%s}: %v\n%s\nwant %q", c.member, c.rules, err, out, c.want)
		}
	}
}
