package advisory

import (
	"crypto/sha256"
	"encoding/binary"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Source is the attribution of an advisory (R-VULN-003): the UI and the API name it next to every advisory.
type Source struct {
	Name    string
	License string
	// URL links the record at its source.
	URL string
}

// Attribution of the identifier prefixes and of Debian's ecosystem (R-VULN-003). The license of a record of another prefix is not
// stated: osv.dev states none for its aggregate.
const (
	sourceGHSAName    = "GitHub Advisory Database"
	sourceGHSALicense = "CC-BY 4.0"
	sourceMALName     = "OpenSSF malicious-packages"
	sourceMALLicense  = "Apache-2.0"
	sourceOSVName     = "osv.dev"
	// RustSec's records (RUSTSEC-) are its own, dedicated to the public domain under CC0 1.0, except the advisories it imported from the
	// GitHub Advisory Database, which stay under CC-BY 4.0 (LICENSE.txt and README.md of rustsec/advisory-db, read 2026-12-17). The
	// prefix does not tell the two apart, the record's own statement does (RecordLicense); a record without one names both
	// (formats/cargo.md Q-CARGO-13021).
	sourceRustSecName    = "RustSec Advisory Database"
	sourceRustSecLicense = "CC0 1.0; advisories imported from the GitHub Advisory Database CC-BY 4.0"
	rustSecRecordBase    = "https://rustsec.org/advisories/"
	// Drupal's records (DRUPAL-) are the Drupal Security Team's advisories, which DrupalSecurityTeam/drupal-advisory-database publishes
	// under MIT; each is the advisory drupal.org publishes at sa-<the rest of its identifier in lower case> (formats/composer.md
	// R-COMPOSER-026, Q-COMPOSER-26).
	sourceDrupalName    = "Drupal security advisories"
	sourceDrupalLicense = "MIT"
	drupalRecordBase    = "https://www.drupal.org/sa-"
	// The R Consortium's records (RSEC-) are its R advisory database's, which RConsortium/r-advisory-database publishes under Apache-2.0;
	// they are linked at osv.dev, which serves every one of them (formats/cran.md R-CRAN-025, Q-CRAN-31).
	sourceRSECName    = "R Consortium R advisory database"
	sourceRSECLicense = "Apache-2.0"
	// The Erlang Ecosystem Foundation's records (EEF-CVE-) are those of its CNA for the packages of hex.pm, which osv.dev's data sources
	// and the CNA's own page name under CC-BY 4.0 (both read 2026-12-21); they are linked at osv.dev, as hex.pm links them (formats/hex.md
	// R-HEX-024, Q-HEX-82).
	sourceEEFName    = "Erlang Ecosystem Foundation CNA"
	sourceEEFLicense = "CC-BY 4.0"
	osvRecordBase    = "https://osv.dev/vulnerability/"
	ghsaRecordBase   = "https://github.com/advisories/"
	// Debian's records are those osv.dev converts from Debian's Security Tracker and publishes under CC-BY 4.0 (osv.dev's
	// vulnfeeds/DATA_LICENSE.md, read 2026-12-10), whatever their prefix (DSA-, DLA-, DTSA-, DEBIAN-CVE-, CVE-).
	ecosystemDebian     = "Debian"
	sourceDebianName    = "Debian Security Tracker via osv.dev"
	sourceDebianLicense = "CC-BY 4.0"
	// Rocky Linux's records (RLSA-, RXSA-) are the Rocky Enterprise Software Foundation's, derived from Red Hat's advisories; each states
	// CC-BY 4.0 in database_specific.license (the records read 2026-12-18; osv.dev's data sources name the project's BSD licence) and is
	// linked at errata.rockylinux.org. AlmaLinux's (ALSA-, and ALBA- and ALEA- as far as they name a
	// CVE) are the AlmaLinux OSV database's, MIT (formats/rpm.md R-RPM-027).
	ecosystemRocky     = "Rocky Linux"
	sourceRockyName    = "Rocky Linux errata via osv.dev"
	sourceRockyLicense = "CC-BY 4.0"
	rockyRecordBase    = "https://errata.rockylinux.org/"
	ecosystemAlma      = "AlmaLinux"
	sourceAlmaName     = "AlmaLinux OSV database"
	sourceAlmaLicense  = "MIT"
	// openSUSE's records (openSUSE-SU-, SUSE-SU- and their kin) are those SUSE publishes at ftp.suse.com/pub/projects/security/osv/; osv.dev's
	// data sources name SUSE's and openSUSE's under CC-BY 4.0 (read 2026-12-26); the records state no licence of their own (formats/rpm.md
	// Q-RPM-13820).
	ecosystemOpenSUSE     = "openSUSE"
	sourceOpenSUSEName    = "SUSE security advisories via osv.dev"
	sourceOpenSUSELicense = "CC-BY 4.0"
	// Alpine's records (ALPINE-CVE-) are those osv.dev converts from Alpine's SecDB; osv.dev's data sources name them under CC-BY-SA 4.0
	// and link https://secdb.alpinelinux.org/license.txt, which serves the text of CC BY-SA 4.0 International (both read 2026-12-18); the
	// records state no licence of their own (formats/alpine.md R-APK-023).
	ecosystemAlpine     = "Alpine"
	sourceAlpineName    = "Alpine SecDB via osv.dev"
	sourceAlpineLicense = "CC-BY-SA 4.0"
)

// SourceOf names the source of a record by its identifier prefix (R-VULN-003): GHSA- is the GitHub Advisory
// Database, MAL- the OpenSSF malicious-packages records, RUSTSEC- the RustSec Advisory Database, DRUPAL- Drupal's security advisories,
// RSEC- the R Consortium's R advisory database, EEF- the Erlang Ecosystem Foundation's CNA, any other prefix osv.dev. The URL is the
// record at its source; for MAL-, RSEC- and EEF- it is the record's page at osv.dev, the one address that exists for every record.
func SourceOf(id string) Source {
	switch {
	case strings.HasPrefix(id, "GHSA-"):
		return Source{Name: sourceGHSAName, License: sourceGHSALicense, URL: ghsaRecordBase + url.PathEscape(id)}
	case strings.HasPrefix(id, "MAL-"):
		return Source{Name: sourceMALName, License: sourceMALLicense, URL: osvRecordBase + url.PathEscape(id)}
	case strings.HasPrefix(id, "RUSTSEC-"):
		return Source{Name: sourceRustSecName, License: sourceRustSecLicense, URL: rustSecRecordBase + url.PathEscape(id) + ".html"}
	case strings.HasPrefix(id, "DRUPAL-"):
		return Source{Name: sourceDrupalName, License: sourceDrupalLicense, URL: drupalRecordBase + url.PathEscape(strings.ToLower(id[len("DRUPAL-"):]))}
	case strings.HasPrefix(id, "RSEC-"):
		return Source{Name: sourceRSECName, License: sourceRSECLicense, URL: osvRecordBase + url.PathEscape(id)}
	case strings.HasPrefix(id, "EEF-"):
		return Source{Name: sourceEEFName, License: sourceEEFLicense, URL: osvRecordBase + url.PathEscape(id)}
	}
	return Source{Name: sourceOSVName, URL: osvRecordBase + url.PathEscape(id)}
}

// licenseID is the form of an SPDX license identifier.
var licenseID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.+-]{0,63}$`)

// RecordLicense is what the import keeps of the license a record states for itself (database_specific.license, R-VULN-006): the SPDX
// identifier of a RUSTSEC- record, whose source publishes under two licenses (Q-CARGO-13021). "" for the record of any other source, whose
// license is the source's, and for a statement that is no identifier.
func RecordLicense(id, stated string) string {
	if !strings.HasPrefix(id, "RUSTSEC-") || !licenseID.MatchString(stated) {
		return ""
	}
	return stated
}

// SourceOfRecord is [SourceIn] of a stored record with the license the import kept of it ([RecordLicense]); "" leaves the source's.
func SourceOfRecord(ecosystem, id, license string) Source {
	s := SourceIn(ecosystem, id)
	switch license {
	case "":
	case "CC0-1.0":
		s.License = "CC0 1.0"
	case "CC-BY-4.0":
		s.License = "CC-BY 4.0"
	default:
		s.License = license
	}
	return s
}

// ImageSource is the attribution of an advisory an image scan found (R-VULN-003, R-VULN-035): the record comes from the analyser's
// database, which is compiled from the distributions' and language ecosystems' own advisories.
func ImageSource(id string) Source {
	return Source{Name: "Trivy vulnerability database", License: "Apache-2.0", URL: "https://avd.aquasec.com/nvd/" + url.PathEscape(strings.ToLower(id))}
}

// SourceIn is the attribution of an advisory of the ecosystem: an image's by ImageSource, Debian's, Rocky Linux's, AlmaLinux's, openSUSE's
// and Alpine's by their source and the license it publishes them under, any other by SourceOf.
func SourceIn(ecosystem, id string) Source {
	switch ecosystem {
	case EcosystemOCI:
		return ImageSource(id)
	case ecosystemDebian:
		return Source{Name: sourceDebianName, License: sourceDebianLicense, URL: osvRecordBase + url.PathEscape(id)}
	case ecosystemRocky:
		return Source{Name: sourceRockyName, License: sourceRockyLicense, URL: rockyRecordBase + url.PathEscape(id)}
	case ecosystemAlma:
		return Source{Name: sourceAlmaName, License: sourceAlmaLicense, URL: osvRecordBase + url.PathEscape(id)}
	case ecosystemOpenSUSE:
		return Source{Name: sourceOpenSUSEName, License: sourceOpenSUSELicense, URL: osvRecordBase + url.PathEscape(id)}
	case ecosystemAlpine:
		return Source{Name: sourceAlpineName, License: sourceAlpineLicense, URL: osvRecordBase + url.PathEscape(id)}
	}
	return SourceOf(id)
}

// KEVSource is the attribution of the known-exploited flag (R-VULN-003).
func KEVSource() Source {
	return Source{Name: "CISA KEV", License: "CC0 1.0", URL: "https://www.cisa.gov/known-exploited-vulnerabilities-catalog"}
}

// URLOf is the advisory URL rule of R-VULN-017 `url`, shared by the npm audit answer and the NuGet page (whose
// NuGetAuditSuppress names an advisory by it, so it never changes for an identifier): https://github.com/advisories/<GHSA id>
// when the canonical identifier or an alias is a GHSA identifier, else https://osv.dev/vulnerability/<id> of the
// canonical identifier.
func URLOf(canonical string, aliases []string) string {
	if strings.HasPrefix(canonical, "GHSA-") {
		return ghsaRecordBase + url.PathEscape(canonical)
	}
	// The first alias in sorted order, so that the answer does not depend on the order a record lists them.
	sorted := slices.Clone(aliases)
	slices.Sort(sorted)
	for _, a := range sorted {
		if strings.HasPrefix(a, "GHSA-") {
			return ghsaRecordBase + url.PathEscape(a)
		}
	}
	return osvRecordBase + url.PathEscape(canonical)
}

// npmAuditIDBits is the width of the number: 53 bits is the largest integer a JavaScript number holds exactly, which
// pnpm and npm read the `id` into (Q-VULN-17).
const npmAuditIDBits = 53

// NPMAuditID is the numeric id of the npm audit answer for a canonical identifier (R-VULN-017, Q-VULN-17): the first
// 53 bits of SHA-256 of "npm:<canonical id>" as an integer, stable across replicas, releases and restores. attempt is
// 0 for the first hash input and n for "npm:<canonical id>:n", the next input taken when two identifiers of one answer
// collide.
func NPMAuditID(canonical string, attempt int) int64 {
	in := "npm:" + canonical
	if attempt > 0 {
		in += ":" + strconv.Itoa(attempt)
	}
	sum := sha256.Sum256([]byte(in))
	return int64(binary.BigEndian.Uint64(sum[:8]) >> (64 - npmAuditIDBits)) //nolint:gosec // at most 53 bits
}

// NPMAuditIDs assigns the ids of one answer. A collision within the answer is resolved by the next hash input for the
// identifier that sorts later, so the result depends on the set of identifiers and not on the order they arrive in
// (Q-VULN-17). Duplicates in the input map to one id.
func NPMAuditIDs(canonicals []string) map[string]int64 {
	sorted := slices.Clone(canonicals)
	slices.Sort(sorted)
	sorted = slices.Compact(sorted)
	out := make(map[string]int64, len(sorted))
	taken := make(map[int64]bool, len(sorted))
	for _, c := range sorted {
		for attempt := 0; ; attempt++ {
			id := NPMAuditID(c, attempt)
			if !taken[id] {
				taken[id] = true
				out[c] = id
				break
			}
		}
	}
	return out
}
