package cran

import (
	"errors"
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// CRAN on an endpoint with exposure rules (R-CRAN-026, R-EP-018, Q-CRAN-33): the rules narrow packages by their name as written and
// versions by globs over the version as R writes it and by a range of R's conditions without the name (`>= 1.2, < 2.0`, version.Range),
// all of which must hold in R's order. R has no pre-release and no tags. The decision point decides a package file by its name and
// version; every index and Meta/archive.rds keep only the files the view exposes (filter.go), so a name's newest admitted version is
// its entry.

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-CRAN-026): CRAN repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: package names and versions; R has no tags. Documents: every path that is no package file is an index, archive.rds or an
// archive's listing, which the view cuts (filter.go), so the decision point decides it on the repository (endpoints.md Q-EP-115).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, Documents: true}
}

// ValidateRange checks the range of a rule: R's conditions joined by ',', not empty, at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a validated range admits a version in R's order; a range that does not parse admits nothing, and neither does
// a string that is no R version.
func (exposure) InRange(v, expr string) bool {
	r, err := parseRange(expr)
	if err != nil {
		return false
	}
	ver, err := version.Parse(v)
	return err == nil && r.Holds(ver)
}

// parseRange reads a rule's range.
func parseRange(expr string) (version.Range, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not an R version range for an exposure rule: %s; write R's conditions without the package's name, "+
			"joined by commas, as >= 1.2, < 2.0, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return nil, fail("it is too long")
	case strings.TrimSpace(expr) == "":
		return nil, fail("it is empty")
	}
	r, err := version.ParseRange(expr)
	if err != nil {
		if e := (*version.Error)(nil); errors.As(err, &e) {
			return nil, fail(e.Reason)
		}
		return nil, fail("R does not read it")
	}
	return r, nil
}
