package cran

import (
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads an R version for the cleanup rules (storage.md R-STOR-038, R-CRAN-025): one line per package, its first three numbers
// as major, minor and patch without leading zeros, a number it does not write "0" (1.0-2 is 1, 0, 2; 2.1 is 2, 1, 0), whatever separates
// them; a fourth number orders within its group by R's order, as every number does. Every version R reads has a line; a string that is no
// version has none. A rule removes a version with its source and every binary of it, which are the files of the one version.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	p, err := version.Parse(v)
	if err != nil {
		return "", "", "", "", false
	}
	parts := p.Parts()
	num := func(i int) string {
		if i < len(parts) {
			return strconv.FormatUint(uint64(parts[i]), 10)
		}
		return "0"
	}
	return num(0), num(1), num(2), "", true
}
