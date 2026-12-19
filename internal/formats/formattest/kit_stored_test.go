package formattest_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// storedFormat is the test format with a StoredPath of the test's own (formats.StoredPather).
type storedFormat struct {
	testformat.Format
	stored func(escaped string) (string, bool)
}

func (f storedFormat) StoredPath(escaped string) (string, bool) { return f.stored(escaped) }

// TestR_REPO_019_KitHoldsTheStoredPathToTheRequestsPackage: check 3 classifies a format's route examples through its own StoredPath, and
// through a virtual repository the handler of an example plans the package its stored path is in, as the explanation of the path reads it
// (repositories-and-proxy.md R-REPO-019, Q-REPO-689); a fixture that maps the examples again beside the format is refused. In process, the
// test format's examples, milliseconds.
func TestR_REPO_019_KitHoldsTheStoredPathToTheRequestsPackage(t *testing.T) {
	fx := sharedFixture()
	identity := storedFormat{Format: testformat.New(), stored: func(ex string) (string, bool) { return ex, true }}
	if got := checkMessages(identity, fx, formattest.CheckClassify); got != "" {
		t.Fatalf("the identity StoredPath is refused: %q", got)
	}

	// The document of left-pad read as the document of another package: the virtual handler merges left-pad's.
	other := storedFormat{Format: testformat.New(), stored: func(ex string) (string, bool) {
		if ex == "left-pad" {
			return "right-pad", true
		}
		return ex, true
	}}
	got := checkMessages(other, fx, formattest.CheckClassify)
	if !strings.Contains(got, `plans the path "left-pad" of the package "left-pad"`) || !strings.Contains(got, `"right-pad"`) {
		t.Fatalf("a StoredPath of another package than the handler plans passes: %q", got)
	}

	twice := fx
	twice.Canonical = func(ex string) (string, bool) { return ex, true }
	if got := checkMessages(identity, twice, formattest.CheckClassify); !strings.Contains(got, "maps them again") {
		t.Fatalf("a fixture that maps the examples beside the format's StoredPath passes: %q", got)
	}
}
