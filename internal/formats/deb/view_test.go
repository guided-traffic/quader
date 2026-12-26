package deb

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// TestR_DEB_3980_TheMetadataNamesTheScriptsOnceTheyAreRead: a version's metadata names its maintainer scripts, an empty list for a version
// without one, and has no member while they are not read of every file. Unit, microseconds.
func TestR_DEB_3980_TheMetadataNamesTheScriptsOnceTheyAreRead(t *testing.T) {
	for want, v := range map[string]rows.VersionView{
		`["postinst","prerm"]`: {Scripts: []string{"postinst", "prerm"}, ScriptsRead: true},
		`[]`:                   {ScriptsRead: true},
		`absent`:               {},
	} {
		got := "absent"
		if m, ok := metadataOf(v)["maintainerScripts"]; ok {
			b, err := json.Marshal(m)
			if err != nil {
				t.Fatal(err)
			}
			got = string(b)
		}
		if got != want {
			t.Errorf("%+v: %s, want %s", v, got, want)
		}
	}
}
