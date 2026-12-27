package cargo

import (
	"fmt"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cargo/semver"
)

// Cargo on an endpoint with exposure rules (R-CARGO-025, R-EP-018, Q-CARGO-25, Q-CARGO-59): the rules narrow crates by their canonical
// name and versions by globs and by a range, a version requirement of R-CARGO-005 (`>=1.2, <2`, `^0.2`) read by the bounds of its
// comparators alone: the rule's prereleases, not Cargo's rule for a pre-release, decides whether a pre-release is exposed. The decision
// point decides a .crate with the range and the view adapter's pre-release; the index files and the search keep only what the view
// exposes (readable, filter.go). config.json, the owners and /me name no version.

// maxRangeBytes is the longest range a rule holds (R-EP-012, R-CARGO-025).
const maxRangeBytes = 256

// exposure is the format's exposure adapter. It keeps no memo: a range is at most 256 bytes of a few comparators, read in a microsecond.
type exposure struct{}

var _ formats.ExposureAdapter = exposure{}

// Exposure returns the format's exposure adapter (R-CARGO-025): Cargo repositories can be served on an endpoint with exposure rules.
func (*Format) Exposure() formats.ExposureAdapter { return exposure{} }

// Dimensions: crate names and versions, as published; Cargo has no tags (R-CARGO-025).
func (exposure) Dimensions() formats.ExposureDimensions {
	return formats.ExposureDimensions{Packages: true, Versions: true, VersionCanon: publishedVersion{}}
}

// publishedVersion is the form in which a rule names a version (Q-CARGO-60, Q-CARGO-13020): with its build metadata, as the index file and
// the path of the .crate carry it, where versionCanon, the form of the delivery rules, leaves it out.
type publishedVersion struct{}

// Canonical implements [catalog.VersionCanon].
func (publishedVersion) Canonical(v string) (string, bool) {
	p, err := semver.Parse(strings.TrimSpace(v))
	if err != nil {
		return "", false
	}
	return p.String(), true
}

// ValidateRange checks the range of a rule: a version requirement in Cargo's grammar, not empty, at most 256 bytes.
func (exposure) ValidateRange(expr string) error {
	_, err := parseRange(expr)
	return err
}

// InRange reports whether a version lies within the bounds of a validated range, a pre-release included; a range that does not parse
// admits nothing, and neither does a string that is no SemVer version.
func (exposure) InRange(v, expr string) bool {
	r, err := parseRange(expr)
	if err != nil {
		return false
	}
	ver, err := semver.Parse(v)
	return err == nil && r.Admits(ver)
}

// parseRange reads a rule's range.
func parseRange(expr string) (semver.Req, error) {
	fail := func(why string) error {
		return fmt.Errorf("%q is not a Cargo version requirement for an exposure rule: %s; write comparators as Cargo.toml does, as "+
			">=1.2, <2 or ^0.2, at most %d bytes", expr, why, maxRangeBytes)
	}
	switch {
	case len(expr) > maxRangeBytes:
		return semver.Req{}, fail("it is too long")
	case expr == "":
		return semver.Req{}, fail("it is empty")
	}
	r, err := semver.ParseReq(expr)
	if err != nil {
		return semver.Req{}, fail("Cargo does not read it")
	}
	return r, nil
}
