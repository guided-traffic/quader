package conan

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/refs"
	"github.com/guided-traffic/quader/internal/formats/conan/version"
)

// Conan on an endpoint with exposure rules (R-CONAN-028, R-EP-018, Q-CONAN-36): the rules narrow packages by their name and versions by
// globs over the version as Quader names it (1.3.1, 1.3.1@acme/stable) and by a Conan range without brackets (`>=1.2 <2`, R-CONAN-004)
// over its version alone. The decision point decides a file with the range and the view adapter's pre-release; the search, a version's
// revisions and its latest, a recipe revision's binaries and every file below them keep only what the view exposes (readable,
// filter.go), on a local and a remote alike.

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-CONAN-028): Conan repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: package names and versions; Conan has no tags. Documents: every answer that is no file of a revision is a document
// readable cuts to the view (the search, the revisions, latest, a binary search) or names no package (ping, the user check), so the
// decision point decides it on the repository (endpoints.md Q-EP-115).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, Documents: true}
}

// ValidateRange checks the range of a rule: a Conan range without its brackets, not empty, at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a validated range takes a version: its version part, whatever its user and channel, by the range's conditions,
// a pre-release only where the range includes pre-releases (include_prerelease), as Conan resolves it. A range that does not parse
// admits nothing, and neither does a string that is no version of a reference.
func (exposure) InRange(v, expr string) bool {
	r, err := parseRange(expr)
	if err != nil {
		return false
	}
	ref, err := refs.ParseVersionText("any", v)
	return err == nil && r.Contains(version.Parse(ref.Version), version.ByRange)
}

// parseRange reads a rule's range.
func parseRange(expr string) (version.Range, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a Conan version range for an exposure rule: %s; write it as a recipe writes it inside the brackets, "+
			"as >=1.2 <2 or ~1.2, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return version.Range{}, fail("it is too long")
	case strings.TrimSpace(expr) == "":
		return version.Range{}, fail("it is empty")
	case strings.ContainsAny(expr, "[]"):
		return version.Range{}, fail("it is written without its brackets")
	}
	r, err := version.ParseRange(expr)
	if err != nil {
		return version.Range{}, fail("Conan does not read it")
	}
	return r, nil
}
