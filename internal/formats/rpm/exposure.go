package rpm

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
)

// RPM on an endpoint with exposure rules (R-RPM-029, R-EP-018): the rules narrow package names and versions, the `<EVR>` by globs and by
// a range of rpm's comparisons (Q-RPM-91); the metadata a local or a virtual repository serves there list only what the endpoint exposes,
// filtered from the root's published generation and signed with the repository's key (exposed.go, Q-RPM-93). A remote's metadata are
// its upstream's, signed by the upstream's key: an endpoint exposes a remote whole or not at all (Q-RPM-92).

// maxRangeBytes is the longest range a rule holds (R-EP-012).
const maxRangeBytes = 256

// comparator is one term of a range: an operator and an `<EVR>`.
type comparator struct {
	op  string
	evr rpmver.EVR
}

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few comparators, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-RPM-029): RPM repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// wholeRemote is why an endpoint exposes a remote whole (Q-RPM-92), the reason a rule that narrows one is refused with.
const wholeRemote = "a remote serves its upstream's metadata, signed by the upstream's key, which Quader cannot cut to a subset; " +
	"narrow the packages in a virtual repository over the remote, whose metadata Quader signs"

// Dimensions: package names and versions (Q-RPM-91); RPM has no tags, and an architecture is no dimension of R-EP-012. A remote is
// exposed whole (Q-RPM-92). Every path without a package is a root's metadata, cut to the view (Q-RPM-93), a key, or a file a local
// and a virtual repository answer 404 on an endpoint with rules: the attached documents and the other files of a tree.
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{
		Packages: true, Versions: true, Whole: map[formats.Class]string{formats.Remote: wholeRemote}, Documents: true,
	}
}

// ValidateRange checks the range of a rule: comparators `>`, `>=`, `<`, `<=` and `=`, each with an `<EVR>` (`[<epoch>:]<version>[-
// <release>]`), joined by single spaces (`>=1:1.2 <2.0-3`), at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version satisfies every comparator of a validated range in rpm's order; a range that does not parse admits
// nothing.
func (exposure) InRange(v, expr string) bool {
	cs, err := parseRange(expr)
	if err != nil {
		return false
	}
	evr := rpmver.ParseEVR(v)
	if evr.Version == "" {
		return false
	}
	for _, c := range cs {
		if !c.admits(evr) {
			return false
		}
	}
	return true
}

// admits compares a version with the comparator as rpm compares a dependency's version with a package's: the epoch (none is 0), then
// the version, then the release only when the comparator names one, so that `<2.0` holds no `2.0-1` and `=1.0` every release of 1.0.
func (c comparator) admits(v rpmver.EVR) bool {
	if c.evr.Release == "" {
		v.Release = ""
	}
	d := rpmver.CompareEVR(v, c.evr)
	switch c.op {
	case ">":
		return d > 0
	case ">=":
		return d >= 0
	case "<":
		return d < 0
	case "<=":
		return d <= 0
	}
	return d == 0
}

// parseRange reads a range into its comparators.
func parseRange(expr string) ([]comparator, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not an RPM version range: %s; write comparators >, >=, <, <= or = with an <EVR> "+
			"([<epoch>:]<version>[-<release>]), joined by single spaces, as >=1:1.2 <2.0-3, at most %d bytes", expr, why, maxRangeBytes)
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
		op := ""
		for _, o := range []string{">=", "<=", ">", "<", "="} {
			if strings.HasPrefix(t, o) {
				op = o
				break
			}
		}
		switch {
		case t == "":
			return nil, fail("two spaces or a space at an end")
		case op == "":
			return nil, fail(fmt.Sprintf("%q has no comparator", t))
		}
		evr, ok := parseTermEVR(t[len(op):])
		if !ok {
			return nil, fail(fmt.Sprintf("%q is no <EVR>", t[len(op):]))
		}
		out = append(out, comparator{op: op, evr: evr})
	}
	return out, nil
}

// parseTermEVR reads the `<EVR>` of a comparator: an epoch of digits before a colon, a version and a release of letters, digits and
// "._+~^" (R-RPM-004), the release after the one hyphen; the version is never empty, and a hyphen is never the last byte.
func parseTermEVR(s string) (rpmver.EVR, bool) {
	var e rpmver.EVR
	if i := strings.IndexByte(s, ':'); i >= 0 {
		if i == 0 || !allDigits(s[:i]) {
			return rpmver.EVR{}, false
		}
		e.Epoch, s = s[:i], s[i+1:]
	}
	e.Version, e.Release, _ = strings.Cut(s, "-")
	if !evrPart(e.Version) || strings.Contains(s, "-") && !evrPart(e.Release) {
		return rpmver.EVR{}, false
	}
	return e, true
}

// evrPart reports whether s is a non-empty version or release of R-RPM-004.
func evrPart(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		switch c := s[i]; {
		case alnum(c), c == '.', c == '_', c == '+', c == '~', c == '^':
		default:
			return false
		}
	}
	return true
}

func allDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}
