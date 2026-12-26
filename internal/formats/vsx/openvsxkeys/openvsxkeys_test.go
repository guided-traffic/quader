package openvsxkeys

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
)

// TestR_VSX_016_OpenVSXsKeyIsPinned: the key of the preset open-vsx parses as the upstream keys of a remote and is the one open-vsx.org
// served on 2026-12-21, by its fingerprint. Unit, one key file of 113 bytes.
func TestR_VSX_016_OpenVSXsKeyIsPinned(t *testing.T) {
	keys, err := sigzip.ParseKeys([]byte(PEM()))
	if err != nil || len(keys) != 1 {
		t.Fatalf("%d keys, %v, want 1", len(keys), err)
	}
	const want = "ffd108d00f4dac32e52b358a3452e15fe09815607b9d74d7ea39a3db49d4b623"
	if got := keys[0].Fingerprint(); got != want {
		t.Errorf("fingerprint %s, want %s", got, want)
	}
}
