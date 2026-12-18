package rpm

import (
	"errors"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	vmatch "github.com/guided-traffic/quader/internal/vuln/match"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-RPM-027, Q-RPM-32,
// vulnerability-scanning.md R-VULN-009): a remote of Rocky Linux is matched against OSV's ecosystem `Rocky Linux`, one of AlmaLinux
// against `AlmaLinux`, any other repository in none (formats.RepositoryEcosystems, ADR-714; H-4003). An entry names a binary package in a
// major release ("Rocky Linux:9", "kernel-core"); the adapter keys it "<major>/<name>" (advisorykey), and the evaluation keys a stored
// package by the major its release names with the same leaf. The order of versions is rpm's.
var (
	_ formats.VulnerabilityAdapter = (*Format)(nil)
	_ formats.RepositoryEcosystems = (*Format)(nil)
	_ vmatch.QualifiedAdapter      = (*Format)(nil)
)

// Ecosystem implements [formats.VulnerabilityAdapter]: the first of [Format.Ecosystems].
func (*Format) Ecosystem() string { return advisorykey.RockyLinux }

// Ecosystems implements [formats.RepositoryEcosystems]: Rocky Linux and AlmaLinux.
func (*Format) Ecosystems() []string { return advisorykey.Ecosystems() }

// RepositoryEcosystem implements [formats.RepositoryEcosystems]: a remote by its upstream's host, `Rocky Linux` for dl.rockylinux.org
// and `AlmaLinux` for repo.almalinux.org; a local repository and a remote of another host in none (H-4003).
func (*Format) RepositoryEcosystem(class formats.Class, upstreamURL string) string {
	if class != formats.Remote {
		return ""
	}
	return advisorykey.EcosystemOfUpstream(upstreamURL)
}

// AdvisoryName implements [formats.VulnerabilityAdapter]: an entry of the plain ecosystem names no release, and a package is matched
// only in the release its own release names, so it is refused and counted as unevaluable. Both distributions name a release in every
// entry.
func (*Format) AdvisoryName(string) (string, bool) { return "", false }

// AdvisoryQualifiedName implements [vmatch.QualifiedAdapter]: an entry of "Rocky Linux:9" names the binary package in release 9, keyed
// "9/<name>". A qualifier that is no major release and a name outside the grammar of R-RPM-004 are refused.
func (*Format) AdvisoryQualifiedName(qualifier, name string) (string, bool) {
	major, ok := advisorykey.ReleaseOf(qualifier)
	if !ok || !rpmver.ValidName(name) {
		return "", false
	}
	return advisorykey.Key(major, name), true
}

// AdvisoryVersion implements [formats.VulnerabilityAdapter]: an <EVR> in the canonical form of a stored version, the epoch written only
// when it is not 0, so Rocky Linux's "0:5.14.0-503.el9" and AlmaLinux's "5.14.0-503.el9" meet the stored "5.14.0-503.el9".
func (*Format) AdvisoryVersion(v string) (string, bool) { return versionCanon{}.Canonical(v) }

// CompareVersions implements [formats.VulnerabilityAdapter] with rpm's order of <EVR> (R-RPM-004).
func (*Format) CompareVersions(a, b string) (int, error) {
	if a == "" || b == "" {
		return 0, errNoVersion
	}
	return rpmver.CompareEVR(rpmver.ParseEVR(a), rpmver.ParseEVR(b)), nil
}

var errNoVersion = errors.New("rpm: not an RPM version")
