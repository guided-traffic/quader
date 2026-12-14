package maven

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven2/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a version for the cleanup rules (storage.md R-STOR-038, R-MVN-004, R-MVN-025): version.Line, the leaf a generic
// repository in the Maven 2 layout reads its versions with too (R-GENERIC-012). No version is protected by the format: a snapshot
// version is one version with all its builds (Q-MVN-14).
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	return version.Line(v)
}
