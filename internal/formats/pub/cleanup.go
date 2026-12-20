package pub

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a pub version for the cleanup rules (storage.md R-STOR-038, R-PUB-021): one line per package, the three numbers of
// MAJOR.MINOR.PATCH without leading zeros; a pre-release and a build count in their release's numbers (2.0.0-dev.1 and 2.0.0+1 are
// major 2, minor 0), ordered within the group by pub's order. Every valid version has a line; a string that is no version has none. No
// version is protected by the format.
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	v, err := pubver.Parse(version)
	if err != nil {
		return "", "", "", "", false
	}
	return strconv.FormatInt(v.Major, 10), strconv.FormatInt(v.Minor, 10), strconv.FormatInt(v.Patch, 10), "", true
}
