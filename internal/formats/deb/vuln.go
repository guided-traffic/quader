package deb

import (
	"errors"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/deb/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/deb/version"
	vmatch "github.com/guided-traffic/quader/internal/vuln/match"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-VULN-009, Q-DEB-26,
// Q-DEB-149): the scanning matches a stored package file against OSV's ecosystem Debian, whose entries name a source package in one
// release ("Debian:12", "openssl"). The adapter maps an entry to the key "<codename>/<source>" (advisorykey); the scanning's store maps a
// stored file to the keys of its source package in the releases of its suites with the same leaf. The order of versions is dpkg's.
var (
	_ formats.VulnerabilityAdapter = (*Format)(nil)
	_ vmatch.QualifiedAdapter      = (*Format)(nil)
)

// Ecosystem implements [formats.VulnerabilityAdapter]: OSV's ecosystem of Debian.
func (*Format) Ecosystem() string { return advisorykey.Ecosystem }

// AdvisoryName implements [formats.VulnerabilityAdapter]: an entry of the plain ecosystem "Debian" names no release, and a package is
// matched only in the release of its suite, so it is refused and counted as unevaluable. Debian's records name a release in every entry.
func (*Format) AdvisoryName(string) (string, bool) { return "", false }

// AdvisoryQualifiedName implements [vmatch.QualifiedAdapter]: an entry of "Debian:<number>" names the source package in that release,
// keyed "<codename>/<source>" ("Debian:12" and "openssl" are "bookworm/openssl"). A release the table does not know and a name outside
// the grammar of a package name are refused.
func (*Format) AdvisoryQualifiedName(qualifier, name string) (string, bool) {
	code, ok := advisorykey.ReleaseOf(qualifier)
	if !ok || !ValidPackage(name) {
		return "", false
	}
	return advisorykey.Key(code, name), true
}

// AdvisoryVersion implements [formats.VulnerabilityAdapter]: a version of an advisory is a source version as dpkg writes it, compared
// as it is; a string outside the grammar of R-DEB-002 is refused, and a range with such an event is not evaluable.
func (*Format) AdvisoryVersion(v string) (string, bool) {
	if !ValidVersion(v) {
		return "", false
	}
	return v, true
}

// CompareVersions implements [formats.VulnerabilityAdapter] with dpkg's order (epochs, "~" before everything, revisions).
func (*Format) CompareVersions(a, b string) (int, error) {
	if !ValidVersion(a) || !ValidVersion(b) {
		return 0, errNoVersion
	}
	return version.Compare(a, b), nil
}

var errNoVersion = errors.New("deb: not a Debian version")
