package osvstub

import (
	"sort"
	"strings"
)

// The names, identifiers and versions of the fixture, for the tests of the packages that use the stub.
const (
	// NPM test packages (published by the test through the npm test upstream's control API or a repository).
	NPMVuln        = "quader-test-vuln"        // 1.0.0 affected, 1.0.1 fixed, CVSS 3.1 (7.5, high)
	NPMMal         = "quader-test-mal"         // 1.0.0 malicious (MAL-2026-1234)
	NPMLate        = "quader-test-late"        // 2.0.0 affected once the toggle ToggleLate is on
	NPMAlias       = "quader-test-alias"       // GHSA-aaaa-bbbb-cccc and CVE-2026-0001, 2.0.0 affected, 2.1.0 fixed
	NPMCVSS        = "quader-test-cvss"        // CVSS 4.0 and 3.1 vectors, 1.0.0 affected, 1.0.1 fixed
	NPMQualitative = "quader-test-qualitative" // database_specific.severity MODERATE only
	NPMNoSeverity  = "quader-test-nosev"       // no severity at all
	NPMBadRange    = "quader-test-badrange"    // fixed: "not-a-version"
	NPMList        = "quader-test-list"        // versions[] only: 1.0.0, 1.2.0
	NPMWithdrawn   = "quader-test-withdrawn"   // a withdrawn record
	NPMAcmeUI      = "@acme/ui"                // a MAL- record, as the claimed internal name
	NPMLeftPad     = "left-pad"                // last_affected 1.3.0 (the npm test upstream's own advisory is <=1.3.0)

	// NuGet test packages: names and versions of the NuGet test upstream's default corpus.
	NuGetHigh   = "Newtonsoft.Json"     // 13.0.1 affected (high), 13.0.3 fixed
	NuGetMal    = "Contoso.Json.Codecs" // 1.0.0 malicious (MAL-2026-1301)
	NuGetMedium = "Contoso.Util"        // 2.0.0 affected (medium, last_affected)
	NuGetLate   = "Contoso.Util"        // 2.1.0 affected once ToggleLate is on

	// The Debian test source package: an entry of Debian 12 (bookworm), the release a test suite names (formats/debian.md Q-DEB-149).
	DebianSource = "quader-test-src" // 1.0-1 affected, 1.0-2 fixed, in Debian:12

	// The PyPI test project, as an advisory names it (formats/pypi.md R-PYPI-023): Quader matches it as quader-test-pyvuln.
	PyPIVuln = "Quader_Test.PyVuln" // 1.0 affected, 1.0.1 fixed

	// The Go test module, as an advisory names it: by its module path, its versions without the leading v (formats/go.md R-GO-020).
	GoVuln = "example.com/quader-test/govuln" // v1.0.0 affected, v1.0.1 fixed

	// The Maven test artifact, as an advisory names it: `groupId:artifactId` (formats/maven.md R-MVN-023).
	MavenVuln = "org.example.quadertest:mvnvuln" // 1.0 affected, 1.0.1 fixed

	// The Cargo test crate, as an advisory names it: crates.io's spelling, which Quader matches as quader_test_cratevuln
	// (formats/cargo.md R-CARGO-024).
	CrateVuln = "Quader-Test-Cratevuln" // 1.0.0 affected, 1.0.1 fixed

	// The RPM test package: an entry of Rocky Linux 9 and one of AlmaLinux 9, the releases their records name (formats/rpm.md
	// R-RPM-027).
	RPMVuln = "quader-test-rpm" // 1.0-1.el9 affected, 1.0-2.el9 fixed

	// The openSUSE test packages: a record of Leap 15.6 names the source package and lists the binaries of its update (formats/rpm.md
	// Q-RPM-13830).
	SUSESource = "quader-test-suse"
	SUSEVuln   = "libquadertest1" // 1.0-150600.1.1 affected, 1.0-150600.2.1 fixed

	// The apk test source package: an entry of Alpine v3.25, the branch its record names (formats/alpine.md R-APK-023).
	ApkVuln = "quader-test-apk" // 1.0-r0 affected, 1.0-r1 fixed

	// The Composer test package, as an advisory names it: Packagist's spelling, which Quader matches as quader-test/composer-vuln
	// (formats/composer.md R-COMPOSER-026).
	ComposerVuln = "Quader-Test/Composer-Vuln" // 1.0.0 affected, 1.0.1 fixed

	// The Drupal test module, as Drupal's records name it under the ecosystem Packagist:https://packages.drupal.org/8
	// (formats/composer.md R-COMPOSER-026).
	DrupalVuln = "drupal/quader_test" // 1.0.0 affected, 1.0.1 fixed

	// The RubyGems test gem, as an advisory names it: the gem's name as written (formats/rubygems.md R-GEMS-025).
	GemVuln = "quader-test-gemvuln" // 1.0.0 affected, 1.0.1 fixed

	// The pub test packages, as an advisory names them: the name as written (formats/pub.md R-PUB-021). PubVuln's record names ranges
	// alone, PubListed's versions alone, so that the answer of the advisories joins the served versions with each (R-PUB-020).
	PubVuln   = "quader_test_pubvuln"   // before 1.0.1 affected (a range), 1.0.1 fixed
	PubListed = "quader_test_publisted" // 1.0.0 affected (versions[] only)

	// The CRAN test package, as the R Consortium's record names it: the name as written (formats/cran.md R-CRAN-025). Its record is a
	// copy of a real one, RSEC-2023-0 of the R advisory database (Apache-2.0) without its details and references, because the format's
	// test reads the record of OSV's CRAN archive: the CVEs stand in upstream, none in aliases.
	CRANVuln = "readxl" // 0.1.0 to before 1.1.0 affected, 1.1.0 fixed

	// The VS Code extensions, as OpenSSF's malicious-packages records name them: the ID as the registry spells it, in any case, under the
	// plain ecosystem VSCode or under VSCode:https://open-vsx.org (formats/vsx.md R-VSX-019, Q-VSX-65). A repository stores them folded.
	VSXMal    = "Quader-Test.VSX-Mal"    // every version malicious (a range from 0), plain VSCode
	VSXListed = "quader-test.vsx-listed" // 1.0.0 malicious (versions[] only), VSCode:https://open-vsx.org

	// The Hex test package, as an advisory names it: the name as written (formats/hex.md R-HEX-024). Two records of one CVE name it, the
	// Erlang Ecosystem Foundation's and GitHub's, as most of osv.dev's Hex records do.
	HexVuln = "quader_test_hexvuln" // before 1.0.1 affected, 1.0.1 fixed

	// Record identifiers.
	IDVuln        = "GHSA-aaaa-aaaa-0001"
	IDMal         = "MAL-2026-1234"
	IDLate        = "GHSA-aaaa-aaaa-0002"
	IDLeftPad     = "GHSA-aaaa-aaaa-0003"
	IDCVSS        = "GHSA-aaaa-aaaa-0004"
	IDQualitative = "GHSA-aaaa-aaaa-0005"
	IDNoSeverity  = "GHSA-aaaa-aaaa-0006"
	IDBadRange    = "GHSA-aaaa-aaaa-0007"
	IDList        = "GHSA-aaaa-aaaa-0008"
	IDWithdrawn   = "GHSA-aaaa-aaaa-0009"
	IDBigDetails  = "GHSA-aaaa-aaaa-0010"
	IDJSReference = "GHSA-aaaa-aaaa-0011"
	IDAlias       = "GHSA-aaaa-bbbb-cccc"
	IDAliasCVE    = "CVE-2026-0001"
	IDAcmeMal     = "MAL-2026-1235"
	IDInvalid     = "../x"
	IDNuGetHigh   = "GHSA-aaaa-aaaa-0101"
	IDNuGetMedium = "GHSA-aaaa-aaaa-0102"
	IDNuGetLate   = "GHSA-aaaa-aaaa-0103"
	IDNuGetMal    = "MAL-2026-1301"
	IDDebian      = "DSA-9001-1"
	IDPyPI        = "GHSA-aaaa-aaaa-0201"
	IDGo          = "GHSA-aaaa-aaaa-0301"
	IDMaven       = "GHSA-aaaa-aaaa-0401"
	IDCrate       = "GHSA-aaaa-aaaa-0501"
	IDRocky       = "RLSA-2026:9001"
	IDAlma        = "ALSA-2026:9001"
	IDSUSE        = "SUSE-SU-2026:9001-1"
	IDAlpine      = "ALPINE-CVE-2026-9001"
	IDComposer    = "GHSA-aaaa-aaaa-0601"
	IDDrupal      = "DRUPAL-CONTRIB-2026-9001"
	IDGem         = "GHSA-aaaa-aaaa-0701"
	IDPub         = "GHSA-aaaa-aaaa-0801"
	IDPubListed   = "GHSA-aaaa-aaaa-0802"
	IDCRAN        = "RSEC-2023-0"
	IDVSXMal      = "MAL-2026-1401"
	IDVSXListed   = "MAL-2026-1402"
	IDHex         = "GHSA-aaaa-aaaa-0901"
	IDHexEEF      = "EEF-CVE-2026-9003"
	IDHexCVE      = "CVE-2026-9003"

	// Toggles: groups of records that are off at start.
	ToggleLate        = "late"         // IDLate (npm), IDNuGetLate (NuGet): an advisory that appears after a first sync
	ToggleInvalidID   = "invalid-id"   // a record with the id "../x" (npm)
	ToggleBigDetails  = "big-details"  // IDBigDetails: details of 100 KiB (npm)
	ToggleJSReference = "js-reference" // IDJSReference: one reference is a javascript: URL (npm)
	ToggleReal        = "real"         // the records frozen in testdata/real, with a new modified
	ToggleReference   = "reference"    // the npm records behind the public answers recorded in testdata/reference (R-VULN-017), with a new modified
)

