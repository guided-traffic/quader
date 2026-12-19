package composer

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/composer/semver"
)

// Composer on an endpoint with exposure rules (R-COMPOSER-027, R-EP-018, Q-COMPOSER-31): the rules narrow packages by their name in
// lower case and versions by globs over the normalized version (versionCanon: `1.2.0.0`, the form a rule's version is written in) and by
// a range, a constraint of R-COMPOSER-004 (`^1.2`, `>=1.0 <2.0`) matched as Composer's solver matches a version: the rule's prereleases, not the constraint's stability, decides whether a version of a
// stability below stable is exposed. The decision point decides an archive with the range and the view adapter's pre-release; a package's
// documents and the advisories keep only what the view exposes (filter.go). packages.json names no version.

// maxRangeBytes is the longest range a rule holds (R-EP-012, R-COMPOSER-027).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few constraints, read in microseconds.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-COMPOSER-027): Composer repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: package names and versions; Composer has no tags (R-COMPOSER-027).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true}
}

// ValidateRange checks the range of a rule: a constraint composer/semver reads, not empty, at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version, as written or normalized, meets a validated range; a range that does not parse admits nothing, and
// neither does a string that does not normalize.
func (exposure) InRange(v, expr string) bool {
	c, err := parseRange(expr)
	if err != nil {
		return false
	}
	n, err := semver.Normalize(v)
	return err == nil && semver.Satisfies(c, n)
}

// parseRange reads a rule's range.
func parseRange(expr string) (semver.Constraint, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a Composer version constraint for an exposure rule: %s; write it as composer.json does, as ^1.2 or "+
			">=1.0 <2.0, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return nil, fail("it is too long")
	case strings.TrimSpace(expr) == "":
		return nil, fail("it is empty")
	}
	c, err := semver.ParseConstraints(expr)
	if err != nil {
		return nil, fail("Composer does not read it")
	}
	return c, nil
}
