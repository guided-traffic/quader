package v1

import (
	"strings"
	"testing"
)

// TestR_OPS_017_ACellThatOpensWithALineFeedIsDefused: the guard of the three CSV exports (audit R-OPS-017, findings R-VULN-020, usage)
// prefixes a cell that opens with =, +, -, @, a tab, a carriage return or a line feed. A display name from the identity provider
// reaches the usage export through it with no check for control characters (oidc/claims.go keeps the claim as sent, cut to 256
// runes), so a cell may open with a line feed and a formula after it.
func TestR_OPS_017_ACellThatOpensWithALineFeedIsDefused(t *testing.T) {
	for _, in := range []string{"\n=HYPERLINK(\"https://example.com/\",\"open\")", "\n+1+1", "\n-1+1", "\n@SUM(1,1)"} {
		if got := csvSafe(in); !strings.HasPrefix(got, "'") {
			t.Errorf("csvSafe(%q) = %q, want the cell defused with a leading apostrophe", in, got)
		}
	}
}
