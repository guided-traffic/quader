package deb

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_STOR_023_TheRestoreHandlerIsRegisteredAndChecksItsEntry: deb.package.restored is replayed (Q-STOR-777), and an entry that names
// no repository or no digest is skipped before a statement reads it.
func TestR_STOR_023_TheRestoreHandlerIsRegisteredAndChecksItsEntry(t *testing.T) {
	if h, ok := journal.HandlerFor(audit.EventDebPackageRestored); !ok || h.Domain != "deb" {
		t.Fatalf("handler = %+v, %v", h, ok)
	}
	for _, raw := range []string{
		`{"repository":0,"path":"pool/h/hello/hello_1.0-1_amd64.deb","sha256":"` + strings.Repeat("a", 64) + `"}`,
		`{"repository":7,"path":"pool/h/hello/hello_1.0-1_amd64.deb","sha256":"xyz"}`, `[]`,
	} {
		res, err := replayPackageRestored(context.Background(), nil, journal.Env{Now: time.Now()},
			journal.Object{V: 1, ID: "0197c2a4-1111-7000-8000-000000000003", At: time.Now(), Event: audit.EventDebPackageRestored, Entry: json.RawMessage(raw)})
		if err != nil || res.Outcome != journal.Skipped {
			t.Fatalf("%s: result %+v, error %v", raw, res, err)
		}
	}
}
