package ollama

import (
	"testing"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/journal"
)

// TestR_OLL_020_TheReplayHandlersAreRegistered: the journal replays the deletion and the restore of a manifest through this package
// (R-OLL-020, storage.md R-STOR-023), so a backup restore withholds what a person deleted and serves again what a person restored.
func TestR_OLL_020_TheReplayHandlersAreRegistered(t *testing.T) {
	for _, ev := range []string{audit.EventOllamaManifestDeleted, audit.EventOllamaManifestRestored} {
		if h, ok := journal.HandlerFor(ev); !ok || h.Domain != "ollama" || h.Apply == nil {
			t.Errorf("%s: handler %+v, registered %v", ev, h, ok)
		}
	}
}
