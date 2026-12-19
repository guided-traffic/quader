package composer

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a Composer version for the cleanup rules (storage.md R-STOR-038, R-COMPOSER-026): a numbered version is in the
// package's one line with the first three of its four numbers, so 1.2.3.0 and 1.2.3.4 are patch 3 of minor 1.2 and a pre-release is in
// the numbers of its release; a dev branch is a line of its own, dev-<branch>, which no other version shares, since Composer orders a
// branch against no number. A string that does not normalize has no line. No version is protected by the format.
func (*Format) VersionLine(version string) (major, minor, patch, line string, ok bool) {
	n, err := semver.Normalize(version)
	if err != nil {
		return "", "", "", "", false
	}
	if semver.ParseStability(version) == semver.Dev {
		return "0", "0", "0", "dev-" + branchOf(version), true
	}
	nums, _, _ := strings.Cut(n, "-")
	parts := strings.SplitN(nums, ".", 4)
	if len(parts) < 3 {
		return "", "", "", "", false
	}
	for _, p := range parts[:3] {
		if !decimal(p) {
			return "", "", "", "", false
		}
	}
	return trimZeros(parts[0]), trimZeros(parts[1]), trimZeros(parts[2]), "", true
}

// branchOf is the branch a dev version names: main of dev-main, 2.x of 2.x-dev, in lower case.
func branchOf(version string) string {
	b := strings.ToLower(version)
	if s, ok := strings.CutPrefix(b, "dev-"); ok {
		return s
	}
	return strings.TrimSuffix(b, "-dev")
}

// decimal reports a non-empty string of decimal digits.
func decimal(s string) bool {
	if s == "" {
		return false
	}
	for i := range len(s) {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// trimZeros drops the leading zeros of a number, "0" for zero.
func trimZeros(s string) string {
	if t := strings.TrimLeft(s, "0"); t != "" {
		return t
	}
	return "0"
}
