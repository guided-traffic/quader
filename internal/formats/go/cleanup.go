package gomod

import (
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

var _ formats.VersionLiner = (*Format)(nil)

// VersionLine reads a module version for the cleanup rules (storage.md R-STOR-038, R-GO-020): one line, the three numbers of the
// canonical version, a pre-release and a pseudo-version in the numbers of the version they precede, `+incompatible` in its version's. A
// module's major version 2 and up is another module path (`…/v2`), so the rules meet it as another package. A string that is no canonical
// version has no line. No version is protected by the format.
func (*Format) VersionLine(v string) (major, minor, patch, line string, ok bool) {
	if !version.Canonical(v) {
		return "", "", "", "", false
	}
	core, _, _ := strings.Cut(strings.TrimPrefix(v, "v"), "-")
	core, _, _ = strings.Cut(core, "+")
	parts := strings.SplitN(core, ".", 3)
	return parts[0], parts[1], parts[2], "", true
}
