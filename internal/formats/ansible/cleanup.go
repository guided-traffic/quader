package ansible

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a collection's version as SemVer 2.0.0 does (storage.md R-STOR-038, ADR-331): one line, the three numbers of the
// version as written (a numeric part has no leading zero), a pre-release in the numbers of its release. A string that is no semantic
// version has no line.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	sv, err := version.Parse(v)
	if err != nil {
		return "", "", "", "", false
	}
	return sv.Major, sv.Minor, sv.Patch, "", true
}
