package match

// The version of each format adapter's normalization of advisory names and versions (R-VULN-004, Q-VULN-63). What the advisory
// sync stores of a record (the normalized names, versions and fixed versions, the evaluable ranges) is a function of the record
// and of the adapter, so a change of an adapter that alters it for the same record raises that ecosystem's constant by one. A
// change of the decoder (internal/vuln/osv) that alters what is stored of every ecosystem's records raises every value, the
// default included: 2 keeps a record's upstream CVEs (Q-VULN-392).
const (
	defaultAdapterVersion = 2
	npmAdapterVersion     = 2
	nugetAdapterVersion   = 2
	// 3 normalizes a record's versions to pub's canonical form (formats/pub.md Q-PUB-61).
	pubAdapterVersion = 3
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
	}
	return defaultAdapterVersion
}
