package apk

import (
	"errors"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/version"
	vmatch "github.com/guided-traffic/quader/internal/vuln/match"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-APK-023, Q-APK-11, Q-APK-65,
// vulnerability-scanning.md R-VULN-009): its packages are matched against OSV's ecosystem Alpine, whose entries name a source package in
// one release branch ("Alpine:v3.25", "proftpd"). The adapter keys such an entry "<branch>/<origin>" (advisorykey); the scanning keys a
// stored package by the branch its path names and its origin with the same leaf. A remote of OpenWrt is in no ecosystem (H-4022). The
// order of versions is apk's (R-APK-005).
var (
	_ formats.VulnerabilityAdapter = (*Format)(nil)
	_ formats.RepositoryEcosystems = (*Format)(nil)
	_ vmatch.QualifiedAdapter      = (*Format)(nil)
)

// Ecosystem implements [formats.VulnerabilityAdapter]: OSV's ecosystem of Alpine.
func (*Format) Ecosystem() string { return advisorykey.Ecosystem }

// Ecosystems implements [formats.RepositoryEcosystems]: Alpine alone. The format names it so that a remote of OpenWrt is in none.
func (*Format) Ecosystems() []string { return []string{advisorykey.Ecosystem} }

// RepositoryEcosystem implements [formats.RepositoryEcosystems]: a remote of OpenWrt's hosts is in none, every other repository in Alpine,
// where the branch of a package's path decides whether it is matched (Q-APK-65, H-4021).
func (*Format) RepositoryEcosystem(class formats.Class, upstreamURL string, _ []byte) (ecosystem string, named bool) {
	if class == formats.Remote {
		return advisorykey.EcosystemOfUpstream(upstreamURL), false
	}
	return advisorykey.Ecosystem, false
}

// AdvisoryName implements [formats.VulnerabilityAdapter]: an entry of the plain ecosystem names no branch, and a package is matched only
// in the branch its path names, so it is refused and counted as unevaluable. Alpine's records name a branch in every entry.
func (*Format) AdvisoryName(string) (string, bool) { return "", false }

// AdvisoryQualifiedName implements [vmatch.QualifiedAdapter]: an entry of "Alpine:v3.25" names the source package in branch v3.25, keyed
// "v3.25/<name>". A qualifier that is no branch and a name outside the grammar of R-APK-005 are refused.
func (*Format) AdvisoryQualifiedName(qualifier, name string) (string, bool) {
	branch, ok := advisorykey.ReleaseOf(qualifier)
	if !ok || !apkfile.ValidName(name) {
		return "", false
	}
	return advisorykey.Key(branch, name), true
}

// AdvisoryVersion implements [formats.VulnerabilityAdapter]: an apk version is compared as written; a string outside the grammar of
// R-APK-005 is refused, and a range with such an event is not evaluable.
func (*Format) AdvisoryVersion(v string) (string, bool) {
	if !version.Valid(v) {
		return "", false
	}
	return v, true
}

// CompareVersions implements [formats.VulnerabilityAdapter] with apk's order (R-APK-005).
func (*Format) CompareVersions(a, b string) (int, error) {
	va, err := version.Parse(a)
	if err != nil {
		return 0, errNoVersion
	}
	vb, err := version.Parse(b)
	if err != nil {
		return 0, errNoVersion
	}
	return va.Compare(vb), nil
}

var errNoVersion = errors.New("apk: not an apk version")
