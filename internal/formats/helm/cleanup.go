package helm

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/helm/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a chart version as Helm's library does for the cleanup rules (storage.md R-STOR-038, R-HELM-022): one line, the three
// numbers of the version (`v1.2` is 1, 2, 0), a pre-release in the numbers of its release, build metadata in its release's numbers too. A
// string that is no chart version has no line. No version is protected by the format.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	pv, err := version.Parse(v)
	if err != nil {
		return "", "", "", "", false
	}
	ma, mi, pa := pv.Numbers()
	return strconv.FormatUint(ma, 10), strconv.FormatUint(mi, 10), strconv.FormatUint(pa, 10), "", true
}
