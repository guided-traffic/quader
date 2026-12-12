package pypi

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/pypi/pep440"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a PEP 440 version for the cleanup rules (storage.md R-STOR-038, R-PYPI-004): major, minor and patch are the first
// three release segments, a missing one "0"; a pre-, post- or development release and a local label are in the numbers of their release.
// An epoch starts a numbering of its own, so the versions of an epoch other than 0 are the line `<epoch>!` and are compared only with
// each other. A string that is no PEP 440 version has no line. No version is protected by the format (R-PYPI-023).
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	v, err := pep440.Parse(version)
	if err != nil {
		return "", "", "", "", false
	}
	r := append(v.Release(), "0", "0")
	if v.Epoch() != "0" {
		line = v.Epoch() + "!"
	}
	return r[0], r[1], r[2], line, true
}
