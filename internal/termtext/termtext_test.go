package termtext

import "testing"

func TestR_ARCH_001_ForeignTextStaysOnOneLineOfTheOutput(t *testing.T) {
	for in, want := range map[string]string{
		"":                       "",
		"db/items.copy.zst":      "db/items.copy.zst",
		"Grüße, 世界 (v1.0 \"x\")": "Grüße, 世界 (v1.0 \"x\")",
		"a\x1b[2Kb":              `"a\x1b[2Kb"`,
		"a\nmissing b":           `"a\nmissing b"`,
		"a\tb":                   `"a\tb"`,
		"a\u009bb":               `"a\u009bb"`,
		"a\u202eb":               `"a\u202eb"`,
		"a\x9bb":                 `"a\x9bb"`,
	} {
		if got := Quote(in); got != want {
			t.Errorf("Quote(%q) = %s, want %s", in, got, want)
		}
	}
}