// DetailsSize is the size of the details of the ToggleBigDetails record.
const DetailsSize = 100 * 1024

// Record is an OSV record as served: its id and its JSON body.
type Record struct {
	ID   string
	Body []byte
}

// Fixture is a dataset: the records every ecosystem starts with, groups of records that a toggle adds, and the
// catalog.
type Fixture struct {
	// Base is the start content, by ecosystem name ("npm", "NuGet").
	Base map[string][]Record
	// Toggles are groups of records by toggle name, then ecosystem; they are off at start.
	Toggles map[string]map[string][]Record
	// KEV is the start content of the catalog.
	KEV []KEVEntry
}

// Ecosystems lists the ecosystem names of the fixture as ecosystems.txt lists them (case-insensitive order).
func (f *Fixture) Ecosystems() []string {
	var names []string
	for n := range f.Base {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return strings.ToLower(names[i]) < strings.ToLower(names[j]) })
	return names
}

func rec(a Advisory) Record { return Record{ID: a.ID, Body: a.JSON()} }

const (
	cvssHigh   = "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:H/I:N/A:N"                    // 7.5
	cvssMedium = "CVSS:3.1/AV:N/AC:L/PR:N/UI:N/S:U/C:N/I:N/A:L"                    // 5.3
	cvss4      = "CVSS:4.0/AV:N/AC:L/AT:N/PR:N/UI:N/VC:H/VI:H/VA:H/SC:N/SI:N/SA:N" // 9.3
)

