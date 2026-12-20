package pkgsign

import (
	"slices"
	"strings"
	"testing"
)

// TestR_CONAN_029_ThePluginsFile: the method and the provider as the plugin wrote them, a value of another kind as none, text cut to one
// short line, at most sixteen signatures of any number, and the files nobody reads. Under 300 KB, made here.
func TestR_CONAN_029_ThePluginsFile(t *testing.T) {
	many := `{"signatures": [` + strings.Repeat(`{"method": "m"},`, MaxSignatures) + `{"method": "m"}]}`
	for _, c := range []struct {
		name, data string
		want       []string
		total      int
	}{
		{"Conan's documented plugin", `{"signatures": [{"method": "openssl-dgst", "provider": "acme", "sign_artifacts": {"signature": "x.sig"}}]}`, []string{"openssl-dgst (acme)"}, 1},
		{"two signers", `{"signatures": [{"method": "sigstore", "provider": null}, {"provider": "acme"}]}`, []string{"sigstore", "acme"}, 2},
		{"names that are none", `{"signatures": [{"method": 7, "provider": ["a"]}]}`, []string{""}, 1},
		{"a name over lines", "{\"signatures\": [{\"method\": \"a\\n\\u0000 b\\u202e\", \"provider\": \"" + strings.Repeat("p", 100) + `"}]}`, []string{"a b (" + strings.Repeat("p", 63) + "…)"}, 1},
		{"more than are read", many, slices.Repeat([]string{"m"}, MaxSignatures), MaxSignatures + 1},
		{"no signature", `{}`, nil, 0},
	} {
		got, total, err := Parse([]byte(c.data))
		var names []string
		for _, s := range got {
			names = append(names, s.String())
		}
		if err != nil || total != c.total || !slices.Equal(names, c.want) {
			t.Errorf("%s: %q of %d, %v", c.name, names, total, err)
		}
	}
	for name, data := range map[string]string{
		"no JSON": "signed", "a list": "[]", "deep": `{"signatures": ` + strings.Repeat("[", 40) + strings.Repeat("]", 40) + "}",
		"many values": `{"x": [` + strings.Repeat("0,", 20_000) + "0]}", "long": `"` + strings.Repeat("x", MaxBytes) + `"`,
	} {
		if got, _, err := Parse([]byte(data)); err == nil {
			t.Errorf("%s is read as %v", name, got)
		}
	}
}
