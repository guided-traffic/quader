package formats

import (
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_HEX_006_RegisterTakesKeysForRemotesOnlyOfAFormatWithTheClassRemote: SigningKeys.Remotes is refused of a format without the class
// remote, and it is what lets a format whose only class is remote declare keys at all (Q-HEX-4, ADR-835).
func TestR_HEX_006_RegisterTakesKeysForRemotesOnlyOfAFormatWithTheClassRemote(t *testing.T) {
	keys := func(remotes bool) *SigningKeys {
		return &SigningKeys{Kind: KeyKindRSA, Rotation: RotationAnnounce, Remotes: remotes}
	}
	withRemote := func(id string, classes ...Class) Descriptor {
		d := valid(id)
		d.Classes, d.Catalogue, d.VersionCanon = classes, testCatalogue, anyCanon{}
		d.PackageNames, d.Names = true, identity{}
		d.DownloadUnit = DownloadUnitFile
		return d
	}
	t.Run("R-HEX-006 Remotes of a format without the class remote", func(t *testing.T) {
		d := valid("keys-local")
		d.SigningKeys = keys(true)
		mustPanic(t, fake{d: d}, "has no remote class")
	})
	t.Run("R-HEX-006 keys of a format whose only class is remote, without Remotes", func(t *testing.T) {
		d := withRemote("keys-remote-only", Remote)
		d.SigningKeys = keys(false)
		mustPanic(t, fake{d: d, remote: stubRemote{}}, "neither a local nor a virtual class")
	})
	t.Run("R-HEX-006 Remotes of a format with the class remote registers", func(t *testing.T) {
		d := withRemote("keys-remotes", Local, Remote)
		d.SigningKeys = keys(true)
		registerForTest(t, fake{d: d, remote: stubRemote{}})
		got, ok := Lookup("keys-remotes")
		if !ok || got.Descriptor().SigningKeys == nil || !got.Descriptor().SigningKeys.Remotes {
			t.Fatalf("the registered declaration = %+v", got)
		}
		if e, ok := catalog.Default().Lookup("keys-remotes"); !ok || !e.Supports(Remote) {
			t.Fatalf("catalog entry = %+v", e)
		}
	})
	t.Run("R-HEX-006 Remotes of a format whose only class is remote registers", func(t *testing.T) {
		d := withRemote("keys-remotes-only", Remote)
		d.SigningKeys = keys(true)
		registerForTest(t, fake{d: d, remote: stubRemote{}})
	})
}
