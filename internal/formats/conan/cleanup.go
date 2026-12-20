package conan

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a version as Quader names it (1.3.1, 1.3.1@acme/stable) for the cleanup rules (storage.md R-STOR-038, R-CONAN-027,
// Q-CONAN-65): the first three items of the main part, a pre-release and build metadata in their release's numbers, a number Conan's
// Version reads as a number written without leading zeros, a missing item "0". The numbers end at the first item that is no number of
// decimal digits (1.2.x is major 1, minor 2), and a version whose first item is none has no line: its order is a text's. The line is
// the user and the channel as a requirement writes them after its "@" ("acme/stable", "acme"); a version without them is the line "":
// Conan resolves a requirement only among versions of its own user and channel, so the conditions compare those alone. No version is
// protected by the format.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	ver, uc, _ := strings.Cut(v, "@")
	if _, err := refs.ParseVersionText("any", v); err != nil {
		return "", "", "", "", false
	}
	nums := [3]string{"0", "0", "0"}
	for i, item := range version.Parse(ver).Main() {
		if i == len(nums) {
			break
		}
		if !decimal(item) {
			if i == 0 {
				return "", "", "", "", false
			}
			break
		}
		if t := strings.TrimLeft(item, "0"); t != "" {
			nums[i] = t
		}
	}
	return nums[0], nums[1], nums[2], uc, true
}

// decimal reports a non-empty string of ASCII digits.
func decimal(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
