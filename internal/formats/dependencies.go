package formats

// DependencyRanges is the optional interface of a [Format] whose versions name dependencies on packages of the same format
// (api-and-ui.md R-API-086): implementing it declares that they do, and it reads a range as the format's client reads it in a
// dependency when it resolves one. The section "Used by" of a version's page marks with it which dependents ask for that version
// (Q-API-490); the API answers a format without it no dependents, and the filter dependsOn of the package list refuses it.
//
// RangeHolds reports whether the range rng, as a dependency of the format writes it ("" for none), holds the normalized version v:
//
//   - [RangeHolds] when the client would take v for the dependency, its own rule for a pre-release included (npm takes a pre-release
//     only where a comparator of the same release names one; NuGet only for a range with a pre-release bound; Ansible Galaxy only for
//     a requirement that pins exactly v);
//   - [RangeOutside] when the client reads the range and would not take v;
//   - [RangeUnknown] for a text the grammar does not read (an npm dist-tag such as `latest`, a git or file address, a malformed
//     requirement): it is never answered as outside.
//
// A format whose versions provide names others depend on (Debian's Provides) is asked with the version the providing version names for
// the name, and with v "" for a name it provides without a version: the format's own rule decides what such a name holds (Debian
// Policy 7.5: only a dependency without a version constraint). A format without provided names is never asked with v "".
//
// It is a constant of the format: it reads nothing but the two strings. A new format's cost is a method of a few lines over its range
// parser and the cases of its kit fixture (check 11, formattest.ViewFixture.Ranges); a format whose versions name no dependencies says
// why in formattest.ViewFixture.NoDependencies. [CapabilitiesOf] finds it; [Register] refuses it on a format without a package view.
type DependencyRanges interface {
	RangeHolds(rng, v string) RangeVerdict
}

// RangeVerdict is the answer of [DependencyRanges.RangeHolds].
type RangeVerdict uint8

// The verdicts; the zero value is RangeUnknown, so that an answer nobody gave is never "holds" or "outside".
const (
	RangeUnknown RangeVerdict = iota
	RangeHolds
	RangeOutside
)

// String is the verdict's word in the API (`holds` of PackageDependentRelation): yes, no or unknown.
func (v RangeVerdict) String() string {
	switch v {
	case RangeHolds:
		return "yes"
	case RangeOutside:
		return "no"
	}
	return "unknown"
}
