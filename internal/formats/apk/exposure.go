package apk

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
)

// apk on an endpoint with exposure rules (R-APK-025, R-EP-018): the rules narrow package names; the decision point decides a package
// file by the name its path names. Versions join, by globs and by a range of comparisons in apk's order (R-APK-005) written as Go's
// (go.md R-GO-021), when the indexes keep only what the endpoint exposes (Q-APK-29, package APK-3): an endpoint that hid a version
// whose index still named it would send apk to a 404. The range's syntax and order below are ready for that and tested now.

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// comparator is one term of a range: an operator and a version.
type comparator struct{ op, v string }

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few comparators, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-APK-025): apk repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: package names; versions with the indexes that filter them (Q-APK-29); apk has no tags.
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true}
}

// ValidateRange checks the range of a rule: comparators `>`, `>=`, `<`, `<=` and `=`, each with an apk version, joined by single spaces
// (`>=1.2.0-r0 <2`), at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version satisfies every comparator of a validated range in apk's order; a range that does not parse admits
// nothing.
func (exposure) InRange(v, expr string) bool {
	cs, err := parseRange(expr)
	if err != nil || !version.Valid(v) {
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
		return fmt.Errorf("%q is not an apk version range: %s; write comparators >, >=, <, <= or = with an apk version, joined by "+
			"single spaces, as >=1.2.0-r0 <2, at most %d bytes", expr, why, maxRangeBytes)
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
		case !version.Valid(c.v):
			return nil, fail(fmt.Sprintf("%q is no apk version", c.v))
		}
		out = append(out, c)
	}
	return out, nil
}
