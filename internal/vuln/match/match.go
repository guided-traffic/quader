// Package match evaluates stored versions against advisory ranges with a format's own version order
// (docs/spec/vulnerability-scanning.md R-VULN-009).
//
// It is a leaf. The format contract declares formats.VulnerabilityAdapter; this package declares [Adapter], the
// same method set, so that the matcher, the OSV decoder and the evaluation (which sit below internal/formats and
// cannot import it) take what a format implements by structural typing, and the format side never imports
// internal/vuln. A test of the composition root holds the two method sets equal.
package match

// MatcherVersion is the version of the matching rules (R-VULN-011 vuln.matcher_version). Any change of what [Affects]
// or the evaluation returns for the same input raises it: a sync run that finds vuln_source_state.matcher_version of an ecosystem lower
// than this constant requests the full evaluation of that ecosystem and stores the constant.
// 2 compares a version of versions[] by the format's order (Q-VULN-2530), 3 reads an epoch of Rocky Linux's records by its last digit
// (formats/rpm.md Q-RPM-100050), 4 keys AlmaLinux's module builds and takes a build a record names as fixed for fixed by it (Q-RPM-100060).
const MatcherVersion = 4

// Adapter is what the matcher needs of a format: its ecosystem, its normalization of advisory names and versions and its
// version order. It has the method set of formats.VulnerabilityAdapter (R-VULN-009).
type Adapter interface {
	// Ecosystem is the OSV ecosystem name of the format ("npm", "NuGet").
	Ecosystem() string
	// AdvisoryName normalizes a package name of an advisory as the format normalizes stored names; ok is false for a name
	// the format refuses.
	AdvisoryName(name string) (normalized string, ok bool)
	// AdvisoryVersion normalizes a version of an advisory as package_versions.version is normalized.
	AdvisoryVersion(v string) (normalized string, ok bool)
	// CompareVersions orders two normalized versions by the format's precedence (-1, 0, +1), a total order of the versions that
	// parse: 0 makes the two one version to an advisory, in a range and in a list. An error for a version that does not parse.
	CompareVersions(a, b string) (int, error)
}

// QualifiedAdapter is the optional part of an [Adapter] whose advisories name a package in a release of the ecosystem: OSV writes such
// an entry's ecosystem as "<Ecosystem>:<qualifier>" ("Debian:12"), and the package it names is the one of that release. The OSV decoder
// keeps such an entry under the name AdvisoryQualifiedName gives it, so that a stored version is matched only by the entries of its own
// release (formats/debian.md Q-DEB-149). An adapter without it takes the entries of its plain ecosystem only.
type QualifiedAdapter interface {
	Adapter
	// AdvisoryQualifiedName normalizes the name of an entry of the qualified ecosystem: ok is false for a qualifier the format knows no
	// release of, and for a name it refuses; the decoder leaves such an entry out.
	AdvisoryQualifiedName(qualifier, name string) (normalized string, ok bool)
}

// Binary is a binary package an advisory's entry lists beside the package it names, with the version the advisory fixes it in, both as
// the record writes them.
type Binary struct {
	Name, Fixed string
}

// BinariesAdapter is the optional part of a [QualifiedAdapter] one of whose ecosystems names a source package in an entry and lists the
// binary packages built from it, while a stored package is a binary one (openSUSE, formats/rpm.md Q-RPM-13830). The OSV decoder keeps
// each listed binary as an entry of its own, affected below its version, in place of the entry.
type BinariesAdapter interface {
	QualifiedAdapter
	// AdvisoryBinaries reads the binaries of an entry's ecosystem_specific, in a stable order; listed is false for an ecosystem whose
	// entries name the packages themselves.
	AdvisoryBinaries(ecosystem string, specific []byte) (binaries []Binary, listed bool)
}

// NoticeAdapter is the optional part of an [Adapter] one of whose sources publishes its other updates beside its security advisories, in
// the same records. The OSV decoder keeps such a record without its entries, so it affects nothing.
type NoticeAdapter interface {
	// IsNotice reports whether the ecosystem's record states no vulnerability, by its identifier and by whether it names a CVE as its
	// identifier, an alias, an upstream or a related one.
	IsNotice(ecosystem, id string, namesCVE bool) bool
}

// EcosystemAdapter is the optional part of the [Adapter] of a format with several ecosystems whose records are not all read alike. The
// evaluation takes the adapter of each ecosystem from it; the import keeps the format's own, so what is stored of a record does not depend
// on it.
type EcosystemAdapter interface {
	// AdapterOf returns the adapter the stored versions of the ecosystem are matched with.
	AdapterOf(ecosystem string) Adapter
}

// FixedShower is the optional part of an [Adapter] whose advisories may spell a fixed version otherwise than the format's clients do.
type FixedShower interface {
	// FixedFor returns the fixed version of an advisory as a finding of the stored version shows it, both normalized.
	FixedFor(stored, fixed string) string
}

// ExactFix is the optional part of an [Adapter] whose advisories name as a fixed version one build in full, its version and its release: a
// stored version equal to it in the adapter's order is that build. A record that names several fixed builds of a package, one of each
// variant it is built in, lists an entry for each, and the order between them says nothing of the fix.
type ExactFix interface {
	// FixIsABuild reports whether a version a record names as fixed is fixed by that record, whatever its other entries of the package say.
	FixIsABuild() bool
}

// Result is what [Affects] says about one stored version and one affected entry.
type Result struct {
	// Affected is true when the entry's versions[] hold the version or one equal to it in the format's order, the entry is an
	// every-version entry, or the version lies in one of its evaluable ranges.
	Affected bool
	// FixAvailable is true when the range that affects the version ends in a fixed event (R-VULN-012).
	FixAvailable bool
	// Unevaluable counts the ranges of the entry one of whose event versions does not parse: they match nothing and are
	// counted in quader_vuln_unevaluable_ranges_total (R-VULN-009).
	Unevaluable int
}
