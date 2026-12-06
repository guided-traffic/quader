package main

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/token"
)

// TestR_AUTH_039_TheGeneratedValueIsAConnectorToken: quader admin scim token generate prints one value and nothing else, a
// service-account token (qdr_sat_, 57 characters, the checksum) that the declaration accepts, a new one each time, without a
// configuration or a database; an argument is refused with the usage. Milliseconds, no data.
func TestR_AUTH_039_TheGeneratedValueIsAConnectorToken(t *testing.T) {
	gen := func() string {
		t.Helper()
		var out strings.Builder
		if err := adminCmd([]string{"scim", "token", "generate"}, streams{stdin: strings.NewReader(""), stdout: &out, stderr: io.Discard}); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	a, b := gen(), gen()
	if !strings.HasSuffix(a, "\n") || strings.Count(a, "\n") != 1 {
		t.Fatalf("output %q is not one line", a)
	}
	v := strings.TrimSuffix(a, "\n")
	if _, err := token.ParseDeclaredSCIM(v); err != nil {
		t.Errorf("%s: the declaration refuses the value: %v", token.Hint(v), err)
	}
	if a == b {
		t.Error("two runs printed the same value")
	}
	if !strings.Contains(adminUsage, "scim token generate") {
		t.Error("the usage of quader admin does not list the SCIM command")
	}
	for _, args := range [][]string{{"scim", "token", "generate", "x"}, {"scim", "token"}, {"scim"}} {
		var u usageError
		if err := adminCmd(args, streams{stdout: io.Discard, stderr: io.Discard}); !errors.As(err, &u) {
			t.Errorf("%v: %v, want the usage", args, err)
		}
	}
}