func ref(id string) []Reference {
	return []Reference{{Type: "ADVISORY", URL: "https://advisories.example.org/osvstub/" + id}}
}

func semver(events ...map[string]string) []Range { return []Range{{Type: "SEMVER", Events: events}} }

func ecosystemRange(events ...map[string]string) []Range {
	return []Range{{Type: "ECOSYSTEM", Events: events}}
}

func npmPkg(name string) Package { return Package{Ecosystem: "npm", Name: name} }

func nugetPkg(name string) Package { return Package{Ecosystem: "NuGet", Name: name} }

func pypiPkg(name string) Package { return Package{Ecosystem: "PyPI", Name: name} }

func goPkg(name string) Package { return Package{Ecosystem: "Go", Name: name} }

func mavenPkg(name string) Package { return Package{Ecosystem: "Maven", Name: name} }

func cratePkg(name string) Package { return Package{Ecosystem: "crates.io", Name: name} }

// rpmPkg is a binary package in release 9 of a distribution, as Rocky Linux's and AlmaLinux's records name it.
func rpmPkg(eco, name string) Package { return Package{Ecosystem: eco + ":9", Name: name} }

// susePkg is a source package in openSUSE Leap 15.6, as SUSE's records name it.
func susePkg(name string) Package { return Package{Ecosystem: "openSUSE:Leap 15.6", Name: name} }

func packagistPkg(name string) Package { return Package{Ecosystem: "Packagist", Name: name} }

// drupalPkg is a module of Drupal's own Composer repository, as Drupal's records name it.
func drupalPkg(name string) Package {
	return Package{Ecosystem: "Packagist:https://packages.drupal.org/8", Name: name}
}

