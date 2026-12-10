// Package advisorykey names what a Debian package is matched by against the advisories of OSV's ecosystem Debian
// (docs/spec/formats/debian.md Q-DEB-26, Q-DEB-149; vulnerability-scanning.md R-VULN-009).
//
// Debian's advisories (the Debian Security Tracker's DSA, DLA and CVE records as OSV publishes them) name a source package in one
// release: the entry's ecosystem is "Debian:12", its name "openssl", its versions source versions in dpkg's order. A stored package
// file is a binary package ("libssl3") with its Source field ("openssl (3.0.11-1)"), published into suites ("bookworm-security"). Both
// sides meet in one key, "<codename>/<source>" ("bookworm/openssl"), and the version of the key is the source version.
//
// It is a leaf: the format's adapter maps the advisory side with it, the scanning's store the stored side, so both spell one key.
package advisorykey

import (
	"slices"
	"strings"
)

// Ecosystem is OSV's name of Debian's advisory data; an entry of a release is "Debian:<number>".
const Ecosystem = "Debian"

// Release is one release of Debian with OSV data, by its number as OSV names it and its codename as a suite names it.
type Release struct {
	Number, Codename string
}

// releases are Debian's releases from 3.0 on, the first with an OSV ecosystem, and the two named after trixie. OSV names a release by
// its number; a suite by its codename. A release that is not here is not matched: its advisory entries are not imported, and a suite
// that names it names no release.
var releases = [...]Release{
	{"3.0", "woody"},
	{"3.1", "sarge"},
	{"4.0", "etch"},
	{"5.0", "lenny"},
	{"6.0", "squeeze"},
	{"7", "wheezy"},
	{"8", "jessie"},
	{"9", "stretch"},
	{"10", "buster"},
	{"11", "bullseye"},
	{"12", "bookworm"},
	{"13", "trixie"},
	{"14", "forky"},
	{"15", "duke"},
}

// Releases returns the releases the keys know, oldest first.
func Releases() []Release { return slices.Clone(releases[:]) }

// ReleaseOf returns the codename of the release an advisory entry's qualifier names: "12" is bookworm. false for a qualifier that names
// no release of the table.
func ReleaseOf(qualifier string) (string, bool) {
	for _, r := range releases {
		if r.Number == qualifier {
			return r.Codename, true
		}
	}
	return "", false
}

// SuiteRelease returns the codename of the release a suite stands for: the suite's name before its first "-" or "/", lower-cased
// ("bookworm", "bookworm-security", "bookworm-updates", "buster/updates"), the rule by which a suite's end of life is judged
// (vulnerability-scanning.md Q-VULN-340). false for a suite whose name is no codename of the table: an alias such as "stable" or
// "testing", which moves from release to release and in a repository of Quader is the operator's own name, "sid", an Ubuntu codename,
// and every name of the organisation's own.
func SuiteRelease(suite string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(suite))
	if i := strings.IndexAny(s, "-/"); i >= 0 {
		s = s[:i]
	}
	for _, r := range releases {
		if r.Codename == s {
			return s, true
		}
	}
	return "", false
}

// Source returns the source package and its version of a binary package: the Source field's name and the version in its parentheses
// ("openssl (3.0.11-1)"); without parentheses the binary's own version, and without the field the binary's own name and version, as
// dpkg reads a control file.
func Source(pkg, version, field string) (name, sourceVersion string) {
	field = strings.TrimSpace(field)
	if field == "" {
		return pkg, version
	}
	name, rest, _ := strings.Cut(field, " ")
	rest = strings.TrimSpace(rest)
	if v, ok := strings.CutPrefix(rest, "("); ok {
		if v, ok = strings.CutSuffix(v, ")"); ok && strings.TrimSpace(v) != "" {
			return name, strings.TrimSpace(v)
		}
	}
	return name, version
}

// Key is the name an advisory entry and a stored package meet in: "<codename>/<source>".
func Key(codename, source string) string { return codename + "/" + source }

// SplitKey returns the codename and the source package of a key; false for a name that is no key of a release of the table.
func SplitKey(key string) (codename, source string, ok bool) {
	codename, source, found := strings.Cut(key, "/")
	if !found || source == "" || !slices.ContainsFunc(releases[:], func(r Release) bool { return r.Codename == codename }) {
		return "", "", false
	}
	return codename, source, true
}

// Match is one key with the version that is compared under it.
type Match struct {
	Name, Version string
}

// Keys returns the keys of a stored binary package: its source package and source version in the release of every suite it is
// published in, each release once, in the order of the suites given. An empty result says that no suite names a release, and the
// package is not matched.
func Keys(pkg, version, sourceField string, suites []string) []Match {
	name, v := Source(pkg, version, sourceField)
	var out []Match
	for _, s := range suites {
		code, ok := SuiteRelease(s)
		if !ok {
			continue
		}
		m := Match{Name: Key(code, name), Version: v}
		if !slices.Contains(out, m) {
			out = append(out, m)
		}
	}
	return out
}

// Released reports whether any of the suites names a release: a package published only in suites that name none is not matched, which
// the report says by its own state (R-VULN-039 no_release).
func Released(suites []string) bool {
	for _, s := range suites {
		if _, ok := SuiteRelease(s); ok {
			return true
		}
	}
	return false
}
