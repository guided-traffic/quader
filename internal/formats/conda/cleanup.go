package conda

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a conda version for the cleanup rules (storage.md R-STOR-038, R-CONDA-023, Q-CONDA-60): major, minor and patch are
// the leading numbers of the first three components after the epoch ("0" for one not written or one that starts with a letter, which
// conda reads as 0), so a pre-release ("1.0rc1") is in the numbers of its release. A version with an epoch starts a numbering of its own:
// its line is "epoch <n>", which the conditions compare only with the versions of the same epoch; a version without one is in the line
// "". A string that is no conda version has no line. No version is protected by the format.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	ver, err := version.Parse(v)
	if err != nil {
		return "", "", "", "", false
	}
	if e := ver.Epoch(); e != "0" {
		line = "epoch " + e
	}
	n := ver.Numbers(3)
	return n[0], n[1], n[2], line, true
}
