package rpm

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/advisorykey"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	vmatch "github.com/guided-traffic/quader/internal/vuln/match"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-RPM-027, Q-RPM-32,
// vulnerability-scanning.md R-VULN-009): a repository of Rocky Linux is matched against OSV's ecosystem `Rocky Linux`, one of AlmaLinux
// against `AlmaLinux`, one of openSUSE against `openSUSE`, by rpm.distribution or a remote's host, any other repository in none
// (formats.RepositoryEcosystems, ADR-714, Q-RPM-85340; H-4003).
// An entry names a binary package in a release ("Rocky Linux:9", "kernel-core"), one of openSUSE lists them; the adapter keys each
// "<release>/<name>" (advisorykey), and the evaluation keys a stored package by its release with the same leaf. The order of versions is
// rpm's, for Rocky Linux with an exception for the epoch (rockyAdapter).
var (
	_ formats.VulnerabilityAdapter = (*Format)(nil)
	_ formats.RepositoryEcosystems = (*Format)(nil)
	_ vmatch.BinariesAdapter       = (*Format)(nil)
	_ vmatch.NoticeAdapter         = (*Format)(nil)
	_ vmatch.EcosystemAdapter      = (*Format)(nil)
	_ vmatch.FixedShower           = rockyAdapter{}
	_ vmatch.ExactFix              = buildAdapter{}
	_ vmatch.ExactFix              = rockyAdapter{}
)

// Ecosystem implements [formats.VulnerabilityAdapter]: the first of [Format.Ecosystems].
func (*Format) Ecosystem() string { return advisorykey.RockyLinux }

// Ecosystems implements [formats.RepositoryEcosystems]: Rocky Linux, AlmaLinux and openSUSE.
func (*Format) Ecosystems() []string { return advisorykey.Ecosystems() }

// RepositoryEcosystem implements [formats.RepositoryEcosystems]: a local or a remote repository by the distribution its settings name, else
// a remote by its upstream's host (advisorykey.EcosystemOf); any other in none (H-4003). The members of a virtual repository decide for it.
func (*Format) RepositoryEcosystem(class formats.Class, upstreamURL string, document []byte) (ecosystem string, named bool) {
	if class == formats.Virtual {
		return "", false
	}
	distribution := SettingsOf(document).Distribution
	return advisorykey.EcosystemOf(distribution, upstreamURL), advisorykey.EcosystemOfDistribution(distribution) != ""
}

// AdvisoryName implements [formats.VulnerabilityAdapter]: an entry of the plain ecosystem names no release, and a package is matched
// only in its own release, so it is refused and counted as unevaluable. The distributions name a release in every entry.
func (*Format) AdvisoryName(string) (string, bool) { return "", false }

// AdvisoryQualifiedName implements [vmatch.QualifiedAdapter]: an entry of "Rocky Linux:9" names the package in release 9, keyed
// "9/<name>", one of "openSUSE:Leap 15.6" in Leap 15.6. A qualifier that is no release of advisorykey.ReleaseOf and a name outside the
// grammar of R-RPM-004 are refused.
func (*Format) AdvisoryQualifiedName(qualifier, name string) (string, bool) {
	release, ok := advisorykey.ReleaseOf(qualifier)
	if !ok || !rpmver.ValidName(name) {
		return "", false
	}
	return advisorykey.Key(release, name), true
}

// AdvisoryBinaries implements [vmatch.BinariesAdapter]: an entry of openSUSE names a source package and lists the update's binary
// packages, each with its version, in ecosystem_specific.binaries; the versions are read without an epoch, as the stored ones are compared
// (Q-RPM-13830, Q-RPM-13850). The other distributions' entries name the binary package itself.
func (*Format) AdvisoryBinaries(ecosystem string, specific []byte) ([]vmatch.Binary, bool) {
	if ecosystem != advisorykey.OpenSUSE {
		return nil, false
	}
	var entry struct {
		Binaries []map[string]string `json:"binaries"`
	}
	if len(specific) == 0 || json.Unmarshal(specific, &entry) != nil {
		return nil, true // an entry without a list names no binary package
	}
	var out []vmatch.Binary
	for _, packages := range entry.Binaries {
		for _, name := range slices.Sorted(maps.Keys(packages)) {
			out = append(out, vmatch.Binary{Name: name, Fixed: advisorykey.WithoutEpoch(packages[name])})
		}
	}
	return out, true
}

// IsNotice implements [vmatch.NoticeAdapter]: AlmaLinux's database holds its bug-fix (ALBA) and enhancement (ALEA) errata beside the security
// ones, and one that names no CVE states no vulnerability (Q-RPM-100120). One that names a CVE counts: it may be the only record of that CVE
// for the package. openSUSE's recommended and feature updates are no notices, since SUSE publishes in those classes what fixes a
// vulnerability.
func (*Format) IsNotice(ecosystem, id string, namesCVE bool) bool {
	return ecosystem == advisorykey.AlmaLinux && !namesCVE && (strings.HasPrefix(id, "ALBA-") || strings.HasPrefix(id, "ALEA-"))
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

// AdapterOf implements [vmatch.EcosystemAdapter]: Rocky Linux's records are compared in an order of their own, the others' in rpm's, and a
// fixed version of Rocky Linux and AlmaLinux is one build.
func (f *Format) AdapterOf(ecosystem string) vmatch.Adapter {
	switch ecosystem {
	case advisorykey.RockyLinux:
		return rockyAdapter{buildAdapter{f}}
	case advisorykey.AlmaLinux:
		return buildAdapter{f}
	}
	return f
}

// buildAdapter is the adapter of AlmaLinux. A record of AlmaLinux or Rocky Linux names each fixed build of a package by its whole <EVR>; one
// of a module names the builds of several streams or contexts, whose releases differ in a hash alone ("…+40428+64a2217e" and
// "…+40428+f1d2b26f" of perl-DBI), so one fixed build may stand below another (Q-RPM-100060).
type buildAdapter struct{ *Format }

// FixIsABuild implements [vmatch.ExactFix].
func (buildAdapter) FixIsABuild() bool { return true }

// rockyAdapter is the adapter of Rocky Linux. OSV's records of it name an epoch of two digits by its last digit (RLSA-2026:93925 says
// 2:9.11.36-18.el8_10 of bind, whose epoch is 32), so an epoch of two digits and its last digit count as equal, whichever of the two names
// which (Q-RPM-100050). Two epochs of the same length are compared in rpm's order.
//
// Three epochs that end alike, 2, 12 and 22, have no order among them here; a range of these records holds one fixed version and is asked
// about one stored version, so no three meet. The order is wrong for a name whose epoch rises by a multiple of ten within one release; none
// has.
type rockyAdapter struct{ buildAdapter }

// CompareVersions implements [formats.VulnerabilityAdapter] with the order of [rockyAdapter].
func (r rockyAdapter) CompareVersions(a, b string) (int, error) {
	if a == "" || b == "" {
		return 0, errNoVersion
	}
	return r.Format.CompareVersions(advisorykey.AlignEpoch(b, a), advisorykey.AlignEpoch(a, b))
}

// FixedFor implements [vmatch.FixedShower]: the fixed version with the stored package's epoch, which the clients know it by.
func (rockyAdapter) FixedFor(stored, fixed string) string {
	return advisorykey.AlignEpoch(stored, fixed)
}
