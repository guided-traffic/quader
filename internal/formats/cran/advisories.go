package cran

import (
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/version"
)

// The format takes part in the vulnerability scanning through the optional adapter of the format contract (R-VULN-009, R-CRAN-025,
// Q-CRAN-31): the scanning matches the stored versions of a CRAN repository against the OSV records of the ecosystem "CRAN" (the R
// Consortium's R advisory database, RSEC-), whose package is the name as R writes it and whose versions are R's. A package's name is its
// identity as written (R-CRAN-003): R's names are case-sensitive and the records write them as R does, so a record matches the package
// of its exact spelling; versions are compared in R's order, so a record's 1.0-1 is the stored 1.0.1.
var _ formats.VulnerabilityAdapter = (*Format)(nil)

// advisoryEcosystem is OSV's ecosystem of CRAN's packages [V-live].
const advisoryEcosystem = "CRAN"

// Ecosystem implements [formats.VulnerabilityAdapter].
func (*Format) Ecosystem() string { return advisoryEcosystem }

// AdvisoryName implements [formats.VulnerabilityAdapter]: a record's package is the name as written; a name R refuses is no package any
// repository could hold.
func (*Format) AdvisoryName(n string) (string, bool) {
	if !version.ValidName(n) {
		return "", false
	}
	return n, true
}

// AdvisoryVersion implements [formats.VulnerabilityAdapter]: a record's version as written, the form package_versions.version holds the
// first upload's version in (R-CRAN-003); the matcher compares it in R's order. A string that is no version is refused.
func (*Format) AdvisoryVersion(v string) (string, bool) {
	p, err := version.Parse(v)
	if err != nil {
		return "", false
	}
	return p.String(), true
}

// CompareVersions implements [formats.VulnerabilityAdapter] with R's order (version.Compare, R-CRAN-003).
func (*Format) CompareVersions(a, b string) (int, error) {
	x, err := version.Parse(a)
	if err != nil {
		return 0, err
	}
	y, err := version.Parse(b)
	if err != nil {
		return 0, err
	}
	return version.Compare(x, y), nil
}
