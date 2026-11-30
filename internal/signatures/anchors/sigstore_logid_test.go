package anchors

import (
	"os"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/root"
)

// TestR_SIG_015_ThePublicRootsLogsCarryTheIDsOfTheirKeys: the rule an own trust root is held to on save (a log's ID is the SHA-256 of its
// key) holds for every transparency and certificate transparency log of the public Sigstore root the release ships, so it refuses no
// root built the way Sigstore builds its own. Unit, milliseconds, the shipped trusted_root.json.
func TestR_SIG_015_ThePublicRootsLogsCarryTheIDsOfTheirKeys(t *testing.T) {
	b, err := os.ReadFile("../shipped/data/targets/trusted_root.json")
	if err != nil {
		t.Fatal(err)
	}
	tr, err := root.NewTrustedRootFromJSON(b)
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.RekorLogs()) == 0 || len(tr.CTLogs()) == 0 {
		t.Fatalf("the shipped root holds %d logs and %d certificate transparency logs", len(tr.RekorLogs()), len(tr.CTLogs()))
	}
	if err := logIDsMatch(tr); err != nil {
		t.Fatalf("the public root breaks the rule: %v", err)
	}
}
