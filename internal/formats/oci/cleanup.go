package oci

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/oci/tagorder"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a tag as a release of a line when it looks like a semantic version (storage.md R-STOR-038, ADR-331, the owner's
// answer to O3 of W-82: only a reliable major and minor order is offered): a tag the tag order ranks as a version (Q-OCI-17) with two
// or three numbers, `v`? MAJOR.MINOR[.PATCH], and an optional suffix. A pre-release suffix (`-rc.1`, Q-OCI-270) keeps the tag in the
// line of its release; any other suffix is a variant and the tag's line (`1.25-alpine` is line `alpine`, major 1, minor 25), so that
// `1.24-alpine` is compared with the alpine tags and never with `1.25`. Every other tag has no line: a tag that is no version
// (`latest`, `sha-5ccfd1a`), a single number (`20`, a date `20240315`, whose next release would make every older one a past major) and
// four numbers or more. A cleanup rule removes the tag, which is the only file of its version; the manifest is removed by the untagged
// retention after its window (W-82 2.2).
func (*Format) VersionLine(tag string) (major, minor, patch, line string, ok bool) {
	v, isVersion := tagorder.Parse(tag)
	if !isVersion || !ValidTag(tag) || len(v.Numbers) < 2 || len(v.Numbers) > 3 {
		return "", "", "", "", false
	}
	num := func(i int) string {
		if i >= len(v.Numbers) || v.Numbers[i] == "" {
			return "0" // the tag order keeps a number without its leading zeros, so "0" is ""
		}
		return v.Numbers[i]
	}
	if v.Suffix != "" && !tagorder.Prerelease(tag) {
		line = v.Suffix
	}
	return num(0), num(1), num(2), line, true
}
