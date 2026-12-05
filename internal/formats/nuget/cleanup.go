package nuget

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a NuGet version as NuGet's SemVer 2 does (storage.md R-STOR-038, ADR-331): one line, the first three numbers of the
// version, a missing one "0"; a fourth number (the revision of `1.2.3.4`) sorts below the patch by the view adapter's order and makes no
// group of its own; a pre-release is in the numbers of its release. A string that is no NuGet version has no line.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	nv, err := version.Parse(v)
	if err != nil {
		return "", "", "", "", false
	}
	return strconv.Itoa(nv.Major()), strconv.Itoa(nv.Minor()), strconv.Itoa(nv.Patch()), "", true
}
