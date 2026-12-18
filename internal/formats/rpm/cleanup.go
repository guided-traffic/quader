package rpm

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads an <EVR> for the cleanup rules (storage.md R-STOR-038, R-RPM-028, Q-RPM-82): the leading numbers of its version,
// split at the dots, the release left to the order within a group, so the builds of one version (`5.14.0-503.el9`, `5.14.0-611.el9`) are
// one patch. An epoch is a line of its own, named by its number: rpm orders every version of a higher epoch above every version of a
// lower one, so the numbers compare only within an epoch. A version whose first part is no number (`git20240315`) has no line.
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	evr := rpmver.ParseEVR(version)
	parts := strings.SplitN(evr.Version, ".", 4)
	nums := [3]string{"0", "0", "0"}
	for i := 0; i < 3 && i < len(parts); i++ {
		d := leadingDigits(parts[i])
		if d == "" {
			if i == 0 {
				return "", "", "", "", false
			}
			break
		}
		if t := strings.TrimLeft(d, "0"); t != "" {
			nums[i] = t
		}
		if d != parts[i] {
			break // a component with more after its number (`0~rc1`) ends the numbers
		}
	}
	return nums[0], nums[1], nums[2], strings.TrimLeft(evr.Epoch, "0"), true
}

// leadingDigits are the decimal digits a string starts with.
func leadingDigits(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return s[:i]
}