// alpinePkg is a source package in Alpine's branch v3.25, as Alpine's records name it.
func alpinePkg(name string) Package { return Package{Ecosystem: "Alpine:v3.25", Name: name} }

func gemPkg(name string) Package { return Package{Ecosystem: "RubyGems", Name: name} }

func pubPkg(name string) Package { return Package{Ecosystem: "Pub", Name: name} }

func cranPkg(name string) Package { return Package{Ecosystem: "CRAN", Name: name} }

func hexPkg(name string) Package { return Package{Ecosystem: "Hex", Name: name} }

// vsxPkg is a VS Code extension, under the plain ecosystem or Open VSX's qualified one.
func vsxPkg(name string, openVSX bool) Package {
	if openVSX {
		return Package{Ecosystem: "VSCode:https://open-vsx.org", Name: name}
	}
	return Package{Ecosystem: "VSCode", Name: name}
}

// debianPkg is a source package in Debian 12, as Debian's records name it.
func debianPkg(name string) Package { return Package{Ecosystem: "Debian:12", Name: name} }

func ghsa(id, summary string, sev []Severity, aff ...Affected) Advisory {
	return Advisory{
		SchemaVersion: SchemaVersion, ID: id, Published: "2026-09-01T00:00:00Z", Summary: summary,
		Details: summary + ". Synthetic record of the quader test advisory source.", Severity: sev, Affected: aff,
		References: ref(id), DatabaseSpecific: map[string]any{"github_reviewed": true},
	}
}

func malicious(id, name string, pkg Package, versions ...string) Advisory {
	return Advisory{
		SchemaVersion: SchemaVersion, ID: id, Published: "2026-09-02T00:00:00Z",
		Summary:          "Malicious code in " + name + " (" + pkg.Ecosystem + ")",
		Details:          "Synthetic malicious-package record of the quader test advisory source.",
		Affected:         []Affected{{Package: pkg, Versions: versions}},
		References:       []Reference{{Type: "WEB", URL: "https://example.org/osvstub/" + id}},
		DatabaseSpecific: map[string]any{"malicious-packages-origins": []any{}},
	}
}

