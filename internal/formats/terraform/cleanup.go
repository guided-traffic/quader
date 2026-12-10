package terraform

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/terraform/version"
)

var _ formats.VersionLiner = Format{}

// VersionLine reads a version as semantic versioning 2.0.0 does (storage.md R-STOR-038, ADR-331): one line, the three numbers as stored,
// a pre-release in the numbers of its release. A string that is no version has no line.
func (Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	sv, err := version.Parse(v)
	if err != nil {
		return "", "", "", "", false
	}
	return sv.Major, sv.Minor, sv.Patch, "", true
}
