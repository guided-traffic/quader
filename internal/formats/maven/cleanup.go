package maven

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/maven/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a version for the cleanup rules (storage.md R-STOR-038, R-MVN-004, R-MVN-025): one line, its leading numbers as
// major, minor and patch, each the digits of a dot-separated part up to the first other character (`4.3-SNAPSHOT` is 4, 3, 0;
// `1.0.0.RELEASE` 1, 0, 0; `2.0-rc1` 2, 0, 0), a number it does not write "0", a leading zero dropped. A pre-release and a snapshot
// version are in the numbers of the release they precede. A version that does not start with a number (`RELEASE`, `v1.0`) has no
// line. No version is protected by the format: a snapshot version is one version with all its builds (Q-MVN-14).
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	if version.Check(v) != nil {
		return "", "", "", "", false
	}
	nums := [3]string{"0", "0", "0"}
	rest := v
	for i := range nums {
		n := 0
		for n < len(rest) && rest[n] >= '0' && rest[n] <= '9' {
			n++
		}
		if n == 0 {
			if i == 0 {
				return "", "", "", "", false
			}
			break
		}
		if d := strings.TrimLeft(rest[:n], "0"); d != "" {
			nums[i] = d
		}
		if n == len(rest) || rest[n] != '.' {
			break
		}
		rest = rest[n+1:]
	}
	return nums[0], nums[1], nums[2], "", true
}
