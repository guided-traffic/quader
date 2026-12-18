package gomod

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/version"
)

// Go on an endpoint with exposure rules (R-GO-021, R-EP-018, Q-GO-20): the rules narrow module paths and canonical versions, the latter
// by globs and by a range of comparisons in the form of Go's version queries. The decision point decides a version's .info, .mod and .zip
// with the range below and the view adapter's pre-release (a pseudo-version is one); the documents keep only what the view exposes
// (readable, filter.go). The checksum database's answers that name no module are the repository's, not a module's (ofRepository,
// endpoints.md Q-EP-118); a lookup is its module's.

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// comparator is one term of a range: an operator and a canonical version.
type comparator struct{ op, v string }

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few comparators, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-GO-021): Go repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: module paths and versions; Go has no tags (R-GO-021). The relay's `supported`, `latest` and tiles are decided on the
// repository (Q-EP-118).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, RepositoryPaths: ofRepository}
}

// ValidateRange checks the range of a rule: comparators `>`, `>=`, `<`, `<=` and `=`, each with a canonical version, joined by single
// spaces (`>=v1.2.0 <v2.0.0`), at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a canonical version satisfies every comparator of a validated range; a range that does not parse admits
// nothing.
func (exposure) InRange(v, expr string) bool {
	cs, err := parseRange(expr)
	if err != nil || !version.Canonical(v) {
		return false
	}
	for _, c := range cs {
		d := version.Compare(v, c.v)
		var ok bool
		switch c.op {
		case ">":
			ok = d > 0
		case ">=":
			ok = d >= 0
		case "<":
			ok = d < 0
		case "<=":
			ok = d <= 0
		default:
			ok = d == 0
		}
		if !ok {
			return false
		}
	}
	return true
}

// parseRange reads a range into its comparators.
func parseRange(expr string) ([]comparator, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a Go version range: %s; write comparators >, >=, <, <= or = with a canonical version, joined by "+
			"single spaces, as >=v1.2.0 <v2.0.0, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return nil, fail("it is too long")
	case expr == "":
		return nil, fail("it is empty")
	}
	terms := strings.Split(expr, " ")
	out := make([]comparator, 0, len(terms))
	for _, t := range terms {
		var c comparator
		for _, op := range []string{">=", "<=", ">", "<", "="} {
			if rest, ok := strings.CutPrefix(t, op); ok {
				c = comparator{op: op, v: rest}
				break
			}
		}
		switch {
		case t == "":
			return nil, fail("two spaces or a space at an end")
		case c.op == "":
			return nil, fail(fmt.Sprintf("%q has no comparator", t))
		case !version.Canonical(c.v):
			return nil, fail(fmt.Sprintf("%q is no canonical version", c.v))
		}
		out = append(out, c)
	}
	return out, nil
}
