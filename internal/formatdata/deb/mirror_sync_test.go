package deb

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/deb/rows"
)

// TestR_DEB_024_AMirrorKeepsTheFilesOfDesktopsAndCommandNotFound: per component the metadata and the commands of the named architectures,
// not of all, and the icons, which have no architecture. No I/O.
func TestR_DEB_024_AMirrorKeepsTheFilesOfDesktopsAndCommandNotFound(t *testing.T) {
	got := scopeExtras(rows.MirrorScope{Components: []string{"main", "universe"}, Architectures: []string{"amd64", "arm64"}})
	var want []string
	for _, c := range []string{"main", "universe"} {
		want = append(want,
			c+"/dep11/Components-amd64.yml", c+"/cnf/Commands-amd64", c+"/dep11/Components-arm64.yml", c+"/cnf/Commands-arm64",
			c+"/dep11/icons-48x48.tar", c+"/dep11/icons-48x48@2.tar", c+"/dep11/icons-64x64.tar", c+"/dep11/icons-64x64@2.tar",
			c+"/dep11/icons-128x128.tar", c+"/dep11/icons-128x128@2.tar")
	}
	if !slices.Equal(got, want) {
		t.Errorf("extras = %v, want %v", got, want)
	}
}
