package hex

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a release's version for the cleanup rules (storage.md R-STOR-038, R-HEX-024): one line per package, the three numbers
// of MAJOR.MINOR.PATCH, a pre-release in its release's numbers (2.0.0-rc.1 is major 2, minor 0), ordered within the group by Elixir's
// order. A string that is no version has none. No release is protected by the format; one a rule removes takes its documentation along
// (Cascade, R-HEX-013).
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	v, err := hexver.Parse(version)
	if err != nil {
		return "", "", "", "", false
	}
	return strconv.FormatUint(v.Major, 10), strconv.FormatUint(v.Minor, 10), strconv.FormatUint(v.Patch, 10), "", true
}
