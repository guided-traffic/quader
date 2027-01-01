package match

// The version of each format adapter's normalization of advisory names and versions (R-VULN-004, Q-VULN-63). What the advisory
// sync stores of a record (the normalized names, versions and fixed versions, the evaluable ranges) is a function of the record
// and of the adapter, so a change of an adapter that alters it for the same record raises that ecosystem's constant by one. A
// change of the decoder (internal/vuln/osv) that alters what is stored of every ecosystem's records raises every value, the
// default included: 2 keeps a record's upstream CVEs (Q-VULN-392), 3 (pub 4) at most one limit of a range (Q-VULN-500).
const (
	defaultAdapterVersion = 3
	npmAdapterVersion     = 3
	nugetAdapterVersion   = 3
	// 3 normalizes a record's versions to pub's canonical form (formats/pub.md Q-PUB-61).
	pubAdapterVersion = 4
	// 4 keeps the license a RustSec record states for itself (formats/cargo.md Q-CARGO-13021).
	cratesAdapterVersion = 4
	// 4 keeps no entry of a bug-fix or enhancement record that names no CVE (formats/rpm.md Q-RPM-100120).
	almaLinuxAdapterVersion = 4
)

// AdapterVersion returns the adapter version of an ecosystem; an ecosystem without a constant is at defaultAdapterVersion. A run
// that finds vuln_source_state.adapter_version of the ecosystem lower than this value imports the ecosystem again in full and
// unconditionally: no 304, no digest skip. A row stored before the column holds 0.
func AdapterVersion(ecosystem string) int {
	switch ecosystem {
	case "npm":
		return npmAdapterVersion
	case "NuGet":
		return nugetAdapterVersion
	case "Pub":
		return pubAdapterVersion
	case "crates.io":
		return cratesAdapterVersion
	case "AlmaLinux":
		return almaLinuxAdapterVersion
	}
	return defaultAdapterVersion
}
