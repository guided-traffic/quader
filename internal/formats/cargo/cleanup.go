package cargo

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a crate version for the cleanup rules (storage.md R-STOR-038, R-CARGO-024, Q-CARGO-58): one line, the three numbers
// of the SemVer version, a pre-release in the numbers of its release, build metadata ignored. A major of 0 stays major 0, as npm's: under
// it "not in the current major" keeps every 0.x of a crate whose newest release is 0.x, and "older patch of an older minor" keeps the
// newest of each older 0.<minor>, Cargo's unit of compatible versions there. A string that is no SemVer version has no line. No version
// is protected by the format.
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	v, err := semver.Parse(version)
	if err != nil {
		return "", "", "", "", false
	}
	return strconv.FormatUint(v.Major, 10), strconv.FormatUint(v.Minor, 10), strconv.FormatUint(v.Patch, 10), "", true
}
