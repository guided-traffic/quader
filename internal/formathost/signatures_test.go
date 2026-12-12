package formathost

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_SIG_080_ACandidatesPublisherStatementIsACompactObjectOfBoundedSize: the core keeps a detector's statement compact, keeps none as
// none, and drops a candidate whose statement is no JSON object or larger than formats.MaxSignaturePublisher. Unit, microseconds.
func TestR_SIG_080_ACandidatesPublisherStatementIsACompactObjectOfBoundedSize(t *testing.T) {
	if got, ok := publisherOf(nil); !ok || got != nil {
		t.Fatalf("none: %q %v", got, ok)
	}
	if got, ok := publisherOf([]byte("{ \"kind\": \"GitHub\",\n  \"repository\": \"acme/tools\" }")); !ok ||
		string(got) != `{"kind":"GitHub","repository":"acme/tools"}` {
		t.Fatalf("compact: %q %v", got, ok)
	}
	fill := strings.Repeat("x", formats.MaxSignaturePublisher-len(`{"k":""}`))
	if _, ok := publisherOf([]byte(`{"k":"` + fill + `"}`)); !ok {
		t.Fatal("a statement of exactly the bound was dropped")
	}
	for _, bad := range []string{`{"k":"` + fill + `x"}`, `"GitHub"`, `["GitHub"]`, `null`, `{"kind":`} {
		if _, ok := publisherOf([]byte(bad)); ok {
			t.Fatalf("%.40q was kept", bad)
		}
	}
}
