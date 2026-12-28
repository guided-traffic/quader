package openwrtkeys

import (
	"encoding/hex"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
)

// TestR_APK_017_OpenWrtsKeysArePinned: the two key files of the preset openwrt parse as the upstream keys of a remote (R-APK-016), and
// each is the ECDSA P-256 key with the key id pinned here, which a v3 index's signature names (R-APK-008): 026c4bef… signs the indexes
// of 25.12.6 and 51137f08… those of the snapshots (measured on 2026-12-17, docs/developer/apk.md). A changed or added file fails until
// this list is updated with it: a key change of OpenWrt is a release of Quader (R-APK-017). Milliseconds, the embedded files only.
func TestR_APK_017_OpenWrtsKeysArePinned(t *testing.T) {
	want := []struct{ name, id string }{
		{"openwrt-25.12.pem", "026c4bef63b5dcffaf46115a5f610f76"},
		{"openwrt-snapshots.pem", "51137f08ad577844d5fcfffda85dfb2f"},
	}
	keys := Keys()
	if len(keys) != len(want) {
		t.Fatalf("%d key files, want %d", len(keys), len(want))
	}
	for i, k := range keys {
		parsed, err := adb.ParsePublicKeys(k.PEM)
		if err != nil || len(parsed) != 1 {
			t.Fatalf("%s: %d keys, %v", k.Name, len(parsed), err)
		}
		got := parsed[0]
		if k.Name != want[i].name || hex.EncodeToString(got.ID[:]) != want[i].id || got.Algorithm != adb.AlgorithmECDSA256 || got.Bits != 256 {
			t.Errorf("key %d = %s %x %s %d, want %s %s ECDSA P-256", i, k.Name, got.ID, got.Algorithm, got.Bits, want[i].name, want[i].id)
		}
	}
	all, err := adb.ParsePublicKeys([]byte(PEM()))
	if err != nil || len(all) != len(want) {
		t.Fatalf("the preset's apk.upstreamKeys hold %d keys (%v), want %d", len(all), err, len(want))
	}
}