// DefaultFixture is the dataset for the test packages of test/npmstub and test/nugetstub, one Debian source package, one PyPI project, one Go module, one Maven artifact, one crate, one RPM package of Rocky Linux and AlmaLinux, one update of openSUSE, one apk source package of Alpine, one Composer package, one Drupal module, one gem, two pub packages, one CRAN package, two VS Code extensions and one Hex package. Every call builds the
// same set. The ids are synthetic (GHSA-aaaa-…, MAL-2026-…): none is a real advisory, but for the copy of the CRAN record RSEC-2023-0.
func DefaultFixture() *Fixture {
	vuln := ghsa(IDVuln, "quader-test-vuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: npmPkg(NPMVuln), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	alias := ghsa(IDAlias, "quader-test-alias before 2.1.0", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg(NPMAlias), Ranges: semver(Introduced("2.0.0"), Fixed("2.1.0"))})
	alias.Aliases = []string{IDAliasCVE}
	aliasCVE := ghsa(IDAliasCVE, "quader-test-alias before 2.1.0 (the CVE record)", nil,
		Affected{Package: npmPkg(NPMAlias), Ranges: semver(Introduced("2.0.0"), Fixed("2.1.0"))})
	aliasCVE.Aliases = []string{IDAlias}
	aliasCVE.DatabaseSpecific = nil
	leftPad := ghsa(IDLeftPad, "left-pad pads too much", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg(NPMLeftPad), Ranges: semver(Introduced("0"), LastAffected("1.3.0"))})
	both := ghsa(IDCVSS, "quader-test-cvss before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}, {Type: "CVSS_V4", Score: cvss4}},
		Affected{Package: npmPkg(NPMCVSS), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	qualitative := ghsa(IDQualitative, "quader-test-qualitative before 1.0.1", nil,
		Affected{Package: npmPkg(NPMQualitative), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	qualitative.DatabaseSpecific = map[string]any{"github_reviewed": true, "severity": "MODERATE"}
	nosev := ghsa(IDNoSeverity, "quader-test-nosev before 1.0.1", nil,
		Affected{Package: npmPkg(NPMNoSeverity), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	nosev.DatabaseSpecific = nil
	badRange := ghsa(IDBadRange, "quader-test-badrange with a fixed that is no version", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg(NPMBadRange), Ranges: semver(Introduced("0"), Fixed("not-a-version"))})
	list := ghsa(IDList, "quader-test-list 1.0.0 and 1.2.0", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg(NPMList), Versions: []string{"1.0.0", "1.2.0"}})
	withdrawn := ghsa(IDWithdrawn, "quader-test-withdrawn before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg(NPMWithdrawn), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	withdrawn.Withdrawn = "2026-09-20T00:00:00Z"

	nugetHigh := ghsa(IDNuGetHigh, "Newtonsoft.Json before 13.0.3", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: nugetPkg(NuGetHigh), Ranges: ecosystemRange(Introduced("0"), Fixed("13.0.3"))})
	nugetMedium := ghsa(IDNuGetMedium, "Contoso.Util up to 2.0.0", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: nugetPkg(NuGetMedium), Ranges: ecosystemRange(Introduced("0"), LastAffected("2.0.0"))})

	debian := ghsa(IDDebian, "quader-test-src before 1.0-2", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: debianPkg(DebianSource), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0-2"))})
	debian.DatabaseSpecific = nil
	pypi := ghsa(IDPyPI, "quader-test-pyvuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: pypiPkg(PyPIVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0.1"))})
	golang := ghsa(IDGo, "example.com/quader-test/govuln before v1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: goPkg(GoVuln), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	maven := ghsa(IDMaven, "org.example.quadertest:mvnvuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: mavenPkg(MavenVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0.1"))})
	crate := ghsa(IDCrate, "quader-test-cratevuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: cratePkg(CrateVuln), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	rocky := ghsa(IDRocky, "quader-test-rpm before 1.0-2.el9", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: rpmPkg("Rocky Linux", RPMVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0-2.el9"))})
	rocky.DatabaseSpecific = nil
	alma := ghsa(IDAlma, "quader-test-rpm before 1.0-2.el9", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: rpmPkg("AlmaLinux", RPMVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0-2.el9"))})
	alma.DatabaseSpecific = nil
	suse := ghsa(IDSUSE, "quader-test-suse before 1.0-150600.2.1", nil,
		Affected{
			Package: susePkg(SUSESource), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0-150600.2.1")),
			EcosystemSpecific: map[string]any{"binaries": []map[string]string{{SUSESource: "1.0-150600.2.1", SUSEVuln: "1.0-150600.2.1"}}},
		})
	suse.DatabaseSpecific = nil
	alpine := ghsa(IDAlpine, "quader-test-apk before 1.0-r1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: alpinePkg(ApkVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0-r1"))})
	alpine.DatabaseSpecific = nil
	composer := ghsa(IDComposer, "quader-test/composer-vuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: packagistPkg(ComposerVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0.1"))})
	drupal := ghsa(IDDrupal, "drupal/quader_test before 1.0.1", nil,
		Affected{Package: drupalPkg(DrupalVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0.1"))})
	drupal.DatabaseSpecific = nil
	gem := ghsa(IDGem, "quader-test-gemvuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: gemPkg(GemVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0.1"))})

	pubVuln := ghsa(IDPub, "quader_test_pubvuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: pubPkg(PubVuln), Ranges: ecosystemRange(Introduced("0"), Fixed("1.0.1"))})
	vsxMal := malicious(IDVSXMal, VSXMal, vsxPkg(VSXMal, false))
	vsxMal.Affected[0].Ranges = ecosystemRange(Introduced("0"))
	pubListed := ghsa(IDPubListed, "quader_test_publisted 1.0.0", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: pubPkg(PubListed), Versions: []string{"1.0.0"}})

	cran := Advisory{
		SchemaVersion: SchemaVersion, ID: IDCRAN, Published: "2023-07-13T02:22:58.600Z", Modified: "2025-05-19T19:43:47.107116Z",
		Summary:  "Out-of-bounds write and stack based buffer overflow vulnerabilities",
		Upstream: []string{"CVE-2017-12108", "CVE-2017-12109", "CVE-2017-12110", "CVE-2017-12111", "CVE-2017-2896", "CVE-2017-2897", "CVE-2017-2919"},
		Affected: []Affected{{
			Package: cranPkg(CRANVuln), Ranges: ecosystemRange(Introduced("0.1.0"), Fixed("1.1.0")), Versions: []string{"0.1.0", "0.1.1", "1.0.0"},
		}},
		References: []Reference{{Type: "WEB", URL: "https://github.com/tidyverse/readxl/issues/441"}},
	}

	hexVuln := ghsa(IDHex, "quader_test_hexvuln before 1.0.1", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: hexPkg(HexVuln), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	hexVuln.Aliases = []string{IDHexCVE, IDHexEEF}
	hexEEF := hexVuln
	hexEEF.ID, hexEEF.Aliases, hexEEF.References, hexEEF.DatabaseSpecific = IDHexEEF, []string{IDHexCVE, IDHex}, ref(IDHexEEF), nil

	late := ghsa(IDLate, "quader-test-late 2.0.0", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: npmPkg(NPMLate), Ranges: semver(Introduced("2.0.0"), Fixed("2.0.1"))})
	nugetLate := ghsa(IDNuGetLate, "Contoso.Util 2.1.0", []Severity{{Type: "CVSS_V3", Score: cvssHigh}},
		Affected{Package: nugetPkg(NuGetLate), Ranges: ecosystemRange(Introduced("2.1.0"), Fixed("2.2.0"))})

	invalid := ghsa(IDInvalid, "a record whose id is no identifier", nil,
		Affected{Package: npmPkg("quader-test-badid"), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	big := ghsa(IDBigDetails, "a record with details of 100 KiB", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg("quader-test-big"), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	big.Details = strings.Repeat("Synthetic details of a record that is much too long. ", DetailsSize/52+1)[:DetailsSize]
	js := ghsa(IDJSReference, "a record with a javascript: reference", []Severity{{Type: "CVSS_V3", Score: cvssMedium}},
		Affected{Package: npmPkg("quader-test-js"), Ranges: semver(Introduced("0"), Fixed("1.0.1"))})
	js.References = []Reference{{Type: "WEB", URL: "javascript:alert(1)"}, {Type: "ADVISORY", URL: "https://advisories.example.org/osvstub/" + IDJSReference}}

	f := &Fixture{
		Base: map[string][]Record{
			"npm": {
				rec(vuln), rec(malicious(IDMal, NPMMal, npmPkg(NPMMal), "1.0.0")),
				rec(alias), rec(aliasCVE),
				rec(malicious(IDAcmeMal, NPMAcmeUI, npmPkg(NPMAcmeUI), "1.0.0", "2.0.0")),
				rec(leftPad), rec(both), rec(qualitative), rec(nosev), rec(badRange), rec(list), rec(withdrawn),
			},
			"NuGet": {
				rec(nugetHigh), rec(malicious(IDNuGetMal, NuGetMal, nugetPkg(NuGetMal), "1.0.0")), rec(nugetMedium),
			},
			"Debian":      {rec(debian)},
			"PyPI":        {rec(pypi)},
			"Go":          {rec(golang)},
			"Maven":       {rec(maven)},
			"crates.io":   {rec(crate)},
			"Rocky Linux": {rec(rocky)},
			"AlmaLinux":   {rec(alma)},
			"openSUSE":    {rec(suse)},
			"Alpine":      {rec(alpine)},
			"Packagist":   {rec(composer), rec(drupal)},
			"RubyGems":    {rec(gem)},
			"Pub":         {rec(pubVuln), rec(pubListed)},
			"CRAN":        {rec(cran)},
			"VSCode":      {rec(vsxMal), rec(malicious(IDVSXListed, VSXListed, vsxPkg(VSXListed, true), "1.0.0"))},
			"Hex":         {rec(hexVuln), rec(hexEEF)},
		},
		Toggles: map[string]map[string][]Record{
			ToggleLate:        {"npm": {rec(late)}, "NuGet": {rec(nugetLate)}},
			ToggleInvalidID:   {"npm": {rec(invalid)}},
			ToggleBigDetails:  {"npm": {rec(big)}},
			ToggleJSReference: {"npm": {rec(js)}},
			ToggleReal:        realGroups(),
			ToggleReference:   referenceGroups(),
		},
		KEV: []KEVEntry{
			{CVEID: "CVE-2026-9001", VendorProject: "Example", Product: "Example Server", DateAdded: "2026-10-05", Ransomware: "Known"},
			{CVEID: "CVE-2026-9002", VendorProject: "Example", Product: "Example Client", DateAdded: "2026-10-12"},
		},
	}
	return f
}
