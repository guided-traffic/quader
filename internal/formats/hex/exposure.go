package hex

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/hex/hexver"
)

// Hex on an endpoint with exposure rules (R-HEX-025, R-EP-018, Q-HEX-37, Q-HEX-80): the rules narrow packages by their name as written
// and versions by globs and by a range, a requirement of mix.exs (`~> 1.2`, `>= 1.0.0 and < 2.0.0`, R-HEX-003) read by the order alone,
// as Mix's solver reads one: the rule's prereleases, not Elixir's allow_pre, decides whether a pre-release is exposed. The decision point
// decides a tarball and a documentation with the range and the view adapter's pre-release; every registry resource and the package's
// information keep only what the view exposes (readable, auth.go).

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 255 bytes, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-HEX-025): Hex repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: package names and versions; Hex has no tags. Documents: every path without a stored file is a document readable cuts to
// the view (names, versions, a Package, the package's information) or names no release (public_key, the installs file, users/me), so
// the decision point decides it on the repository (endpoints.md Q-EP-115).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, Documents: true}
}

// ValidateRange checks the range of a rule: a requirement as Hex reads one, not empty, at most 255 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version lies within the bounds of a validated range, a pre-release included; a range that does not parse
// admits nothing, and neither does a string that is no version.
func (exposure) InRange(v, expr string) bool {
	r, err := parseRange(expr)
	if err != nil {
		return false
	}
	ver, err := hexver.Parse(v)
	return err == nil && r.Match(ver, true)
}

// parseRange reads a rule's range.
func parseRange(expr string) (hexver.Requirement, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a Hex version requirement for an exposure rule: %s; write it as mix.exs does, as ~> 1.2 or "+
			">= 1.0.0 and < 2.0.0, at most %d bytes", expr, why, hexver.MaxRequirementBytes)
	}
	switch {
	case len(expr) > hexver.MaxRequirementBytes:
		return hexver.Requirement{}, fail("it is too long")
	case strings.TrimSpace(expr) == "":
		return hexver.Requirement{}, fail("it is empty")
	}
	r, err := hexver.ParseRequirement(expr)
	if err != nil {
		return hexver.Requirement{}, fail("Hex does not read it")
	}
	return r, nil
}
