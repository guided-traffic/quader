package alpinekeys

import (
	"encoding/hex"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/apk/adb"
)

// TestR_APK_017_AlpinesKeysArePinned: the 18 key files of the preset alpine parse as the upstream keys of a remote (R-APK-016), and each
// has the key id and the size pinned here, which a v3 index's signature names (R-APK-008). A changed or added file fails until this list
// is updated with it: a key change of Alpine is a release of Quader (R-APK-017). Milliseconds, the embedded files only.
func TestR_APK_017_AlpinesKeysArePinned(t *testing.T) {
	want := []struct {
		name, id string
		bits     int
	}{
		{"alpine-devel@lists.alpinelinux.org-4a6a0840.rsa.pub", "aae99e3a1bac4a0f2c648471ccde9d60", 2048},
		{"alpine-devel@lists.alpinelinux.org-5243ef4b.rsa.pub", "b7e02499841e3f245cb9eb0b87245f05", 2048},
		{"alpine-devel@lists.alpinelinux.org-524d27bb.rsa.pub", "f7bf22fde6526b3b22e0efa7fa06b198", 2048},
		{"alpine-devel@lists.alpinelinux.org-5261cecb.rsa.pub", "3fb240401e448521d265119e153c09b7", 2048},
		{"alpine-devel@lists.alpinelinux.org-58199dcc.rsa.pub", "c106c5d803ff9901f1c58f62be3a8794", 2048},
		{"alpine-devel@lists.alpinelinux.org-58cbb476.rsa.pub", "600f2232e89c7c29f114a8fc2da38d11", 2048},
		{"alpine-devel@lists.alpinelinux.org-58e4f17d.rsa.pub", "35fbedac2e98b6baf15d9e5086564c42", 2048},
		{"alpine-devel@lists.alpinelinux.org-5e69ca50.rsa.pub", "90cbea8262baedcaec91b1879c003d81", 2048},
		{"alpine-devel@lists.alpinelinux.org-60ac2099.rsa.pub", "1a76a2dc5ae8c840b296741093d53fc1", 2048},
		{"alpine-devel@lists.alpinelinux.org-6165ee59.rsa.pub", "884dc37d25fdee2937ae60ef45adbc37", 4096},
		{"alpine-devel@lists.alpinelinux.org-61666e3f.rsa.pub", "ea038f22b47bcf5b7b1f4b21d8351222", 4096},
		{"alpine-devel@lists.alpinelinux.org-616a9724.rsa.pub", "3f648176e69eb1189479f3949238c619", 4096},
		{"alpine-devel@lists.alpinelinux.org-616abc23.rsa.pub", "5a3abf92cb2acce7d286a59150cbf5f4", 4096},
		{"alpine-devel@lists.alpinelinux.org-616ac3bc.rsa.pub", "056903a931006af6aea1356196ed153a", 4096},
		{"alpine-devel@lists.alpinelinux.org-616adfeb.rsa.pub", "8dc8a6e9b4b5abfe4b7871fbae95e7c7", 4096},
		{"alpine-devel@lists.alpinelinux.org-616ae350.rsa.pub", "74fb1b08d3c8ee351d918a8958f87157", 4096},
		{"alpine-devel@lists.alpinelinux.org-616db30d.rsa.pub", "e67b0912a8ed91627cd660359d654ed7", 4096},
		{"alpine-devel@lists.alpinelinux.org-66ba20fe.rsa.pub", "96511251f16d70b1dad2a1bef7737806", 4096},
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
		if k.Name != want[i].name || hex.EncodeToString(got.ID[:]) != want[i].id || got.Bits != want[i].bits || got.Algorithm != adb.AlgorithmRSA {
			t.Errorf("key %d = %s %x %s %d, want %s %s RSA %d", i, k.Name, got.ID, got.Algorithm, got.Bits, want[i].name, want[i].id, want[i].bits)
		}
	}
	all, err := adb.ParsePublicKeys([]byte(PEM()))
	if err != nil || len(all) != len(want) {
		t.Fatalf("the preset's apk.upstreamKeys hold %d keys (%v), want %d", len(all), err, len(want))
	}
}
