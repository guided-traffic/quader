package rubygems

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemver"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a gem version for the cleanup rules (storage.md R-STOR-038, R-GEMS-025): one line per gem, the first three numbers of
// its release (Gem::Version#release), a missing one "0"; a pre-release counts in its release's numbers (2.0.0.rc1 is major 2, minor 0),
// a fourth number orders within the group by RubyGems' order. A version's files of every platform are one version, so they age together.
// Every valid version begins with a number, so every one has a line; a string that is no version has none. No version is protected by
// the format.
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	v, err := gemver.Parse(version)
	if err != nil {
		return "", "", "", "", false
	}
	nums := [3]string{"0", "0", "0"}
	for i, s := range strings.SplitN(v.Release().String(), ".", 4) {
		if i == len(nums) {
			break
		}
		if s = strings.TrimLeft(s, "0"); s != "" {
			nums[i] = s
		}
	}
	return nums[0], nums[1], nums[2], "", true
}
